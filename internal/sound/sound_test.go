package sound

import (
	"testing"
	"time"
)

type heard struct{ files []string }

func (h *heard) Play(s Slot) { h.files = append(h.files, s.File) }

func board(on *bool, now *time.Time) (*Board, *heard) {
	h := &heard{}
	return &Board{Out: h, On: func() bool { return *on }, Now: func() time.Time { return *now }}, h
}

func TestOffIsSilent(t *testing.T) {
	on, now := false, time.Unix(0, 0)
	b, h := board(&on, &now)
	if b.Play(Key) || len(h.files) != 0 {
		t.Fatalf("played %q with SOUND off", h.files)
	}
	on = true
	if !b.Play(Key) || len(h.files) != 1 || h.files[0] != "press.mp3" {
		t.Fatalf("played %q with SOUND on", h.files)
	}
}

func TestGap(t *testing.T) {
	on, now := true, time.Unix(0, 0)
	b, h := board(&on, &now)
	b.Play(Static)
	now = now.Add(100 * time.Millisecond)
	if b.Play(Static) {
		t.Error("static played again within its 120 ms")
	}
	if !b.Play(Key) {
		t.Error("another slot waited on static's gap")
	}
	now = now.Add(30 * time.Millisecond)
	if !b.Play(Static) {
		t.Error("static did not play after its gap")
	}
	if len(h.files) != 3 {
		t.Errorf("heard %q", h.files)
	}
}

func TestSixAtOnce(t *testing.T) {
	on, now := true, time.Unix(0, 0)
	// seven different sounds asked at once: the seventh is dropped
	b2, h2 := board(&on, &now)
	for _, e := range []Sfx{Degauss, On, Samaritan, Off, Key, Detent, Static} {
		b2.Play(e)
	}
	if len(h2.files) != MaxVoices {
		t.Errorf("%d played at once: %q", len(h2.files), h2.files)
	}
	now = now.Add(2 * time.Second)
	if !b2.Play(Latch) {
		t.Error("nothing played once the others ended")
	}
}

func TestUnknownEventIsSilent(t *testing.T) {
	on, now := true, time.Unix(0, 0)
	b, h := board(&on, &now)
	if b.Play("tick") || len(h.files) != 0 {
		t.Errorf("tick played %q: the site never plays it", h.files)
	}
}

// Every slot's file is in the app and decodes.
func TestFilesDecode(t *testing.T) {
	for e, s := range Slots {
		snd, err := Decode(s.File)
		if err != nil {
			t.Errorf("%s: %s: %v", e, s.File, err)
			continue
		}
		if snd.Duration() <= 0 {
			t.Errorf("%s: %s is empty", e, s.File)
		}
	}
}
