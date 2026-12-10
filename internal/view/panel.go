package view

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/pseudoyu/analog-interface/internal/look"
	"github.com/pseudoyu/analog-interface/internal/machine"
	"github.com/pseudoyu/analog-interface/internal/site"
	"github.com/pseudoyu/analog-interface/internal/sound"
	"github.com/pseudoyu/analog-interface/internal/term"
)

// The panel's size, as the artboard draws it.
const (
	PanelW = 380
	PanelH = 580
)

const keepLines = 200

// Boot is what the glass shows before anything is typed.
var Boot = []term.Line{{T: "ASK IN PLAIN WORDS, OR TYPE help.", C: "d"}}

// color binds a style color to the model's look, so DAY and NIGHT swap without making the view again.
func (m *Model) color(pick func(look.Look) s.Color) func() s.Color {
	return func() s.Color { return pick(m.Look.Get()) }
}

func mono(size float32, w s.Weight) s.Attr {
	return s.Of(s.Font(look.Mono), s.FontSize(size), s.FontWeight(w))
}

// Panel is the view of the panel under the menu bar. hide closes it.
func (m *Model) Panel(hide func()) func() {
	return func() {
		ui.Shortcut(0, ui.KeyEscape, hide)
		ui.Shortcut(ui.Cmd, ui.KeyW, hide)
		m.channelKeys()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(m.color(func(l look.Look) s.Color { return l.Face }))).Children(func() {
			m.titleBar("▣ THE MACHINE")
			ui.Column().Style(s.Grow(1), s.Padding(6), s.Gap(6)).Children(func() {
				m.watchCells()
				m.crt(s.Grow(1), 11, 14)
				m.controls()
			})
			m.footer()
		})
	}
}

func (m *Model) channelKeys() {
	for n, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
		ui.Shortcut(ui.Cmd, k, func() { m.tune(n + 1) })
	}
}

func (m *Model) titleBar(name string) {
	yellow := m.color(func(l look.Look) s.Color { return l.TitleText })
	ui.Row().Style(
		s.Height(24), s.PaddingX(8), s.Gap(8), s.Align(s.Center),
		s.Background(func() s.Color {
			if m.Samaritan.Get() {
				return m.Look.Get().Danger
			}
			return m.Look.Get().Title
		}),
	).Children(func() {
		ui.Text(func() string {
			if m.Samaritan.Get() {
				return "SAMARITAN · ACTIVE"
			}
			return name
		}).Style(mono(11, s.Semibold), s.LetterSpacing(0.6), s.TextColor(yellow), s.NoWrap(true))
		ui.Text(func() string {
			first := ""
			if v, _, ok := m.Manifest.Get().Last(); ok {
				first = v.First
			}
			return machine.Day(first, m.Clock.Get())
		}).Style(mono(11, s.Medium), s.LetterSpacing(0.6), s.TextColor(m.color(func(l look.Look) s.Color { return l.TitleDim })), s.NoWrap(true))
		ui.Spacer()
		ui.Text(func() string { return machine.Clock(m.Clock.Get()) }).Style(mono(11, s.Semibold), s.LetterSpacing(0.6), s.TextColor(yellow), s.NoWrap(true))
	})
}

// cell is one watch cell: a pressed well, its label dim and its value dark. tag sets the label as the yellow tag of
// the site's identity boxes (ADMIN).
func (m *Model) cell(label string, value func() string, tag bool, grow float32) {
	ui.Row().Style(
		s.Grow(grow), s.Basis(0), s.MinWidth(0), s.Height(22), s.PaddingX(4), s.Gap(6), s.Align(s.Center),
		s.Background(m.color(func(l look.Look) s.Color { return l.Surface })),
		s.Shadow(func() s.BoxShadow { return s.BoxShadow{X: 1, Y: 1, Color: m.Look.Get().EdgeK, Inset: true} }),
	).Children(func() {
		if tag {
			ui.Text(label).Style(mono(10, s.Bold), s.PaddingX(4), s.LetterSpacing(0.6), s.NoWrap(true),
				s.Background(m.color(func(l look.Look) s.Color { return l.Mark })), s.TextColor(m.color(func(l look.Look) s.Color { return l.MarkKey })))
		} else {
			ui.Text(label).Style(mono(10, s.Medium), s.TextColor(m.color(func(l look.Look) s.Color { return l.TextMuted })), s.NoWrap(true))
		}
		ui.Text(value).Style(mono(10, s.Semibold), s.TextColor(m.color(func(l look.Look) s.Color { return l.Text })), s.NoWrap(true), s.Ellipsis("…"))
	})
}

