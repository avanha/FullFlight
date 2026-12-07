package heard

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Pool follows stations other than your own, each when someone asks for it: a tracker is made for a station the first time the page asks
// about it, fetches only while the page keeps asking (see Tracker.Snapshot), and is let go after Idle without a request. At most Max are
// held at once, so a visitor cannot make us read every station on airframes.io.
type Pool struct {
	New  func(ident string) *Tracker
	Max  int           // default 4
	Idle time.Duration // default 15 minutes
	Now  func() time.Time

	mu sync.Mutex
	m  map[string]*pooled
}

type pooled struct {
	t    *Tracker
	used time.Time
}

func (p *Pool) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// Get is the tracker of the station with this name, made if it is not held. It is an error when Max stations are already held.
func (p *Pool) Get(ident string) (*Tracker, error) {
	key := strings.ToUpper(strings.TrimSpace(ident))
	if key == "" {
		return nil, fmt.Errorf("no station named")
	}
	max, idle := p.Max, p.Idle
	if max <= 0 {
		max = 4
	}
	if idle <= 0 {
		idle = 15 * time.Minute
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if p.m == nil {
		p.m = map[string]*pooled{}
	}
	for k, e := range p.m {
		if now.Sub(e.used) > idle {
			delete(p.m, k)
		}
	}
	if e := p.m[key]; e != nil {
		e.used = now
		return e.t, nil
	}
	if len(p.m) >= max {
		return nil, fmt.Errorf("%d other stations are being followed already: one is let go after %d minutes without anyone looking at it", len(p.m), int(idle/time.Minute))
	}
	e := &pooled{t: p.New(ident), used: now}
	p.m[key] = e
	return e.t, nil
}
