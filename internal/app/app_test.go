package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pseudoyu/analog-interface/internal/machine"
	"github.com/pseudoyu/analog-interface/internal/site"
	"github.com/pseudoyu/analog-interface/internal/view"
)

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

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Analog Interface", "state.json")
	st, found := Load(path)
	if found || st.Settings != view.DefaultSettings() || st.Line4.Seen != nil || st.Visitor != (view.Visitor{}) {
		t.Fatalf("first launch: found %v, %+v", found, st)
	}
	st.Settings.Sound, st.Settings.Look = false, view.LookNight
	st.Visitor = view.Visitor{Number: "209-02-1208", Opened: 3}
	st.Line4.Observe(machine.FeedDaily, []string{"4694", "4693"})
	st.Wiped = time.Date(2026, 12, 8, 0, 1, 0, 0, machine.Tokyo)
	if err := Save(path, st); err != nil {
		t.Fatal(err)
	}
	back, found := Load(path)
	if !found || back.Settings != st.Settings || back.Visitor != st.Visitor || !back.Wiped.Equal(st.Wiped) ||
		len(back.Line4.Seen[machine.FeedDaily]) != 2 {
		t.Fatalf("read back %+v, wrote %+v", back, st)
	}
}

func TestStoreKeepsNewDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	// a file from a version that had only SOUND
	os.WriteFile(path, []byte(`{"settings":{"Sound":false}}`), 0o600)
	st, _ := Load(path)
	want := view.DefaultSettings()
	want.Sound = false
	if st.Settings != want {
		t.Errorf("settings %+v, want %+v", st.Settings, want)
	}
}

func TestStoreBadFileStartsFresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	os.WriteFile(path, []byte(`{"settings":`), 0o600)
	st, found := Load(path)
	if found || st.Settings != view.DefaultSettings() || st.Line4.Seen != nil || st.Visitor != (view.Visitor{}) {
		t.Errorf("found %v, %+v", found, st)
	}
	if _, err := os.Stat(path + ".bad"); err != nil {
		t.Errorf("the bad file was not kept aside: %v", err)
	}
}

func TestPoll(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	var mu sync.Mutex
	var got []string
	n := 0
	fetch := func(context.Context) (int, error) {
		n++
		if n == 2 {
			return 0, errors.New("down")
		}
		return n, nil
	}
	applied := make(chan struct{}, 10)
	post := func(fn func()) { mu.Lock(); fn(); mu.Unlock(); applied <- struct{}{} }
	apply := func(v int, err error) {
		if err != nil {
			got = append(got, "err")
			return
		}
		got = append(got, string(rune('0'+v)))
	}
	done := make(chan struct{})
	go func() { Poll(ctx, tick, time.Second, time.Hour, fetch, post, apply); close(done) }()
	<-applied // fetched at once, before any tick
	tick <- time.Now()
	<-applied
	tick <- time.Now()
	<-applied
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Poll kept going after its context ended")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 || got[0] != "1" || got[1] != "err" || got[2] != "3" {
		t.Errorf("applied %q", got)
	}
}