// live is /api/now while its signal holds; never an old answer as if it were now.
func (m *Model) live() (site.Now, bool) {
	sig := m.Now.Get()
	n, ok := sig.Live()
	if !ok || n.Down {
		return n, false
	}
	return n, true
}

func (m *Model) watchCells() {
	ui.Row().Style(s.Gap(4)).Children(func() {
		m.cell("ADMIN", func() string {
			n, ok := m.live()
			switch {
			case !ok || n.Admin == nil:
				return "?"
			case !n.Admin.Online:
				return "AWAY"
			case n.Admin.Screen != nil && !*n.Admin.Screen:
				return "ONLINE · SCREEN OFF"
			case n.Admin.Screen != nil:
				return "ONLINE · SCREEN ON"
			}
			return "ONLINE"
		}, true, 2)
		m.cell("ASSETS", func() string {
			n, ok := m.live()
			if !ok || n.Agents == nil {
				return "--"
			}
			return fmt.Sprintf("%02d", n.Agents.N)
		}, false, 1)
		m.cell("ASAKUSA", func() string {
			n, ok := m.live()
			if !ok || n.Weather == nil || n.Weather.Temp == nil {
				return "--"
			}
			return fmt.Sprintf("%s %.0f°", strings.ToUpper(n.Weather.Kind), *n.Weather.Temp)
		}, false, 1.2)
	})
}

// crt is the beige case and its glass, which shows the channel on now, and under it the channel keys and the knob.
// size is the glass's text size, rows how many lines of the TERM it has room for.
func (m *Model) crt(grow s.Attr, size float32, rows int) {
	face := m.color(func(l look.Look) s.Color { return l.FaceA })
	// PWR folds the picture to a line and then a dot, and back; DEGAUSS bends it. Reduced motion skips both.
	pwr := ui.AnimateTo(func() float32 {
		if m.Glass.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseInOut})
	wobble := ui.AnimateTo(func() float32 {
		if m.Degaussing.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 150 * time.Millisecond})
	ui.Column().Style(grow, s.Padding(8), s.Background(face), s.BorderWidth(1), s.BorderColor(m.color(func(l look.Look) s.Color { return l.EdgeK }))).Children(func() {
		glass := ui.Column().Style(s.Grow(1), s.Radius(12), s.Overflow(s.Clip), s.Padding(10, 12), s.Gap(2)).
			Label("Glass").
			Draw(func(p *ui.Painter, r ui.Rect) {
				navy := m.Look.Get().Term
				if m.Samaritan.Get() {
					navy = s.RGB(40, 6, 4)
				}
				w := wobble.Get()
				if p.ReduceMotion() {
					w = 0
				}
				a := pwr.Get()
				if a >= 1 {
					look.Glass.Draw(p, r, shader.Options{Uniforms: map[string]any{"Navy": navy, "Wobble": w}, Radius: 12})
					return
				}
				p.Fill(r, s.Hex("#050607"), 12)
				switch {
				case a > 0.5:
					// the picture squeezed to a band, then a line
					h := max(r.H*(a-0.5)*2, 2)
					look.Glass.Draw(p, ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}, shader.Options{Uniforms: map[string]any{"Navy": navy, "Wobble": float32(0)}})
				case a > 0:
					// the line drawn in to a bright dot
					w := max(r.W*a*2, 2)
					p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + r.H/2 - 1, W: w, H: 2}, m.Look.Peek().TermText, 1)
				}
			})
		repaint(glass, func() { m.Look.Get(); m.Samaritan.Get(); pwr.Get(); wobble.Get() })
		glass.Children(func() {
			ui.Dynamic(func() {
				if m.Blackout.Get() || !m.Glass.Get() {
					return
				}
				switch m.Channel.Get() {
				case ChDaily:
					m.daily(size)
				case ChTrace:
					m.trace(size)
				case ChAssets:
					m.assets(size)
				default:
					m.termChannel(size, rows)
				}
			})
		})
		m.channelStrip()
	})
}

