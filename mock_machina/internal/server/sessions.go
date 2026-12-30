package server

import (
	"slices"
	"sync"
	"time"
	"unicode/utf8"
)

// Live sessions (Phase 11, P11-5): the WebSocket and SSE connections open
// now, and what's been said on each.

const (
	sessionMessages = 20
	sessionMsgBytes = 4 << 10
)

// Session is one open stream connection.
type Session struct {
	ID       int
	Route    string
	State    string
	Kind     string // WS or SSE
	Client   string
	Opened   time.Time
	In, Out  int
	Messages []SessionMessage
}

// SessionMessage is one message on a session; Out is from the mock.
type SessionMessage struct {
	At   time.Time
	Out  bool
	Text string
}

type sessionTable struct {
	mu   sync.Mutex
	next int
	open map[int]*Session
}

// liveSession records what's said on one session until it closes.
type liveSession struct {
	t   *sessionTable
	id  int
	now func() time.Time
}

func (t *sessionTable) start(s Session, now func() time.Time) *liveSession {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open == nil {
		t.open = map[int]*Session{}
	}
	t.next++
	s.ID = t.next
	t.open[s.ID] = &s
	return &liveSession{t: t, id: s.ID, now: now}
}

func (l *liveSession) add(out bool, data []byte) {
	text := string(data)
	if len(text) > sessionMsgBytes {
		text = text[:sessionMsgBytes]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
		text += "…"
	}
	l.t.mu.Lock()
	defer l.t.mu.Unlock()
	s := l.t.open[l.id]
	if s == nil {
		return
	}
	if out {
		s.Out++
	} else {
		s.In++
	}
	s.Messages = append(s.Messages, SessionMessage{At: l.now(), Out: out, Text: text})
	if len(s.Messages) > sessionMessages {
		s.Messages = slices.Delete(s.Messages, 0, len(s.Messages)-sessionMessages)
	}
}

func (l *liveSession) close() {
	l.t.mu.Lock()
	defer l.t.mu.Unlock()
	delete(l.t.open, l.id)
}

// Sessions lists the open stream connections, oldest first.
func (m *Memory) Sessions() []Session {
	t := &m.sessions
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Session, 0, len(t.open))
	for _, s := range t.open {
		c := *s
		c.Messages = slices.Clone(s.Messages)
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Session) int { return a.ID - b.ID })
	return out
}
