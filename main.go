//go:build !ios

// Analog Interface is the Machine of www.pseudoyu.com in the menu bar: a square that counts the admin's running agents,
// under it a small CRT on the same four channels as the site, and the same CRT bigger on the desk.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/pseudoyu/analog-interface/internal/app"
	"github.com/pseudoyu/analog-interface/internal/look"
	"github.com/pseudoyu/analog-interface/internal/machine"
	"github.com/pseudoyu/analog-interface/internal/site"
	"github.com/pseudoyu/analog-interface/internal/sound"
	"github.com/pseudoyu/analog-interface/internal/view"
)

// How often the site is asked: /api/now for the menu bar's count, Daily for line 4, the manifest for new records.
const (
	everyNow      = time.Minute
	everyDaily    = 5 * time.Minute
	everyManifest = time.Hour
	fetchTimeout  = 20 * time.Second
	// a failed fetch is tried again this soon, rather than at the next tick
	retryAfter = 30 * time.Second
)

// shell is the app around the views: the tray item, the windows, the state it saves. Everything but the polls'
// fetches runs on the main thread.
type shell struct {
	tray                  *mygo.Tray
	panel, desk, settings *mygo.Window
	quitting              bool

	m      *view.Model
	st     app.State
	path   string
	client *site.Client
	board  *sound.Board
	post   func(func())
	ctx    context.Context
}

// panelView is the panel's view. It runs once, when the panel is made: from it the polls start, with the panel's
// context to bring their answers to the main thread, and the watches that keep the tray, the look and the saved state
// in step with the model.
func (a *shell) panelView() {
	c := ui.Current()
	a.post = c.Post
	a.watch()
	a.start()
	a.m.Panel(a.hide)()
}

func (a *shell) watch() {
	m := a.m
	first := true
	ui.Watch(func() view.Settings { return m.Settings.Get() }, func(v, prev view.Settings) {
		m.Look.Set(view.LookFor(v, mygo.Theme.IsDark()))
		if !first && v.Login != prev.Login {
			if err := mygo.App.SetOpenAtLogin(v.Login); err != nil {
				log.Print("open at login: ", err)
			}
		}
		if a.desk != nil {
			a.desk.SetAlwaysOnTop(v.OnTop)
		}
		first = false
		a.st.Settings = v
		a.save()
	})
	ui.Watch(func() view.Visitor { return m.Visitor.Get() }, func(v, _ view.Visitor) {
		a.st.Visitor = v
		a.save()
	})
	ui.Watch(func() string {
		var agents *int
		if n, ok := m.Now.Get().Live(); ok && !n.Down && n.Agents != nil {
			agents = &n.Agents.N
		}
		return machine.Title(m.Settings.Get().Bar, agents, m.Clock.Get())
	}, func(title, _ string) { a.tray.SetTitle(title) })
	mygo.Theme.OnUpdated(func() { a.post(func() { m.Look.Set(view.LookFor(m.Settings.Peek(), mygo.Theme.IsDark())) }) })
}

func (a *shell) save() {
	if err := app.Save(a.path, a.st); err != nil {
		log.Print("save: ", err)
	}
}

// start runs the polls and the clock until the app quits.
func (a *shell) start() {
	m := a.m
	ctx := a.ctx
	now, daily, manifest := app.NewTicker(ctx, everyNow), app.NewTicker(ctx, everyDaily), app.NewTicker(ctx, everyManifest)
	// after a sleep what was last heard is from before it: not live until the polls, asked at once, answer
	mygo.Power.OnResume(func() {
		a.post(func() {
			n, d, man := m.Now.Peek(), m.Daily.Peek(), m.Manifest.Peek()
			n.Stale()
			d.Stale()
			man.Stale()
			m.Now.Set(n)
			m.Daily.Set(d)
			m.Manifest.Set(man)
			m.Clock.Set(time.Now())
		})
		now.Kick()
		daily.Kick()
		manifest.Kick()
	})
	go app.Poll(ctx, now.C, fetchTimeout, retryAfter, a.client.Now, a.post, func(v site.Now, err error) {
		sig := m.Now.Peek()
		if err != nil {
			sig.Failed()
		} else {
			sig.Got(v, time.Now())
		}
		m.Now.Set(sig)
	})
	go app.Poll(ctx, daily.C, fetchTimeout, retryAfter, func(ctx context.Context) (site.DailyPage, error) {
		return a.client.Daily(ctx, 0)
	}, a.post, func(v site.DailyPage, err error) {
		sig := m.Daily.Peek()
		if err != nil {
			sig.Failed()
			m.Daily.Set(sig)
			return
		}
		sig.Got(v, time.Now())
		m.Daily.Set(sig)
		a.ring(app.DailyRing(&a.st.Line4, m.Settings.Peek().RingDaily, v))
		a.save()
	})
	go app.Poll(ctx, manifest.C, fetchTimeout, retryAfter, a.client.Manifest, a.post, func(v site.Manifest, err error) {
		sig := m.Manifest.Peek()
		if err != nil {
			sig.Failed()
			m.Manifest.Set(sig)
			return
		}
		sig.Got(v, time.Now())
		m.Manifest.Set(sig)
		if m.Visitor.Peek().Number == "" {
			m.Visitor.Set(view.Visitor{Number: machine.Issue(newest(v), time.Now())})
		}
		a.ring(app.RecordRing(&a.st.Line4, m.Settings.Peek().RingRecord, v))
		a.save()
	})
	go a.clock(ctx)
}