// glow is a line of the glass: "" plain, "d" dim, "ok" the accent, "red" the other machine.
func (m *Model) glow(c string) func() s.Color {
	return func() s.Color {
		l := m.Look.Get()
		switch {
		case m.Samaritan.Get() || c == "red":
			return s.Hex("#ff5a4a")
		case c == "d":
			return l.TermDim
		case c == "ok":
			return l.TermAccent
		}
		return l.TermText
	}
}

func (m *Model) line(t string, c string, size float32) ui.Element {
	return ui.Text(t).Style(mono(size, s.Medium), s.TextColor(m.glow(c)))
}

func (m *Model) head(t string, size float32) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MarginBottom(4)).Children(func() {
		ui.Text(fmt.Sprintf("CH %d", m.Channel.Peek())).Style(mono(9, s.Bold), s.PaddingX(4), s.Background(m.color(func(l look.Look) s.Color { return l.Mark })), s.TextColor(m.color(func(l look.Look) s.Color { return l.MarkKey })))
		m.line(t, "d", size-1)
	})
}

// lost is the SIGNAL LOST line, with when the last good answer came.
func (m *Model) lost(at time.Time, size float32) {
	m.line("SIGNAL LOST", "", size)
	if !at.IsZero() {
		m.line("LAST "+machine.Clock(at), "d", size)
	}
}

// termChannel shows the last rows lines typed and answered, newest at the bottom, as a CRT scrolls.
func (m *Model) termChannel(size float32, rows int) {
	m.head("TERM · ASK THE MACHINE", size)
	ui.Column().Style(s.Grow(1), s.Height(0), s.Overflow(s.Clip), s.Gap(1)).Children(func() {
		ui.Dynamic(func() {
			lines := m.Lines.Get()
			if len(lines) == 0 {
				lines = Boot
			}
			lines = lines[max(0, len(lines)-rows):]
			for _, l := range lines {
				m.line(l.T, l.C, size)
			}
		})
	})
	m.knob(size)
	draft := ui.NewSignal("")
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MarginTop(4)).Children(func() {
		m.line(">#", "ok", size)
		ui.TextInput(draft).Placeholder("ask, or help").
			OnSubmit(func() {
				m.play(sound.Key)
				q := draft.Peek()
				draft.Set("")
				m.Run(q)
			}).
			Label("Ask the Machine").
			Style(s.Grow(1), mono(size, s.Medium), s.TextColor(m.glow("")), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0),
				s.CaretColor(m.color(func(l look.Look) s.Color { return l.TermAccent }))).
			AutoFocus()
	})
}

// record is the line on the TERM the knob points at: one of the newest records, opened on a click.
func (m *Model) knob(size float32) {
	ui.Text(func() string {
		l := m.latest()
		if len(l) == 0 {
			return "RECORDS · NONE YET"
		}
		r := l[min(m.Record.Get(), len(l)-1)]
		return fmt.Sprintf("[R-%03d] %s · %s", r.No, r.Date, r.Title)
	}).Label("Open the record").
		Style(mono(size, s.Medium), s.MarginTop(6), s.TextColor(m.glow("ok")), s.NoWrap(true), s.Ellipsis("…"), s.Cursor(s.CursorPointer)).
		OnClick(func() {
			l := m.latest()
			if len(l) == 0 {
				return
			}
			m.Do.Open(site.Origin + l[min(m.Record.Peek(), len(l)-1)].Path)
			m.Do.Opened()
		})
}

