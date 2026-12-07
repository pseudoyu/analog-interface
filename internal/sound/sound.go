// Package sound is the Machine's sounds, as the site plays them (src/logics/sfx.ts): one file a slot, each slot with
// its own gap before it plays again, at most six at once, nothing while SOUND is off. A sound answers something the
// person did, once: nothing here plays on its own.
package sound

import (
	"embed"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
)

// Sfx is an event that makes a sound.
type Sfx string

// The events the app has. The site's others (the printer, the phone, the tapes) belong to things the app does not draw.
const (
	Key       Sfx = "key"       // a key on the case, Enter in the TERM
	Detent    Sfx = "detent"    // a notch of the RECORD knob
	Static    Sfx = "static"    // changing channel
	Degauss   Sfx = "degauss"   // DEGAUSS, SIMULATE
	Latch     Sfx = "latch"     // PWR, before the picture goes or comes
	On        Sfx = "on"        // the picture coming up
	Off       Sfx = "off"       // the picture going
	Samaritan Sfx = "samaritan" // the other machine taking the glass
)

// Slot is a sound's file, how long before it may play again, how long it may last, and how loud.
type Slot struct {
	File   string
	Gap    time.Duration
	Max    time.Duration
	Volume float64
}

// The site's levels: most sounds at 0.4, the small mechanical ones at 0.25.
const (
	level = 0.4
	soft  = 0.25
)

// Slots are the site's, for the events the app has.
var Slots = map[Sfx]Slot{
	Key:       {"press.mp3", 40 * time.Millisecond, 60 * time.Millisecond, soft},
	Detent:    {"knob.mp3", 28 * time.Millisecond, 50 * time.Millisecond, soft},
	Static:    {"tune.mp3", 120 * time.Millisecond, 80 * time.Millisecond, soft},
	Degauss:   {"degauss.mp3", 900 * time.Millisecond, 1500 * time.Millisecond, level},
	Latch:     {"latch.mp3", 120 * time.Millisecond, 100 * time.Millisecond, soft},
	On:        {"boot-sound.mp3", 400 * time.Millisecond, 1500 * time.Millisecond, level},
	Off:       {"power-off.mp3", 400 * time.Millisecond, 500 * time.Millisecond, level},
	Samaritan: {"samaritan-sound.mp3", 2 * time.Second, 1500 * time.Millisecond, level},
}

// MaxVoices is how many sounds may play at once; past it a new one is dropped.
const MaxVoices = 6

// Out makes a slot's sound heard.
type Out interface {
	Play(s Slot)
}

// Board decides which asked sounds play. On is the SOUND setting, read at each ask.
type Board struct {
	Out Out
	On  func() bool
	Now func() time.Time

	mu    sync.Mutex
	last  map[Sfx]time.Time
	until []time.Time
}

// Play plays the event's sound if SOUND is on, its gap has passed and fewer than six play; it says whether it did.
func (b *Board) Play(e Sfx) bool {
	slot, ok := Slots[e]
	if !ok || b.Out == nil || b.On == nil || !b.On() {
		return false
	}
	now := time.Now()
	if b.Now != nil {
		now = b.Now()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.last == nil {
		b.last = map[Sfx]time.Time{}
	}
	if at, ok := b.last[e]; ok && now.Sub(at) < slot.Gap {
		return false
	}
	playing := b.until[:0]
	for _, u := range b.until {
		if u.After(now) {
			playing = append(playing, u)
		}
	}
	b.until = playing
	if len(b.until) >= MaxVoices {
		return false
	}
	b.last[e] = now
	b.until = append(b.until, now.Add(slot.Max))
	b.Out.Play(slot)
	return true
}

//go:embed files/*.mp3
var files embed.FS

// Speaker is the Out of the system's audio output. Each file is decoded the first time it plays.
type Speaker struct {
	mu     sync.Mutex
	sounds map[string]*audio.Sound
}

// Decode decodes a slot's file; a file that will not decode is reported, and then stays silent.
func Decode(file string) (*audio.Sound, error) {
	b, err := files.ReadFile("files/" + file)
	if err != nil {
		return nil, err
	}
	return audio.DecodeSound(b)
}

// Play plays the slot's file at its volume, cut at its Max.
func (sp *Speaker) Play(s Slot) {
	sp.mu.Lock()
	if sp.sounds == nil {
		sp.sounds = map[string]*audio.Sound{}
	}
	snd, ok := sp.sounds[s.File]
	if !ok {
		snd, _ = Decode(s.File)
		sp.sounds[s.File] = snd
	}
	sp.mu.Unlock()
	if snd == nil {
		return
	}
	p := snd.NewPlayer()
	p.SetVolume(s.Volume)
	p.OnEnd(p.Close)
	p.Play()
	if snd.Duration() > s.Max {
		time.AfterFunc(s.Max, p.Close)
	}
}
