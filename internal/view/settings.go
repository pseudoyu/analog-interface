package view

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pseudoyu/analog-interface/internal/look"
	"github.com/pseudoyu/analog-interface/internal/machine"
)

// The settings window's size, as the artboard draws it.
const (
	SettingsW = 640
	SettingsH = 580
)

// Sections are the settings window's pages, down its side.
var Sections = []string{"MACHINE", "LINE 4", "SOUND", "LOOK", "KEYS", "VISITOR", "UPDATES"}

// pages are the Sections, and on the phone PUSH after them.
func (m *Model) pages() []string {
	if !m.Phone {
		return Sections
	}
	return append(Sections[:len(Sections):len(Sections)], "PUSH")
}

// LookFor is the look the settings ask for: LIVE follows the Mac.
func LookFor(set Settings, systemDark bool) look.Look {
	switch {
	case set.Look == LookNight, set.Look != LookDay && systemDark:
		return look.Night
	}
	return look.Day
}

// change applies one change to the settings.
func (m *Model) change(fn func(*Settings)) {
	v := m.Settings.Peek()
	fn(&v)
	m.Settings.Set(v)
}

// SettingsView is the settings window. close closes it.
func (m *Model) SettingsView(close func()) func() {
	return func() {
		ui.Shortcut(ui.Cmd, ui.KeyW, close)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(m.color(func(l look.Look) s.Color { return l.Face }))).Children(func() {
			m.titleBar("▣ ANALOG INTERFACE — SETTINGS")
			ui.Row().Style(s.Grow(1), s.Padding(6), s.Gap(6), s.Align(s.Stretch)).Children(func() {
				m.side(close)
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(14, 16), s.Gap(10),
					s.Background(m.color(func(l look.Look) s.Color { return l.Surface })),
					s.Shadow(func() s.BoxShadow { return s.BoxShadow{X: 1, Y: 1, Color: m.Look.Get().EdgeK, Inset: true} }),
				).Children(func() {
					ui.Dynamic(func() {
						switch m.pages()[m.Section.Get()] {
						case "PUSH":
							m.pushPage()
						case "MACHINE":
							m.machinePage()
						case "LINE 4":
							m.line4Page()
						case "SOUND":
							m.soundPage()
						case "LOOK":
							m.lookPage()
						case "KEYS":
							m.keysPage()
						case "VISITOR":
							m.visitorPage()
						case "UPDATES":
							m.updatesPage()
						}
					})
				})
			})
		})
	}
}

// side is the list of pages; the one open is the current row, so it takes the yellow frame. On the phone a key under
// them goes back to the panel.
func (m *Model) side(close func()) {
	ui.Column().Style(s.Width(150), s.Padding(8, 6), s.Gap(4),
		s.Background(m.color(func(l look.Look) s.Color { return l.Surface })),
		s.Shadow(func() s.BoxShadow { return s.BoxShadow{X: 1, Y: 1, Color: m.Look.Get().EdgeK, Inset: true} }),
	).Children(func() {
		for i, name := range m.pages() {
			on := func() bool { return m.Section.Get() == i }
			row := ui.Text(name).Label(name).
				Style(mono(11, s.Semibold), s.LetterSpacing(0.6), s.Padding(4, 8), s.Cursor(s.CursorPointer),
					s.TextColor(func() s.Color {
						if on() {
							return m.Look.Get().Text
						}
						return m.Look.Get().TextSecondary
					}),
					s.Background(func() s.Color {
						if on() {
							return m.Look.Get().FaceB
						}
						return s.Transparent
					})).
				DrawOver(func(p *ui.Painter, r ui.Rect) {
					if on() {
						corners(p, ui.Rect{X: r.X + 3, Y: r.Y + 3, W: r.W - 6, H: r.H - 6}, m.Look.Peek().Mark)
					}
				}).
				OnClick(func() { m.Section.Set(i) })
			repaint(row, func() { on(); m.Look.Get() })
		}
		if m.Phone {
			ui.Spacer()
			m.button("← PANEL", "BACK", func() bool { return false }, false, close)
		}
	})
}

func (m *Model) heading(t string) {
	ui.Text(t).Style(mono(10, s.Semibold), s.LetterSpacing(0.6), s.TextColor(m.color(func(l look.Look) s.Color { return l.TextMuted })))
}

func (m *Model) note(t string) {
	ui.Text(t).Style(mono(11, s.Medium), s.LineHeight(1.55), s.TextColor(m.color(func(l look.Look) s.Color { return l.TextSecondary })))
}

// choice is a row of keys of which one is pressed: the setting's value. Each key is labelled "<row> <option>".
func (m *Model) choice(row string, options, values []string, get func(Settings) string, set func(*Settings, string)) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(row).Style(mono(11, s.Medium), s.TextColor(m.color(func(l look.Look) s.Color { return l.Text })))
		ui.Spacer()
		for i, o := range options {
			v := values[i]
			m.button(o, row+" "+o, func() bool { return get(m.Settings.Get()) == v }, false, func() {
				m.change(func(st *Settings) { set(st, v) })
			})
		}
	})
}

// onOff is a choice of ON and OFF for one switch.
func (m *Model) onOff(row string, get func(Settings) bool, set func(*Settings, bool)) {
	m.choice(row, []string{"ON", "OFF"}, []string{"on", "off"},
		func(st Settings) string { return map[bool]string{true: "on", false: "off"}[get(st)] },
		func(st *Settings, v string) { set(st, v == "on") })
}