// channelStrip is the row under the glass: the four channel keys, the one on framed in yellow, and the RECORD knob,
// which turns through the newest records and brings the TERM up on the one it points at.
func (m *Model) channelStrip() {
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MarginTop(8)).Children(func() {
		for n := ChTerm; n <= ChAssets; n++ {
			m.key(fmt.Sprintf("%d %s", n, ChannelNames[n]), func() bool { return m.Channel.Get() == n }, func() { m.tune(n) })
		}
		ui.Spacer()
		knob := ui.Box().Label("Record knob").
			Style(s.Width(28), s.Height(28), s.Radius(14), s.Background(s.Hex("#0e0e0d")), s.Cursor(s.CursorPointer),
				s.Shadow(s.BoxShadow{Y: 2, Color: s.Hex("#8c8471")})).
			Draw(func(p *ui.Painter, r ui.Rect) {
				n := max(1, len(m.latest()))
				a := float64(m.Record.Get())/float64(n)*2*math.Pi - math.Pi/4
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				p.Line(cx+float32(4*math.Sin(a)), cy-float32(4*math.Cos(a)), cx+float32(11*math.Sin(a)), cy-float32(11*math.Cos(a)), 2, m.Look.Peek().TermText)
			})
		repaint(knob, func() { m.Record.Get(); m.latest(); m.Look.Get() })
		knob.OnClick(func() {
			if n := len(m.latest()); n > 0 {
				m.play(sound.Detent)
				m.Record.Set((m.Record.Peek() + 1) % n)
				m.tune(ChTerm)
			}
		})
	})
}

func (m *Model) latest() []site.Record {
	v, _, _ := m.Manifest.Get().Last()
	return v.Latest
}

// Daily times are UTC; the glass prints them in Tokyo.
func tokyoTime(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return "--"
	}
	return t.In(machine.Tokyo).Format("01-02 15:04")
}

func (m *Model) daily(size float32) {
	m.head("DAILY · THE ADMIN PRINTS", size)
	sig := m.Daily.Get()
	page, ok := sig.Live()
	if !ok {
		_, at, _ := sig.Last()
		m.lost(at, size)
		return
	}
	for i, p := range page.Posts {
		if i == 9 {
			break
		}
		title := p.Title
		if title == "" {
			title = "(PHOTO)"
		}
		ui.Row().Style(s.Gap(8), s.Cursor(s.CursorPointer)).Label(title).Children(func() {
			m.line(tokyoTime(p.Datetime), "d", size)
			m.line(title, "", size).Style(s.Grow(1), s.NoWrap(true), s.Ellipsis("…"))
		}).OnClick(func() {
			m.Do.Open(fmt.Sprintf("%s/daily?at=%d", site.Origin, p.ID))
		})
	}
}

// nodes counts the admin's machines, how many are on and how many busy, without naming one.
func nodes(all map[string]site.Node) string {
	on, busy := 0, 0
	for _, n := range all {
		if n.On != nil && *n.On {
			on++
		}
		if n.Load == "busy" {
			busy++
		}
	}
	return fmt.Sprintf("NODES %02d/%02d ON · %02d BUSY", on, len(all), busy)
}

