package view

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pseudoyu/analog-interface/internal/look"
	"github.com/pseudoyu/analog-interface/internal/site"
	"github.com/pseudoyu/analog-interface/internal/sound"
)

func TestMain(m *testing.M) {
	if err := look.Register(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func fixture[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	b, err := os.ReadFile(filepath.Join("..", "site", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

var at = time.Date(2026, 12, 8, 2, 50, 0, 0, time.FixedZone("JST", 9*3600))

type opened struct {
	urls   []string
	asked  []string
	reply  string
	sounds []sound.Sfx
	full   int
	forget int
	update int
}

// panel is the panel with what the site served on 2026-12-08, and a Machine that answers reply.
func panel(t *testing.T) (*ui.Tester, *Model, *opened) {
	t.Helper()
	m, o := model(t)
	return ui.NewTester(m.Panel(func() {}), PanelW, PanelH), m, o
}

// model is the model with what the site served on 2026-12-08, and a Machine that answers reply.
func model(t *testing.T) (*Model, *opened) {
	t.Helper()
	o := &opened{reply: "THE ADMIN IS AWAY."}
	var m *Model
	m = NewModel(at, look.Day, Visitor{Number: "209-02-1208"}, Actions{
		Open:  func(u string) { o.urls = append(o.urls, u) },
		Desk:  func() {},
		Power: func() {},
		Ask: func(ctx context.Context, q string, text func(string), done func(error)) {
			o.asked = append(o.asked, q)
			text(o.reply[:4])
			text(o.reply)
			done(nil)
		},
		Opened: func() {
			v := m.Visitor.Peek()
			v.Opened++
			m.Visitor.Set(v)
		},
		Play:   func(e sound.Sfx) { o.sounds = append(o.sounds, e) },
		Full:   func() { o.full++ },
		Forget: func() { o.forget++ },
		Update: func() { o.update++ },
	})
	m.Version = "0.1.0"
	var now site.Signal[site.Now]
	now.Got(fixture[site.Now](t, "now.json"), at.Add(-time.Minute))
	m.Now.Set(now)
	var daily site.Signal[site.DailyPage]
	daily.Got(fixture[site.DailyPage](t, "daily.json"), at)
	m.Daily.Set(daily)
	var man site.Signal[site.Manifest]
	man.Got(fixture[site.Manifest](t, "machine.json"), at)
	m.Manifest.Set(man)
	return m, o
}

// snap keeps the frame as a PNG for a person to hold against the artboard: $SNAPSHOTS, else the test's temp dir.
func snap(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("SNAPSHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestTitleAndCells(t *testing.T) {
	tt, _, _ := panel(t)
	for _, want := range []string{"▣ THE MACHINE", "DAY 2,437", "02:50 JST", "ONLINE · SCREEN ON", "16", "RAIN 11°", "209-02-1208", "IRRELEVANT", "QUIET"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	snap(t, tt, "panel-term")
}

func TestChannels(t *testing.T) {
	tt, m, o := panel(t)
	for _, c := range []struct {
		key, shows, name string
	}{
		{"2 DAILY", "starred ryokun6/ryos", "panel-daily"},
		{"3 TRACE", "ASAKUSA · 11.1°C · RAIN · NIGHT", "panel-trace"},
		{"4 ASSETS", "16 AGENTS RUNNING", "panel-assets"},
		{"1 TERM", "ASK IN PLAIN WORDS, OR TYPE help.", "panel-term-again"},
	} {
		if err := tt.Click(c.key); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText(c.shows) {
			t.Errorf("%s: no %q in %q", c.key, c.shows, tt.Texts())
		}
		snap(t, tt, c.name)
	}
	// the admin's machines are counted, never named
	tt.Click("3 TRACE")
	if !tt.HasText("NODES 03/03 ON · 01 BUSY") || tt.HasText("NODE-A") {
		t.Errorf("trace nodes: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.Key3)
	if m.Channel.Peek() != ChTrace {
		t.Errorf("⌘3 left channel %d", m.Channel.Peek())
	}
	tt.Click("2 DAILY")
	tt.Click("🌟 starred ryokun6/ryos")
	if len(o.urls) != 1 || o.urls[0] != "https://www.pseudoyu.com/daily?at=4694" {
		t.Errorf("opened %q", o.urls)
	}
}

func typeLine(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	if err := tt.Focus("Ask the Machine"); err != nil {
		t.Fatal(err)
	}
	tt.Type(s)
	tt.Key(0, ui.KeyEnter)
}

func TestTermAnswersItself(t *testing.T) {
	tt, m, o := panel(t)
	typeLine(t, tt, "whoami")
	if !tt.HasText("VISITOR 1208. CLASSIFIED IRRELEVANT.") || !tt.HasText("> whoami") {
		t.Fatalf("texts %q", tt.Texts())
	}
	typeLine(t, tt, "cd blog")
	if len(o.urls) != 1 || o.urls[0] != "https://www.pseudoyu.com/posts" {
		t.Errorf("cd opened %q", o.urls)
	}
	typeLine(t, tt, "ch 4")
	if m.Channel.Peek() != ChAssets {
		t.Errorf("ch 4 left channel %d", m.Channel.Peek())
	}
	if len(o.asked) != 0 {
		t.Errorf("asked the Machine %q", o.asked)
	}
	snap(t, tt, "panel-assets-typed")
}

func TestTermAsksTheMachine(t *testing.T) {
	tt, _, o := panel(t)
	typeLine(t, tt, "where is the admin?")
	if len(o.asked) != 1 || o.asked[0] != "where is the admin?" {
		t.Fatalf("asked %q", o.asked)
	}
	if !tt.HasText("THE ADMIN IS AWAY.") || tt.HasText("…") {
		t.Fatalf("texts %q", tt.Texts())
	}
	snap(t, tt, "panel-term-answer")
}

func TestTermRefusals(t *testing.T) {
	tt, m, _ := panel(t)
	m.Do.Ask = func(ctx context.Context, q string, text func(string), done func(error)) {
		done(site.Waiting{Seconds: 42})
	}
	typeLine(t, tt, "and now?")
	if !tt.HasText("TOO MANY QUESTIONS. ASK AGAIN IN 42 S.") {
		t.Fatalf("texts %q", tt.Texts())
	}
}

func TestSignalLostShowsNoOldNumbers(t *testing.T) {
	tt, m, _ := panel(t)
	sig := m.Now.Peek()
	sig.Failed()
	sig.Failed()
	m.Now.Set(sig)
	tt.Frame()
	tt.Click("4 ASSETS")
	if !tt.HasText("SIGNAL LOST") || !tt.HasText("LAST 02:49 JST") {
		t.Errorf("texts %q", tt.Texts())
	}
	for _, old := range []string{"16 AGENTS", "ONLINE", "RAIN 11"} {
		if tt.HasText(old) {
			t.Errorf("%q still shows while the signal is lost", old)
		}
	}
	tt.Click("3 TRACE")
	if !tt.HasText("SIGNAL LOST") || tt.HasText("NODES") {
		t.Errorf("trace: %q", tt.Texts())
	}
	snap(t, tt, "panel-signal-lost")
}

func TestSamaritanForTenSeconds(t *testing.T) {
	tt, m, _ := panel(t)
	typeLine(t, tt, "samaritan")
	if !m.Samaritan.Peek() || !tt.HasText("SAMARITAN · ACTIVE") {
		t.Fatalf("texts %q", tt.Texts())
	}
	snap(t, tt, "panel-samaritan")
	tt.Advance(11 * time.Second)
	if m.Samaritan.Peek() || !tt.HasText("RESTORED. THOSE TEN SECONDS WERE NOT ME.") {
		t.Fatalf("after ten seconds: %q", tt.Texts())
	}
}

func TestKnobOpensARecord(t *testing.T) {
	tt, m, o := panel(t)
	if !tt.HasText("[R-209] 2026-06-07") {
		t.Fatalf("texts %q", tt.Texts())
	}
	tt.Click("Record knob")
	if m.Record.Peek() != 1 || !tt.HasText("[R-208]") {
		t.Fatalf("knob at %d: %q", m.Record.Peek(), tt.Texts())
	}
	tt.Click("Open the record")
	if len(o.urls) != 1 || !strings.HasPrefix(o.urls[0], "https://www.pseudoyu.com/") || m.Visitor.Peek().Opened != 1 {
		t.Fatalf("opened %q, visitor %+v", o.urls, m.Visitor.Peek())
	}
}

func TestPanelSounds(t *testing.T) {
	tt, _, o := panel(t)
	tt.Click("2 DAILY")
	tt.Click("2 DAILY")
	tt.Click("Record knob")
	typeLine(t, tt, "whoami")
	want := []sound.Sfx{sound.Key, sound.Static, sound.Key, sound.Detent, sound.Static, sound.Key}
	if fmt.Sprint(o.sounds) != fmt.Sprint(want) {
		t.Errorf("sounds %v, want %v", o.sounds, want)
	}
}
