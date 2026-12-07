package site

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// serve answers each path with a fixture recorded from www.pseudoyu.com on 2026-12-08.
func serve(t *testing.T) *Client {
	t.Helper()
	files := map[string]string{"/api/now": "now.json", "/api/daily": "daily.json", "/machine.json": "machine.json"}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, "testdata/"+f)
	}))
	t.Cleanup(s.Close)
	c := New("0.1.0")
	c.Base = s.URL
	return c
}

func TestReadsWhatTheSiteServes(t *testing.T) {
	c := serve(t)
	ctx := context.Background()
	now, err := c.Now(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if now.Agents == nil || now.Agents.N != 16 || now.Agents.Kinds["claude"] != 16 {
		t.Errorf("agents %+v", now.Agents)
	}
	if now.Admin == nil || !now.Admin.Online || len(now.Nodes) != 3 || now.Nodes["node-b"].Load != "idle" || now.Nodes["node-a"].Load != "busy" {
		t.Errorf("admin %+v nodes %+v", now.Admin, now.Nodes)
	}
	if now.Weather == nil || *now.Weather.Temp != 11.1 || now.Weather.Sunset != "16:27" || now.Days.Next[0].From != "2027-01-01" || now.Leaves.Trees[1].Tree != "maple" {
		t.Errorf("weather %+v days %+v leaves %+v", now.Weather, now.Days, now.Leaves)
	}
	page, err := c.Daily(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Posts) != 20 || page.Before != 4674 || page.Posts[0].ID != 4694 || page.Posts[0].Title == "" {
		t.Errorf("daily: %d posts, before %d, first %+v", len(page.Posts), page.Before, page.Posts[0].ID)
	}
	m, err := c.Manifest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if m.Records != 209 || m.First != "2020-04-06" || len(m.Latest) != 5 || m.Latest[0].No != 209 {
		t.Errorf("manifest %+v", m)
	}
}

func TestDownIsNotAFailure(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"at":1796667489,"down":true}`))
	}))
	defer s.Close()
	c := New("0.1.0")
	c.Base = s.URL
	now, err := c.Now(context.Background())
	if err != nil || !now.Down || now.Agents != nil {
		t.Fatalf("now %+v, err %v", now, err)
	}
}

func TestAFailedPollIsAnError(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer s.Close()
	c := New("0.1.0")
	c.Base = s.URL
	if _, err := c.Now(context.Background()); err == nil {
		t.Fatal("a 502 read as an answer")
	}
}

// asking serves /api/ask with handle, and records what the app sent.
func asking(t *testing.T, handle func(w http.ResponseWriter, r *http.Request)) (*Client, *http.Request, map[string]any) {
	t.Helper()
	var got http.Request
	body := map[string]any{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		json.NewDecoder(r.Body).Decode(&body)
		handle(w, r)
	}))
	t.Cleanup(s.Close)
	c := New("0.1.0")
	c.Base = s.URL
	return c, &got, body
}

// pieces writes the answer cut anywhere, mid-line included, flushing each piece as the site's stream does.
func pieces(parts ...string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		for _, p := range parts {
			w.Write([]byte(p))
			w.(http.Flusher).Flush()
			time.Sleep(5 * time.Millisecond)
		}
	}
}

func TestAskSendsAsTheSiteAndLabelsTheApp(t *testing.T) {
	fixture, _ := os.ReadFile("testdata/ask.ndjson")
	c, req, body := asking(t, pieces(string(fixture)))
	var said string
	if err := c.Ask(context.Background(), "who is pseudoyu?", "IRRELEVANT", nil, func(s string) { said = s }); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(said, "DESIGNATION: PSEUDOYU") {
		t.Errorf("said %q", said)
	}
	if req.Header.Get("Origin") != Origin || req.Method != http.MethodPost || req.URL.Path != "/api/ask" {
		t.Errorf("sent %s %s origin %q", req.Method, req.URL.Path, req.Header.Get("Origin"))
	}
	if strings.Contains(req.Header.Get("User-Agent"), "pseudoyu") || req.Header.Get("User-Agent") != "AnalogInterface/0.1.0" {
		t.Errorf("user agent %q", req.Header.Get("User-Agent"))
	}
	if body["client"] != "app" || body["q"] != "who is pseudoyu?" || body["cls"] != "IRRELEVANT" {
		t.Errorf("body %v", body)
	}
	if read, ok := body["read"].([]any); !ok || len(read) != 0 {
		t.Errorf("read %v: the site wants a list", body["read"])
	}
}

func TestAskStreamsAcrossCutLines(t *testing.T) {
	c, _, _ := asking(t, pieces(`{"imgs":[{"src":"/a.jpg"}]}`+"\n"+`{"t":"THE ADM`, `IN IS"}`+"\n", `{"t":" AWAY."}`, "\n"))
	var seen []string
	if err := c.Ask(context.Background(), "q", "IRRELEVANT", nil, func(s string) { seen = append(seen, s) }); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, "|") != "THE ADMIN IS|THE ADMIN IS AWAY." {
		t.Fatalf("seen %q", seen)
	}
}

func TestAskReplacedAndBroken(t *testing.T) {
	c, _, _ := asking(t, pieces(`{"t":"HE WORKS AT"}`+"\n", `{"x":"NOT IN MY RECORDS."}`+"\n"))
	var last string
	if err := c.Ask(context.Background(), "q", "IRRELEVANT", nil, func(s string) { last = s }); err != nil || last != "NOT IN MY RECORDS." {
		t.Fatalf("last %q err %v", last, err)
	}
	c, _, _ = asking(t, pieces(`{"t":"PART"}`+"\n"+`{"e":1}`+"\n"))
	err := c.Ask(context.Background(), "q", "IRRELEVANT", nil, func(s string) { last = s })
	if !errors.Is(err, ErrBroke) || last != "PART" {
		t.Fatalf("last %q err %v", last, err)
	}
}

func TestAskRefused(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   error
	}{
		{429, `{"wait":42}`, Waiting{42}},
		{403, `{"error":"Forbidden"}`, ErrOffline},
		{503, `{"off":true}`, ErrOffline},
	} {
		cl, _, _ := asking(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			w.Write([]byte(c.body))
		})
		err := cl.Ask(context.Background(), "q", "IRRELEVANT", nil, func(string) { t.Error("a refusal typed text") })
		if err != c.want {
			t.Errorf("%d: %v, want %v", c.status, err, c.want)
		}
	}
}

// Closing the panel cancels the question: the connection closes and Ask returns, mid-stream.
func TestAskCancelClosesTheConnection(t *testing.T) {
	closed := make(chan struct{})
	c, _, _ := asking(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"t":"THINKING"}` + "\n"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(closed)
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() {
		done <- c.Ask(ctx, "q", "IRRELEVANT", nil, func(string) { cancel() })
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Ask kept going after cancel")
	}
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the site never saw the connection close")
	}
}

