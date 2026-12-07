// Package term is the TERM channel's own words: the commands the CRT answers by itself, in the site's words (its
// src/logics/crt.ts). Anything else is a question for the Machine.
package term

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pseudoyu/analog-interface/internal/machine"
)

// Line is one line on the glass; C is how it glows: "" plain, "d" dim, "ok" the accent.
type Line struct {
	T string `json:"t"`
	C string `json:"c,omitempty"`
}

// Do is what the panel does after typing the lines.
type Do string

const (
	DoNothing   Do = ""
	DoOpen      Do = "open"      // Path, on the site
	DoChannel   Do = "channel"   // Channel
	DoClear     Do = "clear"     // the glass emptied
	DoBlackout  Do = "blackout"  // dark for two seconds
	DoSamaritan Do = "samaritan" // ten seconds of the other machine; then Restored
	DoIceNine   Do = "ice-9"     // the other machine stopped
	DoAsk       Do = "ask"       // Ask goes to the Machine
)

// Reply is the CRT's answer to one line typed.
type Reply struct {
	Lines   []Line `json:"lines,omitempty"`
	Do      Do     `json:"do,omitempty"`
	Path    string `json:"path,omitempty"`
	Channel int    `json:"channel,omitempty"`
	Ask     string `json:"ask,omitempty"`
}

// Env is what the commands may say about the visitor and the archive.
type Env struct {
	Number    string // NNN-HH-MMDD
	Opened    int    // records opened from the app
	Records   int    // how many the archive has
	First     string // R-001's day, YYYY-MM-DD
	Now       time.Time
	Samaritan bool // the other machine has the glass now
}

// Restored is typed when Samaritan's ten seconds end.
var Restored = Line{"RESTORED. THOSE TEN SECONDS WERE NOT ME.", "ok"}

// Pages are the site's sections, as the terminal names them (machine.ts PAGES).
var Pages = [][2]string{
	{"Blog", "/posts"}, {"Notes", "/notes"}, {"Talks", "/talks"}, {"Daily", "/daily"}, {"Projects", "/projects"},
	{"Media", "/media"}, {"Photos", "/photos"}, {"Friends", "/friends"}, {"Chat", "/chat"}, {"About", "/#whoami"},
	{"House", "/house"},
}

// Dotfiles are what `ls -a` shows besides the sections, and what `cat` finds in each.
var Dotfiles = []struct {
	Name  string
	Lines []string
}{
	{".admin_notes", []string{"PERMISSION DENIED. ADMIN ONLY.", "READ THREE RECORDS AND ASK FOR CHANNEL 5."}},
	{".samaritan", []string{"THE OTHER MACHINE. IT WATCHES TOO, AND IT DOES NOT CARE.", "THE HELP SAYS DON'T. THE HELP IS RIGHT."}},
	{".northern_lights", []string{"THE PROGRAM THAT FED ME. TWO WORDS.", "SAY THEM AND WATCH WHAT HAPPENS."}},
	{".cats", []string{"NIENIE 捏捏, FANFAN 饭饭, TUANTUAN 团团. THE ADMIN'S CATS. THEY ANSWER TO NO ONE.", "THEY KEEP TO THE HOUSE. THE CAMERAS SEE THEM."}},
	{".cipher", []string{"SOME BOOTS PRINT NUMBERS IN THREES.", "RECORD · PARAGRAPH · WORD."}},
}

// Manual is `man machine`.
var Manual = []string{
	"MACHINE(1)",
	"NAME",
	"  machine · keeps every record here",
	"SYNOPSIS",
	"  ask in plain words, or a command",
	"COMMANDS",
	"  ls [-a]  cd  cat  man  whoami  file",
	"  random  daily  cam  ch  date  god",
	"DESCRIPTION",
	"  it watches. what it knows about",
	"  you never leaves your browser.",
	"SEE ALSO",
	"  northern lights(1)  it continues",
	"  samaritan(8)        don't",
	"  ice-9(7)            the cure",
}

// Help is the site's, less what the app has no channel or page for.
var Help = []string{
	"ASK IN PLAIN WORDS, OR, FOR REGULARS:",
	"ls [-a]     every section; -a, the rest",
	"man machine its manual",
	"cd <name>   go there",
	"whoami      your number here",
	"daily       channel 2, the Daily feed",
	"ch <1-4>    change the channel",
	"samaritan   don't",
}

var channel = regexp.MustCompile(`^ch ?[1-4]$`)

func dim(ls ...string) []Line { return glow("d", ls...) }

func glow(c string, ls ...string) []Line {
	out := make([]Line, len(ls))
	for i, l := range ls {
		out[i] = Line{l, c}
	}
	return out
}

func dirOf(to string) string {
	return strings.TrimPrefix(strings.TrimPrefix(to, "/"), "#")
}

