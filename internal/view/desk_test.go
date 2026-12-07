package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pseudoyu/analog-interface/internal/look"
	"github.com/pseudoyu/analog-interface/internal/machine"
	"github.com/pseudoyu/analog-interface/internal/sound"
)

func desk(t *testing.T) (*ui.Tester, *Model, *opened) {
	t.Helper()
	m, o := model(t)
	return ui.NewTester(m.Desk(func() {}), DeskW, DeskH), m, o
}

func TestDeskKeys(t *testing.T) {
	tt, m, o := desk(t)
	if !tt.HasText("▣ THE MACHINE — DESK") || !tt.HasText("SIMULATE") {
		t.Fatalf("texts %q", tt.Texts())
	}
	snap(t, tt, "desk")
	tt.Click("LAMP")
	tt.Click("PIN")
	if st := m.Settings.Peek(); !st.Lamp || !st.OnTop {
		t.Errorf("LAMP and PIN left %+v", st)
	}
	tt.Click("3 TRACE")
	snap(t, tt, "desk-lamp")
	tt.Click("FULL")
	if o.full != 1 {
		t.Errorf("FULL called %d times", o.full)
	}
	o.sounds = nil
	tt.Click("DEGAUSS")
	if !m.Degaussing.Peek() {
		t.Error("DEGAUSS did not bend the picture")
	}
	tt.Advance(time.Second)
	if m.Degaussing.Peek() {
		t.Error("the picture still bends after 0.9 s")
	}
	if fmt.Sprint(o.sounds) != fmt.Sprint([]sound.Sfx{sound.Key, sound.Degauss}) {
		t.Errorf("DEGAUSS sounds %v", o.sounds)
	}
}

func TestDeskSimulate(t *testing.T) {
	tt, m, o := desk(t)
	tt.Click("4 ASSETS")
	tt.Click("SIMULATE")
	if m.Channel.Peek() != ChTerm || len(o.asked) != 1 || o.asked[0] != "random" {
		t.Errorf("channel %d, asked %q", m.Channel.Peek(), o.asked)
	}
}

// glassMiddle is the colour at the middle of the glass.
func glassMiddle(tt *ui.Tester) (r, g, b uint32) {
	img := tt.Image()
	bounds := img.Bounds()
	r, g, b, _ = img.At(bounds.Dx()/2, bounds.Dy()*2/5).RGBA()
	return r >> 8, g >> 8, b >> 8
}

func TestDeskPower(t *testing.T) {
	tt, m, o := desk(t)
	o.sounds = nil
	tt.Click("PWR")
	if m.Glass.Peek() || tt.HasText("ASK IN PLAIN WORDS, OR TYPE help.") {
		t.Fatalf("PWR left the picture on: %q", tt.Texts())
	}
	if fmt.Sprint(o.sounds) != fmt.Sprint([]sound.Sfx{sound.Key, sound.Latch, sound.Off}) {
		t.Errorf("PWR off sounds %v", o.sounds)
	}
	// the picture folds over 220 ms: at once the middle still glows, after it the middle is dark
	tt.Frame()
	if r, g, b := glassMiddle(tt); r+g+b < 60 {
		t.Errorf("the glass went dark at once: %d,%d,%d", r, g, b)
	}
	tt.Advance(300 * time.Millisecond)
	if r, g, b := glassMiddle(tt); r+g+b > 30 {
		t.Errorf("the glass still shows after the fold: %d,%d,%d", r, g, b)
	}
	snap(t, tt, "desk-off")
	tt.Click("PWR")
	tt.Advance(300 * time.Millisecond)
	if !m.Glass.Peek() || !tt.HasText("ASK IN PLAIN WORDS, OR TYPE help.") {
		t.Errorf("PWR did not bring the picture back: %q", tt.Texts())
	}
	if tt.Click("SIMULATE"); len(o.asked) != 1 {
		t.Errorf("SIMULATE with the picture on asked %q", o.asked)
	}
}

func TestDeskPowerReducedMotion(t *testing.T) {
	tt, _, _ := desk(t)
	tt.SetReduceMotion(true)
	tt.Click("PWR")
	tt.Frame()
	if r, g, b := glassMiddle(tt); r+g+b > 30 {
		t.Errorf("with reduced motion the glass still folds: %d,%d,%d", r, g, b)
	}
}

func TestLookFor(t *testing.T) {
	for _, c := range []struct {
		look string
		dark bool
		want look.Look
	}{
		{LookLive, false, look.Day}, {LookLive, true, look.Night},
		{LookDay, true, look.Day}, {LookNight, false, look.Night},
	} {
		if got := LookFor(Settings{Look: c.look}, c.dark); got != c.want {
			t.Errorf("%s, dark %v: wrong look", c.look, c.dark)
		}
	}
}

func settingsView(t *testing.T) (*ui.Tester, *Model, *opened) {
	t.Helper()
	m, o := model(t)
	return ui.NewTester(m.SettingsView(func() {}), SettingsW, SettingsH), m, o
}

func TestSettingsSwitches(t *testing.T) {
	tt, m, o := settingsView(t)
	if m.Settings.Peek() != DefaultSettings() {
		t.Fatalf("first launch %+v", m.Settings.Peek())
	}
	steps := []struct{ page, key, snap string }{
		{"MACHINE", "SHOWS CLOCK", "settings-machine"},
		{"MACHINE", "OPEN AT LOGIN ON", ""},
		{"LINE 4", "NEW DAILY POST OFF", "settings-line4"},
		{"LINE 4", "WIPE THE TERM AT TOKYO MIDNIGHT ON", ""},
		{"SOUND", "SOUND OFF", ""},
		{"LOOK", "LOOK NIGHT", ""},
		{"VISITOR", "FORGET ME", "settings-visitor"},
		{"UPDATES", "CHECK NOW", ""},
	}
	for _, st := range steps {
		if err := tt.Click(st.page); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(st.key); err != nil {
			t.Fatalf("%s: %v in %q", st.page, err, tt.Texts())
		}
		if st.snap != "" {
			snap(t, tt, st.snap)
		}
	}
	want := DefaultSettings()
	want.Bar, want.Login, want.RingDaily, want.Wipe, want.Sound, want.Look = machine.ShowClock, true, false, true, false, LookNight
	if got := m.Settings.Peek(); got != want {
		t.Errorf("settings %+v, want %+v", got, want)
	}
	if o.forget != 1 || o.update != 1 {
		t.Errorf("forget %d, update %d", o.forget, o.update)
	}
	tt.Click("KEYS")
	if !tt.HasText("⌥⌘M") || !tt.HasText("OPEN THE PANEL, ON THE TERM") {
		t.Errorf("keys page %q", tt.Texts())
	}
	tt.Click("VISITOR")
	if !tt.HasText("209-02-1208") || !tt.HasText("IRRELEVANT") {
		t.Errorf("visitor page %q", tt.Texts())
	}
}