func TestSignal(t *testing.T) {
	var s Signal[int]
	if _, ok := s.Live(); ok || !s.Lost() {
		t.Fatal("nothing yet reads as live")
	}
	at := time.Date(2026, 12, 8, 2, 48, 0, 0, time.UTC)
	s.Got(16, at)
	s.Failed()
	if v, ok := s.Live(); !ok || v != 16 {
		t.Fatal("one failed poll should keep the last answer")
	}
	s.Failed()
	if _, ok := s.Live(); ok {
		t.Fatal("two failed polls still read as live")
	}
	if v, when, ok := s.Last(); !ok || v != 16 || !when.Equal(at) {
		t.Fatal("lost forgot the last answer and its time")
	}
	s.Got(17, at.Add(time.Minute))
	if v, ok := s.Live(); !ok || v != 17 {
		t.Fatal("a good answer brings the signal back")
	}
}

// After the Mac sleeps, the last answer is from before the night: not live until a fresh one comes.
func TestSignalStale(t *testing.T) {
	var s Signal[int]
	at := time.Date(2026, 12, 8, 2, 48, 0, 0, time.UTC)
	s.Got(16, at)
	s.Stale()
	if _, ok := s.Live(); ok {
		t.Fatal("a stale answer reads as live")
	}
	if v, when, ok := s.Last(); !ok || v != 16 || !when.Equal(at) {
		t.Fatal("stale forgot the last answer and its time")
	}
	s.Failed()
	if _, ok := s.Live(); ok {
		t.Fatal("one failed poll after waking brought the stale answer back")
	}
	s.Got(17, at.Add(8*time.Hour))
	if v, ok := s.Live(); !ok || v != 17 {
		t.Fatal("a fresh answer does not bring the signal back")
	}
}