func (m *Model) trace(size float32) {
	m.head("TRACE · ASAKUSA, TOKYO", size)
	sig := m.Now.Get()
	n, ok := m.live()
	if !ok {
		_, at, _ := sig.Last()
		m.lost(at, size)
		return
	}
	if w := n.Weather; w != nil && w.Temp != nil {
		part := "NIGHT"
		if w.Day != nil && *w.Day {
			part = "DAY"
		}
		m.line(fmt.Sprintf("ASAKUSA · %.1f°C · %s · %s", *w.Temp, strings.ToUpper(w.Kind), part), "", size)
		m.line("SUNRISE "+w.Sunrise+" · SUNSET "+w.Sunset, "d", size)
	}
	if len(n.Nodes) > 0 {
		m.line("", "", size)
		m.line(nodes(n.Nodes), "", size)
	}
	if n.Days != nil && len(n.Days.Next) > 0 {
		d := n.Days.Next[0]
		m.line("", "", size)
		m.line("NEXT  "+d.From+" · "+strings.ToUpper(d.En), "d", size)
	}
	if n.Leaves != nil {
		for _, t := range n.Leaves.Trees {
			m.line("LEAVES · "+strings.ToUpper(t.Tree)+" TURNED "+t.Turned, "d", size)
		}
	}
}

func (m *Model) assets(size float32) {
	m.head("ASSETS · RUNNING NOW", size)
	sig := m.Now.Get()
	n, ok := m.live()
	if !ok || n.Agents == nil {
		_, at, _ := sig.Last()
		m.lost(at, size)
		return
	}
	m.line(fmt.Sprintf("%02d AGENTS RUNNING", n.Agents.N), "ok", size)
	m.line("", "", size)
	for _, k := range []string{"claude", "codex", "gemini", "alma"} {
		c := n.Agents.Kinds[k]
		m.line(fmt.Sprintf("%-7s %02d %s", strings.ToUpper(k), c, strings.Repeat("▮", min(c, 20))), "", size)
	}
}

func (m *Model) key(label string, on func() bool, click func()) {
	m.button(label, label, on, true, click)
}

// button is a key on the case, its face pressed while on. mark frames the pressed one in yellow, for the key that is
// the focus (the channel on); a switch (LAMP, ON or OFF) is only pressed. label names it for VoiceOver and tests.
func (m *Model) button(text, label string, on func() bool, mark bool, click func()) {
	b := ui.Button(text).Label(label).OnClick(func() { m.play(sound.Key); click() }).Style(
		mono(10, s.Semibold), s.LetterSpacing(0.6), s.Height(24), s.PaddingX(8), s.Radius(0), s.BorderWidth(1),
		s.BorderColor(m.color(func(l look.Look) s.Color { return l.EdgeK })),
		s.TextColor(m.color(func(l look.Look) s.Color { return l.Text })),
		s.Background(func() s.Color {
			if on() {
				return m.Look.Get().FacePress
			}
			return m.Look.Get().FaceA
		}),
	).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if mark && on() {
			corners(p, r, m.Look.Peek().Mark)
		}
	})
	if mark {
		repaint(b, func() { on(); m.Look.Get() })
	}
}

// repaint paints el's Draw again whenever what reads reads changes: a Draw is painted once, and again only when asked.
func repaint(el ui.Element, reads func()) {
	ui.Effect(func() {
		reads()
		el.Repaint()
	})
}

// corners is the yellow four-corner mark of focus, 4 DIPs outside r.
func corners(p *ui.Painter, r ui.Rect, c s.Color) {
	const o, l, w = 4, 8, 2
	x0, y0, x1, y1 := r.X-o, r.Y-o, r.X+r.W+o, r.Y+r.H+o
	for _, q := range [][4]float32{
		{x0, y0, l, w}, {x0, y0, w, l}, {x1 - l, y0, l, w}, {x1 - w, y0, w, l},
		{x0, y1 - w, l, w}, {x0, y1 - l, w, l}, {x1 - l, y1 - w, l, w}, {x1 - w, y1 - l, w, l},
	} {
		p.Fill(ui.Rect{X: q[0], Y: q[1], W: q[2], H: q[3]}, c, 0)
	}
}

