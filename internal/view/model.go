// Package view draws the Machine: the panel under the menu bar, the desk CRT and the settings, from one Model of
// signals that the app changes on the main thread.
package view

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pseudoyu/analog-interface/internal/look"
	"github.com/pseudoyu/analog-interface/internal/machine"
	"github.com/pseudoyu/analog-interface/internal/site"
	"github.com/pseudoyu/analog-interface/internal/sound"
	"github.com/pseudoyu/analog-interface/internal/term"
)

// Channels, as the site numbers them.
const (
	ChTerm   = 1
	ChDaily  = 2
	ChTrace  = 3
	ChAssets = 4
)

// ChannelNames are the keys under the glass.
var ChannelNames = [...]string{ChTerm: "TERM", ChDaily: "DAILY", ChTrace: "TRACE", ChAssets: "ASSETS"}

// Visitor is what the app keeps on the person at this Mac: their Number and how many records they opened from it.
type Visitor struct {
	Number string
	Opened int
}

// Looks the settings offer: LIVE follows the Mac's appearance.
const (
	LookLive  = "live"
	LookDay   = "day"
	LookNight = "night"
)

// Settings are what the person chose, kept across launches.
type Settings struct {
	// Bar is what the menu bar shows beside the square: machine.ShowAgents, ShowClock or ShowOnly
	Bar string
	// RingDaily and RingRecord ring line 4 for a new Daily post and a new record; Wipe clears the TERM at Tokyo midnight
	RingDaily, RingRecord, Wipe bool
	Sound                       bool
	Look                        string
	Login                       bool
	// OnTop keeps the desk above other windows; Lamp is the desk lamp's switch, a light and nothing more
	OnTop, Lamp bool
}

// DefaultSettings are a first launch's: line 4 rings for Daily and records, the midnight wipe is off, SOUND on as on
// the site, LIVE look, not opened at login until the person says so.
func DefaultSettings() Settings {
	return Settings{Bar: machine.ShowAgents, RingDaily: true, RingRecord: true, Sound: true, Look: LookLive}
}

// Actions are what the view asks of the app. Each runs on the main thread.
type Actions struct {
	// Open opens a path of the site, or a whole URL, in the browser
	Open func(url string)
	// Desk pulls the CRT out as a window of its own
	Desk func()
	// Power quits
	Power func()
	// Ask puts a question to the Machine off the main thread, calling text with the answer so far, on the main thread;
	// done gets how it ended. Cancelling ctx closes the question.
	Ask func(ctx context.Context, q string, text func(string), done func(error))
	// Opened counts a record opened, for the visitor's class
	Opened func()
	// Play makes an event's sound; the app's board decides whether it is heard
	Play func(sound.Sfx)
	// Full puts the desk in full screen, or takes it out
	Full func()
	// Forget gives the person a new Number, with nothing opened
	Forget func()
	// Update looks for a newer version
	Update func()
	// Settings opens the settings from the panel, on the phone, which has no menu to open them from
	Settings func()
}

// Push is the phone's line for pushes: the Token the admin's server sends them to, or Err, why iOS gave none.
type Push struct{ Token, Err string }

// Model is everything the panel and the desk show. Signals are read and written on the main thread only.
type Model struct {
	Look      *ui.Signal[look.Look]
	Channel   *ui.Signal[int]
	Now       *ui.Signal[site.Signal[site.Now]]
	Daily     *ui.Signal[site.Signal[site.DailyPage]]
	Manifest  *ui.Signal[site.Signal[site.Manifest]]
	Clock     *ui.Signal[time.Time]
	Visitor   *ui.Signal[Visitor]
	Lines     *ui.Signal[[]term.Line]
	Samaritan *ui.Signal[bool]
	Blackout  *ui.Signal[bool]
	// Ringing is the Daily post or record line 4 last rang for and nobody looked at yet, "" when none
	Ringing *ui.Signal[string]
	// Record is the record the TERM's knob points at, an index into the manifest's latest
	Record *ui.Signal[int]
	// Settings are the person's choices; Section is the settings window's page
	Settings *ui.Signal[Settings]
	Section  *ui.Signal[int]
	// Glass is whether the desk's picture is on (its PWR); Degaussing is the picture wobbling after DEGAUSS
	Glass      *ui.Signal[bool]
	Degaussing *ui.Signal[bool]
	// Version is the app's, for UPDATES; Updates is what the last look for a newer one found
	Version string
	Updates *ui.Signal[string]
	// Phone is the Machine on a phone: one window, so the panel has a key for the settings, the settings one back to
	// the panel, and a PUSH page that shows Push
	Phone bool
	Push  *ui.Signal[Push]
	Do    Actions

	asking context.CancelFunc
}

func never[T any](a, b T) bool { return false }

// NewModel makes a model at the given time, before anything came from the site.
func NewModel(now time.Time, l look.Look, v Visitor, do Actions) *Model {
	return &Model{
		Look:       ui.NewSignal(l),
		Channel:    ui.NewSignal(ChTerm),
		Now:        ui.NewSignalFunc(site.Signal[site.Now]{}, never),
		Daily:      ui.NewSignalFunc(site.Signal[site.DailyPage]{}, never),
		Manifest:   ui.NewSignalFunc(site.Signal[site.Manifest]{}, never),
		Clock:      ui.NewSignal(now),
		Visitor:    ui.NewSignal(v),
		Lines:      ui.NewSignalFunc([]term.Line(nil), never),
		Samaritan:  ui.NewSignal(false),
		Blackout:   ui.NewSignal(false),
		Ringing:    ui.NewSignal(""),
		Record:     ui.NewSignal(0),
		Settings:   ui.NewSignal(DefaultSettings()),
		Section:    ui.NewSignal(0),
		Glass:      ui.NewSignal(true),
		Degaussing: ui.NewSignal(false),
		Updates:    ui.NewSignal(""),
		Push:       ui.NewSignal(Push{}),
		Do:         do,
	}
}

// play makes an event's sound, when the app gave a way to.
func (m *Model) play(e sound.Sfx) {
	if m.Do.Play != nil {
		m.Do.Play(e)
	}
}

// tune changes channel, with the static of it.
func (m *Model) tune(ch int) {
	if m.Channel.Peek() != ch {
		m.play(sound.Static)
	}
	m.Channel.Set(ch)
}

// Cancel closes the question being answered, if any: a new question replaces it.
func (m *Model) Cancel() {
	if m.asking != nil {
		m.asking()
		m.asking = nil
	}
}