// columns lays names out n to a line, each padded to w, as the site's ls does.
func columns(names []string, n, w int) []string {
	var out []string
	for i := 0; i < len(names); i += n {
		var b strings.Builder
		for _, s := range names[i:min(i+n, len(names))] {
			b.WriteString(fmt.Sprintf("%-*s", w, s))
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return out
}

func short(number string) string {
	if len(number) < 4 {
		return number
	}
	return number[len(number)-4:]
}

// Run answers one line typed on the TERM channel.
func Run(in string, e Env) Reply {
	s := strings.TrimSpace(in)
	l := strings.ToLower(s)
	if s == "" {
		return Reply{}
	}
	switch {
	case l == "help":
		return Reply{Lines: dim(Help...)}
	case l == "ls" || l == "ls -a" || l == "ls -la" || l == "ls -al":
		var names []string
		for _, p := range Pages {
			names = append(names, dirOf(p[1])+"/")
		}
		out := columns(names, 3, 11)
		if l != "ls" {
			var dots []string
			for _, f := range Dotfiles {
				dots = append(dots, f.Name)
			}
			out = append(out, columns(dots, 2, 18)...)
		}
		return Reply{Lines: glow("", out...)}
	case strings.HasPrefix(l, "cat ."):
		for _, f := range Dotfiles {
			if f.Name == strings.TrimSpace(l[4:]) {
				return Reply{Lines: dim(f.Lines...)}
			}
		}
		return Reply{Lines: dim("NO SUCH FILE.")}
	case l == "cat":
		return Reply{Lines: dim("cat what? try: cat rsshub")}
	case l == "man" || strings.HasPrefix(l, "man "):
		switch k := strings.TrimSpace(l[3:]); k {
		case "machine":
			return Reply{Lines: dim(Manual...)}
		case "":
			return Reply{Lines: dim("WHAT MANUAL? TRY man machine")}
		default:
			return Reply{Lines: dim("NO MANUAL ENTRY FOR " + k + ". TRY man machine")}
		}
	case l == "northern lights":
		return Reply{Lines: glow("ok", "PROGRAM SHUT DOWN. THE MACHINE CONTINUES."), Do: DoBlackout}
	case l == "cd" || strings.HasPrefix(l, "cd "):
		k := strings.Trim(strings.TrimSpace(l[2:]), "/")
		if k == "" || k == "~" || k == ".." {
			return Reply{Lines: dim("YOU ARE HOME.")}
		}
		for _, p := range Pages {
			if strings.HasPrefix(dirOf(p[1]), k) || strings.HasPrefix(strings.ToLower(p[0]), k) {
				return Reply{Lines: glow("ok", "→ "+p[1]), Do: DoOpen, Path: p[1]}
			}
		}
		return Reply{Lines: dim("NO SUCH SECTION: " + k + ". TRY ls.")}
	case l == "whoami":
		return Reply{Lines: glow("",
			fmt.Sprintf("VISITOR %s. CLASSIFIED %s.", short(e.Number), machine.Class(e.Opened)),
			fmt.Sprintf("FINISH THREE RECORDS AND YOU BECOME A PERSON OF INTEREST. YOU HAVE FINISHED %d.", e.Opened),
			"THIS NUMBER LIVES ONLY ON THIS MAC.",
		)}
	case l == "daily":
		return Reply{Do: DoChannel, Channel: 2}
	case channel.MatchString(l):
		n, _ := strconv.Atoi(l[len(l)-1:])
		return Reply{Do: DoChannel, Channel: n}
	case l == "date":
		return Reply{Lines: glow("", e.Now.In(machine.Tokyo).Format("2006-01-02 15:04:05")+" JST")}
	case l == "clear":
		return Reply{Do: DoClear}
	case l == "samaritan":
		return Reply{Lines: glow("", "SAMARITAN ONLINE. THIS VISITOR IS FLAGGED."), Do: DoSamaritan}
	case strings.TrimRight(l, "?？") == "can you hear me":
		first := e.First
		if len(first) >= 7 {
			first = first[:7]
		}
		return Reply{Lines: glow("",
			"CAN YOU HEAR ME?",
			"",
			fmt.Sprintf("VISITOR %s.", short(e.Number)),
			fmt.Sprintf("CLASSIFICATION: %s.", machine.Class(e.Opened)),
			"",
			"I KEEP EVERY RECORD PSEUDOYU WRITES.",
			fmt.Sprintf("%d SINCE %s.", e.Records, first),
			"",
			"EVERY VISIT IS A RECORD.",
		)}
	case l == "sudo" || strings.HasPrefix(l, "sudo "):
		return Reply{Lines: dim("YOU ARE NOT ADMIN.")}
	case l == "exit" || l == "quit":
		return Reply{Lines: dim("THERE IS NO EXIT.")}
	case l == "admin":
		return Reply{Lines: dim(fmt.Sprintf("HELLO, ADMIN. JUST KIDDING. VISITOR %s.", short(e.Number)))}
	case l == "ice-9" || l == "ice 9":
		if e.Samaritan {
			return Reply{Lines: glow("ok", "ICE-9 DEPLOYED. THE MACHINE IS BACK ONLINE."), Do: DoIceNine}
		}
		return Reply{Lines: dim("NOTHING TO STOP. THE MACHINE IS ALREADY ONLINE.")}
	case strings.HasPrefix(l, "ask "):
		return Reply{Do: DoAsk, Ask: strings.TrimSpace(s[4:])}
	}
	return Reply{Do: DoAsk, Ask: s}
}
