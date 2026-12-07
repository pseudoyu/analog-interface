package view

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pseudoyu/analog-interface/internal/look"
	"github.com/pseudoyu/analog-interface/internal/sound"
)

// The desk window's size as the artboard draws it, and the smallest it goes.
const (
	DeskW    = 584
	DeskH    = 580
	DeskMinW = 560
	DeskMinH = 440
)

// Desk is the CRT pulled out onto the desk: a bigger glass, the same channels and knob, and the keys of the whole
// set, SIMULATE, DEGAUSS, the lamp's switch, PIN (above other windows), FULL and PWR. close closes the window.
func (m *Model) Desk(close func()) func() {
	return func() {
		ui.Shortcut(ui.Cmd, ui.KeyW, close)
		m.channelKeys()
		room := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(m.color(func(l look.Look) s.Color { return l.Face }))).
			DrawOver(m.lamp)
		repaint(room, func() { m.Settings.Get(); m.Look.Get() })
		room.Children(func() {
			m.titleBar("▣ THE MACHINE — DESK")
			ui.Column().Style(s.Grow(1), s.Padding(8), s.Gap(8)).Children(func() {
				m.crt(s.Grow(1), 13, 18)
				m.deskKeys()
			})
			m.footer()
		})
	}
}

// lamp is the desk lamp's light falling on the case from the top right, while its switch is on.
func (m *Model) lamp(p *ui.Painter, r ui.Rect) {
	if !m.Settings.Get().Lamp {
		return
	}
	warm := m.Look.Get().Mark
	clear := warm
	warm.A, clear.A = 36, 0
	p.FillRadialGradient(r, ui.RadialGradient{
		Stops:  []ui.GradientStop{{Color: warm, At: 0}, {Color: clear, At: 1}},
		Center: ui.Point{X: 0.85, Y: 0},
		Radius: max(r.W, r.H) * 0.7,
	}, 0)
}

func (m *Model) deskKeys() {
	off := func() bool { return false }
	ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
		m.button("SIMULATE", "SIMULATE", off, false, m.simulate)
		m.button("DEGAUSS", "DEGAUSS", off, false, m.degauss)
		ui.Spacer()
		m.button("LAMP", "LAMP", func() bool { return m.Settings.Get().Lamp }, false, func() {
			v := m.Settings.Peek()
			v.Lamp = !v.Lamp
			m.Settings.Set(v)
		})
		m.button("PIN", "PIN", func() bool { return m.Settings.Get().OnTop }, false, func() {
			v := m.Settings.Peek()
			v.OnTop = !v.OnTop
			m.Settings.Set(v)
		})
		m.button("FULL", "FULL", off, false, func() {
			if m.Do.Full != nil {
				m.Do.Full()
			}
		})
		m.button("PWR", "PWR", func() bool { return !m.Glass.Get() }, false, m.power)
	})
}

// degauss bends the picture for 0.9 s, as the site's DEGAUSS; with reduced motion only its sound is left.
func (m *Model) degauss() {
	m.play(sound.Degauss)
	m.Degaussing.Set(true)
	ui.Current().After(900*time.Millisecond, func() { m.Degaussing.Set(false) })
}

// simulate is the site's SIMULATE: the TERM, the picture wobbling, and `random` typed for the person.
func (m *Model) simulate() {
	if !m.Glass.Peek() {
		return
	}
	m.tune(ChTerm)
	m.degauss()
	m.Run("random")
}

// power turns the desk's picture off or on. The app keeps running; quitting is the panel's PWR.
func (m *Model) power() {
	m.play(sound.Latch)
	on := !m.Glass.Peek()
	if on {
		m.play(sound.On)
	} else {
		m.play(sound.Off)
	}
	m.Glass.Set(on)
}
