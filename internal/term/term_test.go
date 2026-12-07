package term

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

type sample struct {
	In        string `json:"in"`
	Site      bool   `json:"site"`
	Samaritan bool   `json:"samaritan"`
	Lines     []string
	Do        Do     `json:"do"`
	Path      string `json:"path"`
	Channel   int    `json:"channel"`
	Ask       string `json:"ask"`
}

type samples struct {
	From string `json:"from"`
	Env  struct {
		Number  string    `json:"number"`
		Opened  int       `json:"opened"`
		Records int       `json:"records"`
		First   string    `json:"first"`
		Now     time.Time `json:"now"`
	} `json:"env"`
	Samples []sample `json:"samples"`
}

func load(t *testing.T) samples {
	b, err := os.ReadFile("testdata/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var s samples
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSamples(t *testing.T) {
	s := load(t)
	for _, c := range s.Samples {
		e := Env{Number: s.Env.Number, Opened: s.Env.Opened, Records: s.Env.Records, First: s.Env.First, Now: s.Env.Now, Samaritan: c.Samaritan}
		r := Run(c.In, e)
		var got []string
		for _, l := range r.Lines {
			got = append(got, l.T)
		}
		if !slices.Equal(got, c.Lines) {
			t.Errorf("%q typed\n%q\nwant\n%q", c.In, got, c.Lines)
		}
		if r.Do != c.Do || r.Path != c.Path || r.Channel != c.Channel || r.Ask != c.Ask {
			t.Errorf("%q does %+v, want do=%q path=%q channel=%d ask=%q", c.In, r, c.Do, c.Path, c.Channel, c.Ask)
		}
	}
}

// With SITE set to a checkout of pseudoyu.com, every line of a sample marked site is still a string in the site's
// terminal at SITE_REF (default HEAD): the site changed its words, and the app should follow.
func TestSamplesAreTheSitesWords(t *testing.T) {
	site := os.Getenv("SITE")
	if site == "" {
		t.Skip("SITE not set")
	}
	ref := os.Getenv("SITE_REF")
	if ref == "" {
		ref = "HEAD"
	}
	var src strings.Builder
	for _, f := range []string{"src/logics/crt.ts", "src/logics/machine.ts"} {
		b, err := exec.Command("git", "-C", site, "show", ref+":"+f).Output()
		if err != nil {
			t.Fatalf("git show %s:%s: %v", ref, f, err)
		}
		src.Write(b)
	}
	text := strings.ReplaceAll(src.String(), `\'`, `'`)
	for _, c := range load(t).Samples {
		if !c.Site {
			continue
		}
		for _, l := range c.Lines {
			if !strings.Contains(text, "'"+l+"'") {
				t.Errorf("%q: %q is not in the site's terminal at %s", c.In, l, ref)
			}
		}
	}
}