// A failed fetch is tried again after retry, not at the next tick: at login the network is often not up yet, and the
// manifest's tick is an hour.
func TestPollRetriesAfterFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := 0
	fetch := func(context.Context) (int, error) {
		n++
		if n == 1 {
			return 0, errors.New("no network yet")
		}
		return n, nil
	}
	applied := make(chan error, 10)
	go Poll(ctx, make(chan time.Time), time.Second, 10*time.Millisecond, fetch, func(fn func()) { fn() },
		func(_ int, err error) { applied <- err })
	if err := <-applied; err == nil {
		t.Fatal("the first fetch should have failed")
	}
	select {
	case err := <-applied:
		if err != nil {
			t.Errorf("the retry failed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("no retry after a failure before the next tick")
	}
	// after a success it waits for the tick again
	select {
	case err := <-applied:
		t.Errorf("fetched again without a tick: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
}

// After the Mac wakes, Kick makes a poll ask at once rather than when its timer, paused by sleep, comes round.
func TestTickerKick(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tk := NewTicker(ctx, time.Hour)
	tk.Kick()
	tk.Kick() // a second kick before the first is taken does not block
	select {
	case <-tk.C:
	case <-time.After(time.Second):
		t.Fatal("Kick did not tick")
	}
	select {
	case <-tk.C:
		t.Error("two kicks ticked twice")
	case <-time.After(20 * time.Millisecond):
	}
	every := NewTicker(ctx, 10*time.Millisecond)
	select {
	case <-every.C:
	case <-time.After(time.Second):
		t.Fatal("no tick after its interval")
	}
}

func TestDailyRing(t *testing.T) {
	page := fixture[site.DailyPage](t, "daily.json")
	var l machine.Line4
	if r := DailyRing(&l, true, page); r != nil {
		t.Fatalf("the first look rang %+v", r)
	}
	newer := page
	newer.Posts = append([]site.Post{{ID: 4695, Title: "a new one"}}, page.Posts...)
	r := DailyRing(&l, true, newer)
	if r == nil || r.ID != "line4-daily-4695" || r.Body != "a new one" || r.Channel != view.ChDaily {
		t.Fatalf("ring %+v", r)
	}
	if r := DailyRing(&l, true, newer); r != nil {
		t.Errorf("the same page rang again: %+v", r)
	}
	// off: observed, not rung, and nothing old rings once it is on again
	newest := newer
	newest.Posts = append([]site.Post{{ID: 4696}}, newer.Posts...)
	if r := DailyRing(&l, false, newest); r != nil {
		t.Errorf("rang while off: %+v", r)
	}
	if r := DailyRing(&l, true, newest); r != nil {
		t.Errorf("turned on, it rang for what came while off: %+v", r)
	}
}

// A record's number is only its place by date on the site, so line 4 knows records by path.
func TestRecordRingByPath(t *testing.T) {
	rec := func(no int, path string) site.Record { return site.Record{No: no, Path: path, Title: path} }
	var l machine.Line4
	RecordRing(&l, true, site.Manifest{Records: 3, Latest: []site.Record{rec(3, "/posts/c"), rec(2, "/posts/b"), rec(1, "/posts/a")}})
	// /posts/c is taken down and a new post comes out: it gets number 3 again
	r := RecordRing(&l, true, site.Manifest{Records: 3, Latest: []site.Record{rec(3, "/posts/d"), rec(2, "/posts/b"), rec(1, "/posts/a")}})
	if r == nil || r.ID != "line4-record-/posts/d" || r.Title != "LINE 4 · R-003" {
		t.Fatalf("a new post under an old number: ring %+v", r)
	}
	// a post dated in the past moves every newer one up a number: the newest is still /posts/d, already heard
	if r := RecordRing(&l, true, site.Manifest{Records: 4, Latest: []site.Record{rec(4, "/posts/d"), rec(3, "/posts/b"), rec(2, "/posts/old"), rec(1, "/posts/a")}}); r != nil {
		t.Errorf("renumbered records rang again: %+v", r)
	}
}

// A ring survives a restart: the state saved after it, loaded again, hears the same page as old.
func TestRingAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	man := fixture[site.Manifest](t, "machine.json")
	st := Fresh()
	RecordRing(&st.Line4, true, man)
	next := man
	next.Latest = append([]site.Record{{No: 210, Path: "/posts/new", Title: "new"}}, man.Latest[:4]...)
	r := RecordRing(&st.Line4, true, next)
	if r == nil || r.ID != "line4-record-/posts/new" || r.Title != "LINE 4 · R-210" || r.Record != 0 {
		t.Fatalf("ring %+v", r)
	}
	if err := Save(path, st); err != nil {
		t.Fatal(err)
	}
	back, _ := Load(path)
	if r := RecordRing(&back.Line4, true, next); r != nil {
		t.Errorf("after a restart the same record rang again: %+v", r)
	}
}
