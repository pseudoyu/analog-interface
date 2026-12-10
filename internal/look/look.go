// Package look is the Machine's look, from poi-theme as the site has it: the colors of DAY and NIGHT, IBM Plex Mono,
// and the CRT's glass. Yellow is for ADMIN, the assets and focus; red for the other machine; no green.
package look

//go:generate go run ./gen

import (
	"embed"
	"fmt"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Mono is the family every cell, key and line of the glass is set in.
const Mono = "IBM Plex Mono"

//go:embed fonts/*.ttf
var fonts embed.FS

var registered sync.Once

// Register makes IBM Plex Mono available to text; safe to call more than once.
func Register() error {
	var err error
	registered.Do(func() {
		names, _ := fonts.ReadDir("fonts")
		for _, n := range names {
			b, _ := fonts.ReadFile("fonts/" + n.Name())
			if e := ui.RegisterFont(b, Mono); e != nil {
				err = fmt.Errorf("%s: %w", n.Name(), e)
				return
			}
		}
	})
	return err
}

// Look is one appearance's colors, by role.
type Look struct {
	Desk, Face, FaceA, FaceB, FacePress, Surface  s.Color
	Text, TextSecondary, TextMuted                s.Color
	EdgeHi, EdgeLo, EdgeK                         s.Color
	Title, TitleText, TitleDim                    s.Color
	Term, TermText, TermDim, TermEdge, TermAccent s.Color
	Mark, MarkKey, Danger                         s.Color
	PrimaryA, PrimaryB, PrimaryText               s.Color
}

// Day and Night are the site's light and dark appearances.
var (
	Day   = from(DayTokens)
	Night = from(Night2(DayTokens, NightTokens))
)

// Night2 is the dark block over the light one: the dark block sets only what changes, as CSS cascades it.
func Night2(day, night map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range day {
		out[k] = v
	}
	for k, v := range night {
		out[k] = v
	}
	return out
}

func from(t map[string]string) Look {
	c := func(name string) s.Color { return Parse(t[name]) }
	return Look{
		Desk: c("desk"), Face: c("color-face"), FaceA: c("face-a"), FaceB: c("face-b"), FacePress: c("face-press"),
		Surface: c("color-surface"),
		Text:    c("color-text"), TextSecondary: c("color-text-secondary"), TextMuted: c("color-text-muted"),
		EdgeHi: c("edge-hi"), EdgeLo: c("edge-lo"), EdgeK: c("edge-k"),
		Title: c("color-title"), TitleText: c("color-title-text"), TitleDim: c("color-title-dim"),
		Term: c("color-term"), TermText: c("color-term-text"), TermDim: c("color-term-dim"), TermEdge: c("color-term-edge"),
		TermAccent: c("color-term-accent"),
		Mark:       c("mark"), MarkKey: c("mark-key"), Danger: c("color-danger"),
		PrimaryA: c("color-primary-a"), PrimaryB: c("color-primary-b"), PrimaryText: c("color-primary-text"),
	}
}

// Parse reads a token's color: #rgb, #rrggbb or rgba(r, g, b, a). Anything else is magenta, so a missing token shows.
func Parse(v string) s.Color {
	if strings.HasPrefix(v, "#") {
		return s.Hex(v)
	}
	if strings.HasPrefix(v, "rgba(") || strings.HasPrefix(v, "rgb(") {
		parts := strings.Split(strings.TrimSuffix(v[strings.Index(v, "(")+1:], ")"), ",")
		n := make([]float64, 4)
		n[3] = 1
		for i, p := range parts {
			if i < 4 {
				n[i], _ = strconv.ParseFloat(strings.TrimSpace(p), 64)
			}
		}
		return s.RGBA(uint8(n[0]), uint8(n[1]), uint8(n[2]), float32(n[3]))
	}
	return s.RGB(255, 0, 255)
}

// Vec4 is a color as the glass's uniforms take it.
func Vec4(c s.Color) [4]float32 {
	return [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255}
}
