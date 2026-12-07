package heard

import (
	"testing"
	"time"
)

// A station is followed from the first request for it, once however it is spelt, up to Max at a time, and let go after Idle.
func TestPoolHoldsAFewStationsAndLetsGoOfIdleOnes(t *testing.T) {
	now := t0
	made := 0
	p := &Pool{New: func(id string) *Tracker { made++; return &Tracker{Ident: id} }, Max: 2, Idle: 10 * time.Minute, Now: func() time.Time { return now }}
	a, err := p.Get("OV-KEIK-VDL")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := p.Get("ov-keik-vdl"); b != a || made != 1 {
		t.Errorf("the same station twice: %v, %d made", b == a, made)
	}
	if _, err = p.Get("OTHER-1"); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Get("OTHER-2"); err == nil {
		t.Error("a third station was taken with two held")
	}
	now = now.Add(11 * time.Minute) // both idle: let go
	if _, err = p.Get("OTHER-2"); err != nil {
		t.Errorf("after the others went idle: %v", err)
	}
	if _, err = p.Get(" "); err == nil {
		t.Error("no name is not a station")
	}
}
