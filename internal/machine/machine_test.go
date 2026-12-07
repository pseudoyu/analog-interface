package machine

import (
	"encoding/json"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"
)

func tokyo(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, Tokyo)
	if err != nil {
		panic(err)
	}
	return t
}

func TestClockIsTokyoWhateverTheMacSays(t *testing.T) {
	// 17:50 UTC is 02:50 the next day in Tokyo
	if got := Clock(time.Date(2026, 12, 7, 17, 50, 0, 0, time.UTC)); got != "02:50 JST" {
		t.Fatalf("Clock = %q", got)
	}
}

func TestDay(t *testing.T) {
	for _, c := range []struct{ at, want string }{
		{"2026-12-08 02:50", "DAY 2,437"}, // the site's status line on the same night
		{"2020-04-06 00:00", "DAY 0"},
		{"2020-04-05 23:59", "BEFORE DAY 0"},
		{"2023-01-01 12:00", "DAY 1,000"},
	} {
		if got := Day("2020-04-06", tokyo(c.at)); got != c.want {
			t.Errorf("Day(%s) = %q, want %q", c.at, got, c.want)
		}
	}
	if got := Day("", tokyo("2026-12-08 02:50")); got != "DAY ?" {
		t.Errorf("Day without a first record = %q", got)
	}
}

func TestIssue(t *testing.T) {
	if got := Issue(209, tokyo("2026-12-08 02:50")); got != "209-02-1208" {
		t.Fatalf("Issue = %q", got)
	}
	if got := Issue(1209, time.Date(2026, 1, 4, 23, 0, 0, 0, time.UTC)); got != "209-08-0105" {
		t.Fatalf("Issue past 999, from UTC = %q", got)
	}
}

func TestClass(t *testing.T) {
	for opened, want := range map[int]string{0: "IRRELEVANT", 2: "IRRELEVANT", 3: "PERSON OF INTEREST", 9: "PERSON OF INTEREST", 10: "ASSET", 99: "ASSET"} {
		if got := Class(opened); got != want {
			t.Errorf("Class(%d) = %q, want %q", opened, got, want)
		}
	}
}

func TestTitle(t *testing.T) {
	n := 18
	at := tokyo("2026-12-08 02:50")
	for _, c := range []struct {
		show   string
		agents *int
		want   string
	}{
		{ShowAgents, &n, "18"},
		{ShowAgents, nil, "--"},
		{ShowClock, nil, "02:50"},
		{ShowOnly, &n, ""},
		{"", &n, "18"},
	} {
		if got := Title(c.show, c.agents, at); got != c.want {
			t.Errorf("Title(%q) = %q, want %q", c.show, got, c.want)
		}
	}
}

func TestMidnight(t *testing.T) {
	for _, c := range []struct {
		last, now string
		want      bool
	}{
		{"2026-12-07 23:59", "2026-12-08 00:00", true},
		{"2026-12-07 23:59", "2026-12-08 00:01", true},
		{"2026-12-08 00:00", "2026-12-08 00:01", false}, // rang already
		{"2026-12-07 22:00", "2026-12-08 08:00", false}, // the Mac slept through it
		{"2026-12-07 22:00", "2026-12-07 23:00", false},
	} {
		if got := Midnight(tokyo(c.last), tokyo(c.now)); got != c.want {
			t.Errorf("Midnight(%s, %s) = %v", c.last, c.now, got)
		}
	}
}

func ids(n ...int) []string {
	out := make([]string, len(n))
	for i, v := range n {
		out[i] = strconv.Itoa(v)
	}
	return out
}

func TestLine4(t *testing.T) {
	var l Line4
	steps := []struct {
		name string
		feed []string
		want string
	}{
		{"first look rings nothing", ids(105, 104, 103), ""},
		{"same page again", ids(105, 104, 103), ""},
		{"a new post", ids(106, 105, 104), "106"},
		{"outage: nothing fetched", nil, ""},
		{"back after an outage, three new: the newest once", ids(109, 108, 107, 106), "109"},
		{"the newest deleted", ids(108, 107, 106), ""},
		{"an old post slides in at the end", ids(108, 107, 106, 90), ""},
		{"next new post", ids(110, 108, 107), "110"},
	}
	for _, s := range steps {
		if got := l.Observe(FeedDaily, s.feed); got != s.want {
			t.Fatalf("%s: rang %q, want %q", s.name, got, s.want)
		}
	}
	if got := l.Observe(FeedRecords, []string{"/posts/a"}); got != "" {
		t.Fatalf("records' first look rang %q: each feed is primed on its own", got)
	}
}

func TestLine4KeepsAtMost200(t *testing.T) {
	var l Line4
	for i := range 500 {
		l.Observe(FeedDaily, ids(i))
	}
	if n := len(l.Seen[FeedDaily]); n != keep {
		t.Fatalf("kept %d keys", n)
	}
}

// restart saves and loads line 4 as the app does between runs.
func restart(t *testing.T, l Line4) Line4 {
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	var back Line4
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	return back
}

// Whatever happened before, playing the same fetches again, across a restart, rings nothing.
func TestLine4ReplayRingsNothing(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		var fetches [][]string
		top := 100
		for range r.IntN(12) {
			if r.IntN(5) == 0 {
				fetches = append(fetches, nil) // an outage
				continue
			}
			top += r.IntN(4) - 1 // new posts, none, or the newest deleted
			var f []int
			for i := top; i > top-r.IntN(20)-1; i-- {
				f = append(f, i)
			}
			fetches = append(fetches, ids(f...))
		}
		var l Line4
		rang := map[string]int{}
		for _, f := range fetches {
			if k := l.Observe(FeedDaily, f); k != "" {
				rang[k]++
			}
		}
		for k, n := range rang {
			if n > 1 {
				t.Fatalf("%v: rang %s %d times", fetches, k, n)
			}
		}
		l = restart(t, l)
		for _, f := range fetches {
			if k := l.Observe(FeedDaily, f); k != "" {
				t.Fatalf("%v: replay rang %s", fetches, k)
			}
		}
	}
}