// newest is the number of the newest record: a visitor's Number begins with it.
func newest(v site.Manifest) int {
	n := v.Records
	for _, r := range v.Latest {
		n = max(n, r.No)
	}
	return n
}

// clock moves the model's time on at each minute, and wipes the TERM at Tokyo midnight when the settings say so.
func (a *shell) clock(ctx context.Context) {
	for {
		now := time.Now()
		t := time.NewTimer(now.Truncate(time.Minute).Add(time.Minute).Sub(now))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case now = <-t.C:
		}
		a.post(func() {
			a.m.Clock.Set(now)
			if a.m.Settings.Peek().Wipe && machine.Midnight(a.st.Wiped, now) {
				a.m.Lines.Set(nil)
				a.st.Wiped = now
				a.save()
			}
		})
	}
}

// ring shows line 4's notification. Clicking it opens the panel on what rang.
func (a *shell) ring(r *app.Ring) {
	if r == nil {
		return
	}
	a.m.Ringing.Set(r.ID)
	if !mygo.NotificationsSupported() {
		return
	}
	if err := mygo.NewNotification(mygo.NotificationOptions{ID: r.ID, Title: r.Title, Body: r.Body}).Show(); err != nil {
		log.Print("line 4: ", err)
	}
}

// answered opens the panel on what a line 4 notification rang for, also one shown before the app last quit.
func (a *shell) answered(id string) {
	switch {
	case strings.HasPrefix(id, "line4-daily-"):
		a.m.Channel.Set(view.ChDaily)
	case strings.HasPrefix(id, "line4-record-"):
		path := strings.TrimPrefix(id, "line4-record-")
		v, _, _ := a.m.Manifest.Peek().Last()
		for i, r := range v.Latest {
			if r.Path == path {
				a.m.Record.Set(i)
			}
		}
		a.m.Channel.Set(view.ChTerm)
	default:
		return
	}
	a.show()
}

// show drops the panel under the tray item. The app comes to the front first: a panel that takes the keyboard closes
// while another app has it. Showing it is looking: line 4 stops.
func (a *shell) show() {
	a.m.Ringing.Set("")
	mygo.App.Focus()
	a.panel.Show()
}

// hide puts the panel away. A question being answered goes on: it has used one of the site's questions, and the
// answer is there when the panel opens again.
func (a *shell) hide() {
	a.panel.Hide()
}

func (a *shell) toggle() {
	if a.panel.IsVisible() {
		a.hide()
	} else {
		a.show()
	}
}

// openDesk pulls the CRT out onto the desk, where it was last left on a display still connected.
func (a *shell) openDesk() {
	if a.desk != nil {
		a.desk.Show()
		a.desk.Focus()
		return
	}
	a.hide()
	a.desk = mygo.NewWindow(mygo.WindowOptions{
		Title:           "The Machine",
		Width:           view.DeskW,
		Height:          view.DeskH,
		UseContentSize:  true,
		DisableMaximize: true,
		AlwaysOnTop:     a.m.Settings.Peek().OnTop,
		StateKey:        "desk",
		Content:         ui.View(a.m.Desk(func() { a.desk.Close() })),
	})
	a.desk.SetMinimumSize(view.DeskMinW, view.DeskMinH)
	a.desk.OnClose(func(*mygo.CloseEvent) { a.desk = nil })
	a.desk.Show()
	a.desk.Focus()
}

func (a *shell) openSettings() {
	if a.settings != nil {
		a.settings.Show()
		a.settings.Focus()
		return
	}
	a.settings = mygo.NewWindow(mygo.WindowOptions{
		Title:           "Analog Interface Settings",
		Width:           view.SettingsW,
		Height:          view.SettingsH,
		UseContentSize:  true,
		DisableResize:   true,
		DisableMaximize: true,
		StateKey:        "settings",
		Content:         ui.View(a.m.SettingsView(func() { a.settings.Close() })),
	})
	a.settings.OnClose(func(*mygo.CloseEvent) { a.settings = nil })
	a.settings.Show()
	a.settings.Focus()
}

// ask puts the question to the Machine off the main thread and brings each part of the answer back to it.
func (a *shell) ask(ctx context.Context, q string, text func(string), done func(error)) {
	cls := machine.Class(a.m.Visitor.Peek().Opened)
	go func() {
		err := a.client.Ask(ctx, q, cls, nil, func(s string) { a.post(func() { text(s) }) })
		a.post(func() { done(err) })
	}()
}

