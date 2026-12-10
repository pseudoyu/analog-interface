//go:build ios

package main

import (
	"context"
	"log"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/push"
	"github.com/egoist/mygo/ui"
	"github.com/pseudoyu/analog-interface/internal/app"
	"github.com/pseudoyu/analog-interface/internal/look"
	"github.com/pseudoyu/analog-interface/internal/machine"
	"github.com/pseudoyu/analog-interface/internal/site"
	"github.com/pseudoyu/analog-interface/internal/view"
)

const (
	everyNow      = time.Minute
	everyDaily    = 5 * time.Minute
	everyManifest = time.Hour
	fetchTimeout  = 20 * time.Second
	retryAfter    = 30 * time.Second
)

type mobileApp struct {
	m      *view.Model
	st     app.State
	path   string
	client *site.Client
	post   func(func())
	ctx    context.Context
	// settings is whether the one window shows the settings, not the panel
	settings *ui.Signal[bool]
}

func (a *mobileApp) view() {
	a.post = ui.Current().Post
	a.start()
	panel, settings := a.m.Panel(func() {}), a.m.SettingsView(func() { a.settings.Set(false) })
	ui.Dynamic(func() {
		if a.settings.Get() {
			settings()
		} else {
			panel()
		}
	})
}

// register asks to send notifications, which iOS puts to the person once, and keeps the token it gives for the
// settings' PUSH page.
func (a *mobileApp) register() {
	push.OnToken(func(t string) { a.m.Push.Set(view.Push{Token: t}) })
	go func() {
		t, err := push.Register(a.ctx)
		a.post(func() {
			if err != nil {
				a.m.Push.Set(view.Push{Err: err.Error()})
				return
			}
			a.m.Push.Set(view.Push{Token: t})
		})
	}()
}

func (a *mobileApp) start() {
	a.register()
	now, daily, manifest := app.NewTicker(a.ctx, everyNow), app.NewTicker(a.ctx, everyDaily), app.NewTicker(a.ctx, everyManifest)
	go app.Poll(a.ctx, now.C, fetchTimeout, retryAfter, a.client.Now, a.post, func(v site.Now, err error) {
		sig := a.m.Now.Peek()
		if err != nil {
			sig.Failed()
		} else {
			sig.Got(v, time.Now())
		}
		a.m.Now.Set(sig)
	})
	go app.Poll(a.ctx, daily.C, fetchTimeout, retryAfter, func(ctx context.Context) (site.DailyPage, error) {
		return a.client.Daily(ctx, 0)
	}, a.post, func(v site.DailyPage, err error) {
		sig := a.m.Daily.Peek()
		if err != nil {
			sig.Failed()
		} else {
			sig.Got(v, time.Now())
		}
		a.m.Daily.Set(sig)
	})
	go app.Poll(a.ctx, manifest.C, fetchTimeout, retryAfter, a.client.Manifest, a.post, func(v site.Manifest, err error) {
		sig := a.m.Manifest.Peek()
		if err != nil {
			sig.Failed()
		} else {
			sig.Got(v, time.Now())
			if a.m.Visitor.Peek().Number == "" {
				a.m.Visitor.Set(view.Visitor{Number: machine.Issue(newest(v), time.Now())})
			}
		}
		a.m.Manifest.Set(sig)
	})
	go a.clock()
}

func (a *mobileApp) clock() {
	for {
		now := time.Now()
		t := time.NewTimer(now.Truncate(time.Minute).Add(time.Minute).Sub(now))
		select {
		case <-a.ctx.Done():
			t.Stop()
			return
		case now = <-t.C:
			a.post(func() { a.m.Clock.Set(now) })
		}
	}
}

func newest(v site.Manifest) int {
	n := v.Records
	for _, r := range v.Latest {
		if r.No > n {
			n = r.No
		}
	}
	return n
}

func (a *mobileApp) ready() {
	if err := look.Register(); err != nil {
		log.Print("fonts: ", err)
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal("data folder: ", err)
	}
	a.path = filepath.Join(dir, "state.json")
	a.st, _ = app.Load(a.path)
	a.client = site.New(mygo.App.Version())
	a.m = view.NewModel(time.Now(), view.LookFor(a.st.Settings, mygo.Theme.IsDark()), a.st.Visitor, view.Actions{
		Open: func(url string) { _ = mygo.Shell.OpenExternal(url) },
		Ask: func(ctx context.Context, q string, text func(string), done func(error)) {
			go func() {
				err := a.client.Ask(ctx, q, machine.Class(a.m.Visitor.Peek().Opened), nil, func(s string) {
					a.post(func() { text(s) })
				})
				a.post(func() { done(err) })
			}()
		},
		Opened: func() {
			v := a.m.Visitor.Peek()
			v.Opened++
			a.m.Visitor.Set(v)
		},
		Forget: func() {
			v, _, _ := a.m.Manifest.Peek().Last()
			a.m.Visitor.Set(view.Visitor{Number: machine.Issue(newest(v), time.Now())})
		},
	})
	a.m.Phone, a.settings = true, ui.NewSignal(false)
	a.m.Do.Settings = func() { a.settings.Set(true) }
	a.m.Settings.Set(a.st.Settings)
	a.m.Version = mygo.App.Version()
	mygo.NewWindow(mygo.WindowOptions{
		Title:   "The Machine",
		Content: ui.View(a.view),
	})
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mygo.App.SetName("Analog Interface")
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { cancel() })
	mygo.App.WhenReady(func() { (&mobileApp{ctx: ctx}).ready() })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
