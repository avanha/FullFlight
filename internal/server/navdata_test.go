package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/avanha/fullflight/internal/navdata"
	"github.com/avanha/fullflight/internal/store"
)

// The Fixes tab asks whether the navigation database is out of date, and can have it updated: not when it already has the cycle in force,
// one at a time, not again within NavUpdateEvery, and a failure leaves the database as it was.
func TestNavDatabaseStatusAndUpdate(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) // the cycle of 26 November is in force
	old := navdata.New()
	old.Add("OLD", navdata.Point{Lat: 1, Lon: 1, Kind: "fix"})
	calls := 0
	var fail error
	fresh := navdata.New()
	fresh.FAACycle, fresh.FAAFixes = "2026-11-26", 70000
	fresh.Add("LPINE", navdata.Point{Lat: 39.67, Lon: -104.47, Kind: "fix"})
	s := &Server{Store: st, Nav: old, Now: func() time.Time { return now },
		NavUpdate: func(context.Context) (*navdata.DB, error) {
			calls++
			if fail != nil {
				return nil, fail
			}
			return fresh, nil
		}}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	status := func() (r struct {
		Stale     bool   `json:"stale"`
		Why       string `json:"why"`
		FAACycle  string `json:"faa_cycle"`
		Current   string `json:"current_cycle"`
		CanUpdate bool   `json:"can_update"`
		Names     int    `json:"names"`
	}) {
		_, body := do(t, "GET", ts.URL+"/api/navdata", "")
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatal(err, body)
		}
		return
	}
	if r := status(); !r.Stale || !strings.Contains(r.Why, "no list of US fixes") || r.Current != "2026-11-26" || !r.CanUpdate || r.Names != 1 {
		t.Errorf("an old database: %+v", r)
	}

	// a failed update changes nothing, and is not tried again at once
	fail = errors.New("the FAA did not answer")
	if code, body := do(t, "POST", ts.URL+"/api/navdata/update", ""); code != 502 || !strings.Contains(body, "did not answer") {
		t.Errorf("failure: %d %s", code, body)
	}
	if r := status(); !r.Stale {
		t.Error("a failed update replaced the database")
	}
	if code, _ := do(t, "POST", ts.URL+"/api/navdata/update", ""); code != 429 || calls != 1 {
		t.Errorf("again at once: %d after %d calls", code, calls)
	}

	// later it works, and the new database is the one in use
	now = now.Add(NavUpdateEvery + time.Minute)
	fail = nil
	if code, body := do(t, "POST", ts.URL+"/api/navdata/update", ""); code != 200 || !strings.Contains(body, `"stale":false`) {
		t.Errorf("update: %d %s", code, body)
	}
	if r := status(); r.Stale || r.FAACycle != "2026-11-26" {
		t.Errorf("after: %+v", r)
	}
	if got := s.nav().Lookup("LPINE"); len(got) != 1 {
		t.Errorf("the new database is not in use: %+v", got)
	}
	// nothing to do when it has the cycle in force
	now = now.Add(time.Hour)
	if code, body := do(t, "POST", ts.URL+"/api/navdata/update", ""); code != 409 || !strings.Contains(body, "already") || calls != 2 {
		t.Errorf("current: %d %s (%d calls)", code, body, calls)
	}
	// and two cycles on it is out of date again
	now = time.Date(2027, 1, 22, 0, 0, 0, 0, time.UTC)
	if r := status(); !r.Stale || !strings.Contains(r.Why, "2026-11-26") {
		t.Errorf("two cycles on: %+v", r)
	}
	// a server with nothing to fetch with says so
	ts2 := httptest.NewServer((&Server{Store: st, Now: func() time.Time { return now }}).Handler())
	defer ts2.Close()
	if code, _ := do(t, "POST", ts2.URL+"/api/navdata/update", ""); code != 409 {
		t.Errorf("no directory: %d", code)
	}
	if _, body := do(t, "GET", ts2.URL+"/api/navdata", ""); !strings.Contains(body, "no navigation database") || !strings.Contains(body, `"can_update":false`) {
		t.Errorf("no database: %s", body)
	}
}