func (m *Model) controls() {
	ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
		m.key("OPEN SITE ↗", func() bool { return false }, func() { m.Do.Open(site.Origin) })
		if m.Phone {
			ui.Spacer()
			m.key("SET", func() bool { return false }, func() { m.Do.Settings() })
			return
		}
		m.key("DESK", func() bool { return false }, func() { m.Do.Desk() })
		ui.Spacer()
		ui.Text("⌥⌘M").Label("Shortcut ⌥⌘M").Style(mono(10, s.Semibold), s.Height(24), s.PaddingX(8), s.Align(s.Center),
			s.Background(m.color(func(l look.Look) s.Color { return l.PrimaryB })), s.TextColor(m.color(func(l look.Look) s.Color { return l.TermText })))
		m.key("PWR", func() bool { return false }, func() { m.Do.Power() })
	})
}

func (m *Model) footer() {
	ui.Row().Style(s.Gap(4), s.Padding(4)).Children(func() {
		m.cell("VISITOR", func() string {
			v := m.Visitor.Get()
			return v.Number + " · " + machine.Class(v.Opened)
		}, false, 2)
		m.cell("LINE 4", func() string {
			if m.Ringing.Get() != "" {
				return "RINGING"
			}
			return "QUIET"
		}, false, 1)
	})
}

// Run answers a line typed on the TERM.
func (m *Model) Run(in string) {
	if strings.TrimSpace(in) == "" {
		return
	}
	v := m.Visitor.Peek()
	man, _, _ := m.Manifest.Peek().Last()
	r := term.Run(in, term.Env{
		Number: v.Number, Opened: v.Opened, Records: man.Records, First: man.First, Now: m.Clock.Peek(),
		Samaritan: m.Samaritan.Peek(),
	})
	m.add(append([]term.Line{{T: "> " + strings.TrimSpace(in), C: "d"}}, r.Lines...)...)
	c := ui.Current()
	switch r.Do {
	case term.DoOpen:
		m.Do.Open(site.Origin + r.Path)
	case term.DoChannel:
		m.tune(r.Channel)
	case term.DoClear:
		m.Lines.Set(nil)
	case term.DoBlackout:
		m.Blackout.Set(true)
		c.After(2*time.Second, func() { m.Blackout.Set(false) })
	case term.DoSamaritan:
		m.Samaritan.Set(true)
		m.play(sound.Samaritan)
		c.After(10*time.Second, func() {
			if m.Samaritan.Peek() {
				m.Samaritan.Set(false)
				m.add(term.Restored)
			}
		})
	case term.DoIceNine:
		m.Samaritan.Set(false)
	case term.DoAsk:
		m.ask(r.Ask)
	}
}

func (m *Model) add(ls ...term.Line) {
	lines := append(append([]term.Line(nil), m.Lines.Peek()...), ls...)
	if len(lines) > keepLines {
		lines = lines[len(lines)-keepLines:]
	}
	m.Lines.Set(lines)
}

// ask types the Machine's answer into one line as it streams; a new question ends the old one.
func (m *Model) ask(q string) {
	m.Cancel()
	ctx, cancel := context.WithCancel(context.Background())
	m.asking = cancel
	m.add(term.Line{T: "…", C: "d"})
	at := len(m.Lines.Peek()) - 1
	set := func(t, c string) {
		lines := append([]term.Line(nil), m.Lines.Peek()...)
		if at < len(lines) {
			lines[at] = term.Line{T: t, C: c}
			m.Lines.Set(lines)
		}
	}
	m.Do.Ask(ctx, q, func(t string) { set(t, "") }, func(err error) {
		var wait site.Waiting
		switch {
		case err == nil, errors.Is(err, context.Canceled):
		case errors.As(err, &wait):
			set(fmt.Sprintf("TOO MANY QUESTIONS. ASK AGAIN IN %d S.", wait.Seconds), "d")
		case errors.Is(err, site.ErrOffline):
			set("THE MACHINE IS OFFLINE.", "d")
		case errors.Is(err, site.ErrBroke):
			m.add(term.Line{T: "SIGNAL LOST · PARTIAL ANSWER", C: "d"})
		default:
			set("SIGNAL LOST.", "")
		}
	})
}
