// Package site reads www.pseudoyu.com as the app needs it: the admin's live state (/api/now), the Daily feed
// (/api/daily), the archive's manifest (/machine.json), and the Machine's answers (/api/ask), streamed.
package site

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// Origin is the site's own address. /api/ask answers only pages of the site, and the app asks as one of them; the
// `client` it sends is a label the site counts by, nothing more.
const Origin = "https://www.pseudoyu.com"

// Client talks to the site. The zero value is not usable; use New.
type Client struct {
	Base string
	HTTP *http.Client
	// Agent is the User-Agent: the app and its version, nothing about the Mac or the person
	Agent string
}

func New(version string) *Client {
	return &Client{Base: Origin, HTTP: &http.Client{Timeout: 15 * time.Second}, Agent: "AnalogInterface/" + version}
}

// Now is /api/now as the app reads it. A part the site could not get is nil.
type Now struct {
	At    int64 `json:"at"`
	Down  bool  `json:"down"`
	Admin *struct {
		Online bool  `json:"online"`
		Screen *bool `json:"screen"`
	} `json:"admin"`
	Agents *struct {
		N     int            `json:"n"`
		Kinds map[string]int `json:"kinds"`
	} `json:"agents"`
	// Nodes are the admin's machines, by the site's key for each. The app counts them and never shows the keys.
	Nodes   map[string]Node `json:"nodes"`
	Weather *struct {
		Temp    *float64 `json:"temp"`
		Kind    string   `json:"kind"`
		Day     *bool    `json:"day"`
		Sunrise string   `json:"sunrise"`
		Sunset  string   `json:"sunset"`
	} `json:"weather"`
	Days *struct {
		Next []struct {
			En   string `json:"en"`
			Zh   string `json:"zh"`
			From string `json:"from"`
		} `json:"next"`
	} `json:"days"`
	Leaves *struct {
		Trees []struct {
			Tree   string `json:"tree"`
			Turned string `json:"turned"`
		} `json:"trees"`
	} `json:"leaves"`
}

// Node is one of the admin's machines: on or not (nil, unknown), and how busy.
type Node struct {
	On   *bool  `json:"on"`
	Load string `json:"load"`
}

// Post is one Daily post.
type Post struct {
	ID       int    `json:"id"`
	Datetime string `json:"datetime"`
	Title    string `json:"title"`
	HTML     string `json:"html"`
	Images   []struct {
		URL string `json:"url"`
	} `json:"images"`
}

// DailyPage is one page of the feed, newest first; Before pages to older posts while it is there.
type DailyPage struct {
	Posts  []Post `json:"posts"`
	Before int    `json:"before"`
}

// Manifest is /machine.json.
type Manifest struct {
	V       int      `json:"v"`
	MinApp  string   `json:"minApp"`
	Records int      `json:"records"`
	First   string   `json:"first"`
	Latest  []Record `json:"latest"`
}

// Record is one of the archive's records, R-n.
type Record struct {
	No    int    `json:"no"`
	Date  string `json:"date"`
	Path  string `json:"path"`
	Title string `json:"title"`
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.Agent)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", path, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(into)
}

func (c *Client) Now(ctx context.Context) (Now, error) {
	var n Now
	err := c.get(ctx, "/api/now", &n)
	return n, err
}

func (c *Client) Daily(ctx context.Context, before int) (DailyPage, error) {
	path := "/api/daily"
	if before > 0 {
		path += "?before=" + strconv.Itoa(before)
	}
	var p DailyPage
	err := c.get(ctx, path, &p)
	return p, err
}

func (c *Client) Manifest(ctx context.Context) (Manifest, error) {
	var m Manifest
	err := c.get(ctx, "/machine.json", &m)
	return m, err
}

// Waiting is the site's limit: ask again after Seconds.
type Waiting struct{ Seconds int }

func (w Waiting) Error() string { return fmt.Sprintf("asked too often: wait %d s", w.Seconds) }

// ErrOffline is the Machine not answering at all: turned off on the site, or this app refused.
var ErrOffline = errors.New("the machine is offline")

// ErrBroke is an answer that broke off: what came stands.
var ErrBroke = errors.New("the answer broke off")

// Ask puts a question to the Machine and calls text with the whole answer so far each time it grows or is replaced.
// It returns when the answer is whole, ctx ends (the connection is closed), or it fails: Waiting, ErrOffline, ErrBroke.
func (c *Client) Ask(ctx context.Context, q, cls string, read []string, text func(string)) error {
	if read == nil {
		read = []string{}
	}
	body, _ := json.Marshal(map[string]any{"q": q, "cls": cls, "read": read, "client": "app"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/api/ask", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", Origin)
	req.Header.Set("User-Agent", c.Agent)
	// the answer streams for up to a minute; ctx, not the client's timeout, ends it
	stream := *c.HTTP
	stream.Timeout = 0
	res, err := stream.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		var w struct {
			Wait int `json:"wait"`
		}
		_ = json.NewDecoder(res.Body).Decode(&w)
		return Waiting{w.Wait}
	case http.StatusForbidden, http.StatusServiceUnavailable:
		return ErrOffline
	default:
		return fmt.Errorf("ask: %s", res.Status)
	}
	var all string
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	for lines.Scan() {
		var l struct {
			T *string `json:"t"`
			X *string `json:"x"`
			E any     `json:"e"`
		}
		if json.Unmarshal(lines.Bytes(), &l) != nil {
			continue
		}
		switch {
		case l.T != nil:
			all += *l.T
			text(all)
		case l.X != nil:
			all = *l.X
			text(all)
		case l.E != nil:
			return ErrBroke
		}
	}
	if err := lines.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return nil
}
