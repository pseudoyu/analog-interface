// Package app is what the menu bar app keeps and does between the views and the site: the state saved across
// launches, the polls of the site, and the rings of line 4.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/pseudoyu/analog-interface/internal/machine"
	"github.com/pseudoyu/analog-interface/internal/site"
	"github.com/pseudoyu/analog-interface/internal/view"
)

// State is everything kept across launches.
type State struct {
	Settings view.Settings `json:"settings"`
	Visitor  view.Visitor  `json:"visitor"`
	Line4    machine.Line4 `json:"line4"`
	// Wiped is when the TERM was last wiped at Tokyo midnight
	Wiped time.Time `json:"wiped"`
}

// Fresh is a first launch's state.
func Fresh() State { return State{Settings: view.DefaultSettings()} }

// Load reads the state at path. found is false on a first launch, when there is none. A file that does not read is
// moved aside to path+".bad" and the app starts fresh, rather than failing to start.
func Load(path string) (st State, found bool) {
	st = Fresh()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, false
	}
	// settings added in a later version keep their defaults: the file is read over the fresh state
	if err != nil || json.Unmarshal(b, &st) != nil {
		_ = os.Rename(path, path+".bad")
		return Fresh(), false
	}
	return st, true
}

// Save writes the state at path whole or not at all: a crash mid-write leaves the last state.
func Save(path string, st State) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Poll fetches now, then at each tick, until ctx ends, and hands each result to apply through post, which runs it on
// the main thread. A fetch gets timeout; a tick that comes while one runs waits for it. A failed fetch is tried again
// after retry, or at the tick if that comes first: at login the network is often not up yet.
func Poll[T any](ctx context.Context, tick <-chan time.Time, timeout, retry time.Duration, fetch func(context.Context) (T, error),
	post func(func()), apply func(T, error)) {
	for {
		fctx, cancel := context.WithTimeout(ctx, timeout)
		v, err := fetch(fctx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		post(func() { apply(v, err) })
		var again <-chan time.Time
		if err != nil {
			again = time.After(retry)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		case <-again:
		}
	}
}

// Ticker ticks every interval for a poll, and at once on Kick: after the Mac wakes, the polls ask again without waiting
// for timers that sleep paused.
type Ticker struct {
	C chan time.Time
}

// NewTicker ticks every d until ctx ends.
func NewTicker(ctx context.Context, d time.Duration) *Ticker {
	t := &Ticker{C: make(chan time.Time, 1)}
	go func() {
		tk := time.NewTicker(d)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tk.C:
				t.send(now)
			}
		}
	}()
	return t
}

// Kick ticks now; a tick already waiting is enough.
func (t *Ticker) Kick() { t.send(time.Now()) }

func (t *Ticker) send(now time.Time) {
	select {
	case t.C <- now:
	default:
	}
}

// Ring is line 4 ringing: a notification, and where clicking it takes the panel.
type Ring struct {
	// ID is the notification's: a second ring for the same thing replaces the first
	ID          string
	Title, Body string
	Channel     int
	// Record is the record's index in the manifest's latest, for the TERM's knob
	Record int
}

// DailyRing observes a page of Daily and rings for its newest post if it is new and on says line 4 rings for Daily.
// The page is observed either way, so turning ringing on later rings nothing old.
func DailyRing(l *machine.Line4, on bool, page site.DailyPage) *Ring {
	keys := make([]string, len(page.Posts))
	for i, p := range page.Posts {
		keys[i] = fmt.Sprint(p.ID)
	}
	key := l.Observe(machine.FeedDaily, keys)
	if key == "" || !on {
		return nil
	}
	p := page.Posts[0]
	body := p.Title
	if body == "" {
		body = "(PHOTO)"
	}
	return &Ring{ID: "line4-daily-" + key, Title: "LINE 4 · DAILY", Body: body, Channel: view.ChDaily}
}

// RecordRing is DailyRing for the manifest's newest record. Records are known by path: a number is only a record's
// place by date on the site, and moves when a post is taken down or dated in the past.
func RecordRing(l *machine.Line4, on bool, man site.Manifest) *Ring {
	latest := append([]site.Record(nil), man.Latest...)
	sort.Slice(latest, func(i, j int) bool { return latest[i].No > latest[j].No })
	keys := make([]string, len(latest))
	for i, r := range latest {
		keys[i] = r.Path
	}
	key := l.Observe(machine.FeedRecords, keys)
	if key == "" || !on {
		return nil
	}
	r := latest[0]
	at := 0
	for i, x := range man.Latest {
		if x.No == r.No {
			at = i
		}
	}
	return &Ring{ID: "line4-record-" + key, Title: fmt.Sprintf("LINE 4 · R-%03d", r.No), Body: r.Title, Channel: view.ChTerm, Record: at}
}
