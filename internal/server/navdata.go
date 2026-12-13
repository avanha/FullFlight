package server

import (
	"context"
	"net/http"
	"time"

	"github.com/avanha/fullflight/internal/navdata"
)

// NavUpdateEvery is the least time between attempts to update the navigation database from the UI: the FAA's list is a few megabytes and
// changes every 28 days, so a second click soon after one is not sent on.
const NavUpdateEvery = 10 * time.Minute

// nav is the navigation database in use: an update from the UI replaces it while requests are being served.
func (s *Server) nav() *navdata.DB {
	s.navMu.RLock()
	defer s.navMu.RUnlock()
	return s.Nav
}

// navStatus answers what the navigation database holds and whether it is out of date, for the badge on the Fixes tab.
func (s *Server) navStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.navStatusBody())
}

type navStatusJSON struct {
	navdata.Status
	CanUpdate bool `json:"can_update"` // the app can fetch it (the directory is set)
}

func (s *Server) navStatusBody() navStatusJSON {
	return navStatusJSON{Status: s.nav().Status(s.now()), CanUpdate: s.NavUpdate != nil}
}

// navUpdate fetches the FAA's current list of US fixes (and the 2013 files if they are not there) and starts using it. One at a time, not
// when the database is already the cycle in force, and not again within NavUpdateEvery of the last attempt.
func (s *Server) navUpdate(w http.ResponseWriter, r *http.Request) {
	if s.NavUpdate == nil {
		fail(w, http.StatusConflict, "no navigation directory is configured")
		return
	}
	now := s.now()
	if st := s.nav().Status(now); st.FAACycle == st.Current && st.FAACycle != "" {
		fail(w, http.StatusConflict, "the database already has the FAA's cycle in force, "+st.Current)
		return
	}
	s.navMu.Lock()
	switch {
	case s.navBusy:
		s.navMu.Unlock()
		fail(w, http.StatusConflict, "an update is already under way")
		return
	case !s.navTried.IsZero() && now.Sub(s.navTried) < NavUpdateEvery:
		s.navMu.Unlock()
		fail(w, http.StatusTooManyRequests, "an update was tried a moment ago; try again in a few minutes")
		return
	}
	s.navBusy, s.navTried = true, now
	s.navMu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	db, err := s.NavUpdate(ctx)

	s.navMu.Lock()
	s.navBusy = false
	if err == nil {
		s.Nav = db
	}
	s.navMu.Unlock()
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.navStatusBody())
}