// update looks for a newer version and installs it; it runs after the next launch.
func (a *shell) update() {
	a.m.Updates.Set("LOOKING…")
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
		defer cancel()
		note := "UP TO DATE."
		u, err := mygo.Updater.Check(ctx)
		switch {
		case errors.Is(err, mygo.ErrUpdatesDisabled):
			note = "THIS BUILD DOES NOT UPDATE ITSELF."
		case err != nil:
			note = "COULD NOT LOOK: " + strings.ToUpper(err.Error())
		case u != nil:
			if err := u.Install(ctx, nil); err != nil {
				note = fmt.Sprintf("%s FOUND, NOT INSTALLED: %s", u.Version, strings.ToUpper(err.Error()))
			} else {
				note = fmt.Sprintf("%s INSTALLED. IT RUNS AFTER THE NEXT LAUNCH.", u.Version)
			}
		}
		a.post(func() { a.m.Updates.Set(note) })
	}()
}

func (a *shell) ready() {
	if err := look.Register(); err != nil {
		log.Print("fonts: ", err)
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal("data folder: ", err)
	}
	a.path = filepath.Join(dir, "state.json")
	a.st, _ = app.Load(a.path)
	// the Mac knows whether the app opens at login; the switch shows what it knows
	a.st.Settings.Login = mygo.App.OpenAtLogin()
	version := mygo.App.Version()
	a.client = site.New(version)
	a.m = view.NewModel(time.Now(), view.LookFor(a.st.Settings, mygo.Theme.IsDark()), a.st.Visitor, view.Actions{
		Open:  func(u string) { _ = mygo.Shell.OpenExternal(u) },
		Desk:  a.openDesk,
		Power: mygo.App.Quit,
		Ask:   a.ask,
		Opened: func() {
			v := a.m.Visitor.Peek()
			v.Opened++
			a.m.Visitor.Set(v)
		},
		Play: func(e sound.Sfx) { a.board.Play(e) },
		Full: func() {
			if a.desk != nil {
				a.desk.ToggleFullScreen()
			}
		},
		Forget: func() {
			v, _, _ := a.m.Manifest.Peek().Last()
			a.m.Visitor.Set(view.Visitor{Number: machine.Issue(newest(v), time.Now())})
		},
		Update: a.update,
	})
	a.m.Settings.Set(a.st.Settings)
	a.m.Version = version
	a.board = &sound.Board{Out: &sound.Speaker{}, On: func() bool { return a.m.Settings.Peek().Sound }}

	a.tray, err = mygo.NewTray(mygo.TrayOptions{
		Icon:           square(),
		IconIsTemplate: true,
		ToolTip:        "Analog Interface",
	})
	if err != nil {
		log.Fatal("tray: ", err)
	}
	// the panel is made once, hidden, and kept: its view starts the polls. A click outside it or Escape closes it,
	// which only hides it.
	a.panel = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      a.tray,
		Placement: mygo.PlacementBottomEnd,
		Gap:       4,
		Width:     view.PanelW,
		Height:    view.PanelH,
		Focusable: true,
		Hidden:    true,
		Shadow:    true,
		Content:   ui.View(a.panelView),
	})
	a.panel.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.hide()
		}
	})
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Open the Panel", Accelerator: "Alt+CmdOrCtrl+M", Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
		{Label: "Desk", Click: func(*mygo.MenuItem, *mygo.Window) { a.openDesk() }},
		mygo.Separator(),
		{Label: "Settings…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings() }},
		{Label: "Check for Updates…", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.m.Section.Set(len(view.Sections) - 1)
			a.openSettings()
			a.update()
		}},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})
	a.tray.OnClick(a.toggle)
	a.tray.OnRightClick(func() {
		a.hide()
		a.tray.SetMenu(menu)
		defer a.tray.SetMenu(nil)
		a.tray.PopUpMenu()
	})
	if err := mygo.GlobalShortcut.Register("Alt+CmdOrCtrl+M", func() {
		if a.panel.IsVisible() {
			a.hide()
			return
		}
		a.m.Channel.Set(view.ChTerm)
		a.show()
	}); err != nil {
		log.Print("⌥⌘M: ", err)
	}
	mygo.App.OnNotificationClick(a.answered)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
}

// square is the Machine's mark, unlit: an outlined square, black on clear for macOS to tint.
func square() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := image.NewUniform(color.NRGBA{A: 255})
	for _, r := range []image.Rectangle{
		image.Rect(6, 6, 26, 9), image.Rect(6, 23, 26, 26),
		image.Rect(6, 9, 9, 23), image.Rect(23, 9, 26, 23),
	} {
		draw.Draw(img, r, ink, image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	a := &shell{ctx: ctx}
	mygo.App.SetName("Analog Interface")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true; cancel() })
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