func (m *Model) machinePage() {
	m.heading("MENU BAR")
	m.choice("SHOWS", []string{"AGENTS", "CLOCK", "ONLY ▣"}, []string{machine.ShowAgents, machine.ShowClock, machine.ShowOnly},
		func(st Settings) string { return st.Bar },
		func(st *Settings, v string) { st.Bar = v })
	m.note("AGENTS is how many the ADMIN has running now, from www.pseudoyu.com. CLOCK is Tokyo time.")
	m.heading("STARTUP")
	m.onOff("OPEN AT LOGIN", func(st Settings) bool { return st.Login }, func(st *Settings, v bool) { st.Login = v })
}

func (m *Model) line4Page() {
	m.heading("LINE 4 RINGS FOR")
	m.onOff("NEW DAILY POST", func(st Settings) bool { return st.RingDaily }, func(st *Settings, v bool) { st.RingDaily = v })
	m.onOff("NEW RECORD", func(st Settings) bool { return st.RingRecord }, func(st *Settings, v bool) { st.RingRecord = v })
	m.note("A ring is a notification, so Focus keeps it quiet. Clicking it opens the panel on what rang.")
	m.heading("MEMORY")
	m.onOff("WIPE THE TERM AT TOKYO MIDNIGHT", func(st Settings) bool { return st.Wipe }, func(st *Settings, v bool) { st.Wipe = v })
}

func (m *Model) soundPage() {
	m.onOff("SOUND", func(st Settings) bool { return st.Sound }, func(st *Settings, v bool) { st.Sound = v })
	m.note("Keys, the knob, changing channel, DEGAUSS and PWR. A sound answers something you did, once; nothing plays on its own.")
}

func (m *Model) lookPage() {
	m.choice("LOOK", []string{"LIVE", "DAY", "NIGHT"}, []string{LookLive, LookDay, LookNight},
		func(st Settings) string { return st.Look },
		func(st *Settings, v string) { st.Look = v })
	m.note("LIVE follows the Mac's appearance, as the site follows the browser's.")
}

// well is a sunk box of lines, a muted key and its value.
func (m *Model) well(rows [][2]string) {
	ui.Column().Style(s.Padding(6, 8), s.Gap(2), s.Background(m.color(func(l look.Look) s.Color { return l.Face })),
		s.Shadow(func() s.BoxShadow { return s.BoxShadow{X: 1, Y: 1, Color: m.Look.Get().EdgeK, Inset: true} }),
	).Children(func() {
		for _, r := range rows {
			ui.Row().Style(s.Gap(12)).Children(func() {
				ui.Text(r[0]).Style(mono(11, s.Medium), s.Width(110), s.TextColor(m.color(func(l look.Look) s.Color { return l.TextMuted })))
				ui.Text(r[1]).Style(mono(11, s.Medium), s.TextColor(m.color(func(l look.Look) s.Color { return l.Text })))
			})
		}
	})
}

func (m *Model) keysPage() {
	m.well([][2]string{
		{"⌥⌘M", "OPEN THE PANEL, ON THE TERM"},
		{"⌘1 – ⌘4", "TERM, DAILY, TRACE, ASSETS"},
		{"ESC", "CLOSE THE PANEL"},
		{"⌘W", "CLOSE THE DESK OR THIS WINDOW"},
	})
	m.note("⌥⌘M works from any app.")
}

func (m *Model) visitorPage() {
	ui.Dynamic(func() {
		v := m.Visitor.Get()
		m.well([][2]string{
			{"NUMBER", v.Number},
			{"CLASS", machine.Class(v.Opened)},
			{"OPENED", fmt.Sprintf("%d RECORDS", v.Opened)},
		})
	})
	m.note("This number lives only on this Mac. The site gives you another one.")
	ui.Row().Children(func() {
		m.button("FORGET ME", "FORGET ME", func() bool { return false }, false, func() {
			if m.Do.Forget != nil {
				m.Do.Forget()
			}
		})
	})
}

// pushPage shows the token the admin's server sends this phone's pushes to, in eights so that a narrow page wraps it,
// and a key that copies it whole.
func (m *Model) pushPage() {
	c := ui.Current()
	m.heading("DEVICE TOKEN")
	ui.Dynamic(func() {
		p := m.Push.Get()
		switch {
		case p.Token != "":
			m.note(eights(p.Token))
			ui.Row().Children(func() {
				m.button("COPY", "COPY TOKEN", func() bool { return false }, false, func() { c.WriteClipboard(p.Token) })
			})
		case p.Err != "":
			m.note("NO TOKEN: " + p.Err)
		default:
			m.note("ASKING IOS FOR ONE…")
		}
	})
}

func eights(t string) string {
	var b strings.Builder
	for i := 0; i < len(t); i += 8 {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(t[i:min(i+8, len(t))])
	}
	return b.String()
}

func (m *Model) updatesPage() {
	m.well([][2]string{{"VERSION", m.Version}})
	ui.Show(func() bool { return m.Updates.Get() != "" }, func() {
		ui.Text(m.Updates.Get).Style(mono(11, s.Medium), s.TextColor(m.color(func(l look.Look) s.Color { return l.Text })))
	})
	ui.Row().Children(func() {
		m.button("CHECK NOW", "CHECK NOW", func() bool { return false }, false, func() {
			if m.Do.Update != nil {
				m.Do.Update()
			}
		})
	})
}
