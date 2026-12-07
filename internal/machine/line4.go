package machine

// Line4 decides when the phone rings: a new Daily post or a new record. It keeps what it has seen, by key, so it can
// be saved and loaded: a restart, a replay of the same feed or a return from an outage never rings for something it
// rang for or saw already.
//
// Only the newest item of a feed can ring, and only if it was never seen. Two posts between polls, or ten during an
// outage, ring once, for the newest. A deleted post makes an older one the newest, which was seen, so it rings nothing;
// an older post that slides into the page is never the newest. The first look at a feed rings nothing: history is not
// news.
type Line4 struct {
	// Seen is, per feed, the keys seen, oldest first, at most keep of them.
	Seen map[string][]string `json:"seen"`
}

const keep = 200

// Feeds of line 4.
const (
	FeedDaily   = "daily"
	FeedRecords = "records"
)

// Observe takes one fetch of a feed, its keys newest first, and returns the key to ring for, or "". An empty fetch
// (an outage) changes nothing.
func (l *Line4) Observe(feed string, keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	if l.Seen == nil {
		l.Seen = map[string][]string{}
	}
	seen, looked := l.Seen[feed]
	ring := ""
	if looked && !contains(seen, keys[0]) {
		ring = keys[0]
	}
	// oldest first, so the newest is kept longest
	for i := len(keys) - 1; i >= 0; i-- {
		seen = remember(seen, keys[i])
	}
	l.Seen[feed] = seen
	return ring
}

func contains(list []string, k string) bool {
	for _, s := range list {
		if s == k {
			return true
		}
	}
	return false
}

// remember moves k to the end, dropping the oldest past keep.
func remember(list []string, k string) []string {
	out := list[:0:0]
	for _, s := range list {
		if s != k {
			out = append(out, s)
		}
	}
	out = append(out, k)
	if len(out) > keep {
		out = out[len(out)-keep:]
	}
	return out
}
