// Package machine holds the Machine's rules as the site counts them: Tokyo time, the days since the first record, the
// visitor's Number and class, and what the menu bar shows. Pure, so the panel, the tray and the tests agree.
package machine

import (
	"fmt"
	"strconv"
	"time"
)

// Tokyo is the Machine's only clock, whatever the Mac's says.
var Tokyo = time.FixedZone("JST", 9*60*60)

// Clock is the time as every cell writes it: `02:50 JST`.
func Clock(t time.Time) string {
	return t.In(Tokyo).Format("15:04") + " JST"
}

// Day is the Machine's date, days since the first record (YYYY-MM-DD) in Tokyo: `DAY 2,437`.
func Day(first string, t time.Time) string {
	start, err := time.ParseInLocation(time.DateOnly, first, Tokyo)
	if err != nil {
		return "DAY ?"
	}
	y, m, d := t.In(Tokyo).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, Tokyo)
	if today.Before(start) {
		return "BEFORE DAY 0"
	}
	return "DAY " + grouped(int(today.Sub(start).Hours())/24)
}

func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Issue is the visitor's Number for a first contact: `NNN-HH-MMDD`, the newest record's number when the app first
// opened, then the Tokyo hour and day. As on the site, it is where and when, nothing else.
func Issue(record int, t time.Time) string {
	t = t.In(Tokyo)
	return fmt.Sprintf("%03d-%02d-%02d%02d", record%1000, t.Hour(), int(t.Month()), t.Day())
}

// Classes are the visitor's ladder. ANALOG INTERFACE is the cipher's step on the site; the app does not reach it.
var Classes = [...]string{"IRRELEVANT", "PERSON OF INTEREST", "ASSET", "ANALOG INTERFACE"}

// Class is the step reading has taken the visitor to: three records opened, then ten.
func Class(opened int) string {
	switch {
	case opened >= 10:
		return Classes[2]
	case opened >= 3:
		return Classes[1]
	}
	return Classes[0]
}

// What the menu bar shows beside the square.
const (
	ShowAgents = "agents"
	ShowClock  = "clock"
	ShowOnly   = "only"
)

// Title is the text beside the square: the running agents (`--` while the signal is lost, never an old count), the
// Tokyo time, or nothing.
func Title(show string, agents *int, t time.Time) string {
	switch show {
	case ShowClock:
		return t.In(Tokyo).Format("15:04")
	case ShowOnly:
		return ""
	}
	if agents == nil {
		return "--"
	}
	return strconv.Itoa(*agents)
}

// Midnight is whether Tokyo's midnight, the Machine's memory wipe, fell after last and at or before now, and only
// just: a Mac waking at eight hears nothing of it.
func Midnight(last, now time.Time) bool {
	y, m, d := now.In(Tokyo).Date()
	wipe := time.Date(y, m, d, 0, 0, 0, 0, Tokyo)
	return last.Before(wipe) && !now.Before(wipe) && now.Sub(wipe) < 10*time.Minute
}
