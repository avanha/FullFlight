package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/avanha/fullflight/internal/heard"
	"github.com/avanha/fullflight/internal/regs"
	"github.com/avanha/fullflight/internal/store"
	"github.com/avanha/fullflight/internal/waypoints"
)

// HeardSource is what the Heard page asks of the tracker of your own station (internal/heard).
type HeardSource interface {
	Snapshot(ctx context.Context, minutes int) (heard.Snapshot, error)
	Heard(hex string) []heard.Msg
	History(ctx context.Context, hex string) ([]heard.Msg, error)
}

// HeardWindows are the windows the page offers, in minutes.
var HeardWindows = []int{5, 10, 15, 30}

type heardStationJSON struct {
	Ident   string   `json:"ident"`
	ID      int64    `json:"id"`
	Lat     *float64 `json:"lat,omitempty"`
	Lon     *float64 `json:"lon,omitempty"`
	Airport string   `json:"airport,omitempty"`
}

type heardPosJSON struct {
	Lat    float64   `json:"lat"`
	Lon    float64   `json:"lon"`
	AltFt  *float64  `json:"alt_ft,omitempty"`
	Track  *float64  `json:"track,omitempty"`
	GS     *float64  `json:"gs,omitempty"`
	T      time.Time `json:"t"`
	Source string    `json:"source"` // "message", or the ADS-B source
}

type heardAircraftJSON struct {
	Hex         string         `json:"hex"`
	Tail        string         `json:"tail,omitempty"`
	Flight      string         `json:"flight,omitempty"`
	Callsign    string         `json:"callsign,omitempty"` // ADS-B's name for the flight, which may not be the messages'
	Type        string         `json:"type,omitempty"`
	Country     string         `json:"country,omitempty"`
	CountryCode string         `json:"country_code,omitempty"`
	HexMismatch string         `json:"hex_mismatch,omitempty"`
	First       time.Time      `json:"first"`
	Last        time.Time      `json:"last"`
	Messages    int            `json:"messages"`
	Kind        string         `json:"kind,omitempty"`
	Summary     string         `json:"summary,omitempty"`
	Pos         *heardPosJSON  `json:"pos"`               // where it is now; null: heard, but we do not know where it is
	MsgPos      *heardPosJSON  `json:"msg_pos,omitempty"` // the last position a message gave the station
	Trail       []heardPosJSON `json:"trail,omitempty"`   // every position in the window, oldest first
	Watched     bool           `json:"watched,omitempty"`
	TypeManual  bool           `json:"type_manual,omitempty"` // Type is one entered by hand on the Airframes page
	Notes       int            `json:"notes"`                 // how many notes the airframe has
	// Marks are the messages to draw on the map, in the form the map page's list has them (without their raw text, which comes with the
	// aircraft's messages): those that carry a position, and D-ATIS, METAR and TAF requests, which are marked where the aircraft was.
	Marks []messageJSON `json:"marks,omitempty"`
}

type heardJSON struct {
	Station  heardStationJSON    `json:"station"`
	Minutes  int                 `json:"minutes"`
	Default  int                 `json:"default_minutes"`
	Options  []int               `json:"options"`
	Asof     time.Time           `json:"asof,omitzero"` // when the station's messages were last fetched
	Error    string              `json:"error,omitempty"`
	Loading  bool                `json:"loading,omitempty"` // the station's messages are still being fetched: this is what has come so far, and the page asks again soon
	Status   string              `json:"status,omitempty"`  // what is being done
	Aircraft []heardAircraftJSON `json:"aircraft"`
}

// stationNameRe is what a station's name on airframes.io may be made of (OV-KEIK-VDL, 4DA-SAT-1): anything else is not looked up.
var stationNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// heardFor is the tracker of the station a request names (?station=, a name as the Stations page has it): your own, when it is not named or
// is the one in the config, else one held in HeardOthers for as long as it is looked at. It answers the request itself when there is none.
func (s *Server) heardFor(w http.ResponseWriter, r *http.Request) (HeardSource, bool) {
	name := strings.TrimSpace(r.URL.Query().Get("station"))
	if name == "" || (s.Heard != nil && strings.EqualFold(name, s.HeardIdent)) {
		if s.Heard == nil {
			fail(w, 404, "no station is set up: put station: {ident: <your station's name on airframes.io>} in config.yaml and restart")
			return nil, false
		}
		return s.Heard, true
	}
	if !stationNameRe.MatchString(name) {
		fail(w, 400, "not a station name: "+name)
		return nil, false
	}
	if s.HeardOthers == nil {
		fail(w, 404, "other stations cannot be followed here")
		return nil, false
	}
	src, err := s.HeardOthers(name)
	if err != nil {
		fail(w, 503, err.Error())
		return nil, false
	}
	return src, true
}

// heard lists the aircraft your station has heard in the last few minutes, with where each is where that is known.
// Query: minutes (5, 10, 15 or 30; default is the configured one), station (another station's name; default is your own).
func (s *Server) heard(w http.ResponseWriter, r *http.Request) {
	src, ok := s.heardFor(w, r)
	if !ok {
		return
	}
	minutes := s.HeardMinutes
	if minutes == 0 {
		minutes = 15
	}
	if m, err := strconv.Atoi(r.URL.Query().Get("minutes")); err == nil && m > 0 {
		minutes = m
	}
	snap, err := src.Snapshot(r.Context(), minutes)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	watched := map[string]bool{}
	if ws, err := s.Store.ListWatches(true); err == nil {
		for _, e := range ws {
			if e.Hex != "" {
				watched[strings.ToUpper(e.Hex)] = true
			}
		}
	}
	def := s.HeardMinutes
	if def == 0 {
		def = 15
	}
	out := heardJSON{Station: heardStationJSON{Ident: snap.Station.Ident, ID: snap.Station.ID, Lat: snap.Station.Lat, Lon: snap.Station.Lon, Airport: snap.Station.Airport},
		Minutes: snap.Minutes, Default: def, Options: HeardWindows, Asof: snap.Asof, Error: snap.Error, Loading: snap.Loading, Status: snap.Status, Aircraft: []heardAircraftJSON{}}
	res := &waypoints.Resolver{Store: s.Store, Nav: s.nav()}
	for _, a := range snap.Aircraft {
		j := heardAircraftJSON{Hex: a.Hex, Tail: a.Tail, Flight: a.Flight, Callsign: a.Callsign, Type: a.Type, First: a.First, Last: a.Last, Messages: a.Messages,
			Kind: a.Kind, Summary: a.Summary, Watched: watched[a.Hex]}
		if t := s.Store.TypeForHex(a.Hex); t != "" {
			j.Type = t // one you entered, or one a feed gave us before
		}
		j.TypeManual = s.Store.ManualType(a.Hex) != ""
		j.Notes, _ = s.Store.NoteSummary(a.Hex)
		j.Country, j.CountryCode, _ = regs.CountryFor(a.Hex, a.Tail)
		if a.Tail != "" {
			j.HexMismatch = regs.HexMismatch(a.Hex, a.Tail)
		}
		if p := a.Pos; p != nil {
			j.Pos = &heardPosJSON{Lat: p.Lat, Lon: p.Lon, AltFt: p.AltFt, Track: p.Track, GS: p.GS, T: p.T, Source: p.Source}
		}
		pj := func(p heard.Position) heardPosJSON {
			return heardPosJSON{Lat: p.Lat, Lon: p.Lon, AltFt: p.AltFt, Track: p.Track, GS: p.GS, T: p.T, Source: p.Source}
		}
		if a.MsgPos != nil {
			p := pj(*a.MsgPos)
			j.MsgPos = &p
		}
		for _, p := range a.Trail {
			j.Trail = append(j.Trail, pj(p))
		}
		for _, m := range src.Heard(a.Hex) {
			if m.Lat == nil && len(atisAirportsOf(m.Message)) == 0 {
				continue
			}
			mj := s.messageBase(m.Message, res)
			mj.Raw, mj.Detail, mj.Waypoints, mj.Engine, mj.Level = "", "", nil, nil, m.Level
			j.Marks = append(j.Marks, mj)
		}
		out.Aircraft = append(out.Aircraft, j)
	}
	writeJSON(w, 200, out)
}

// heardMessages returns the messages of one aircraft: those the station heard, oldest first, or with all=1 what airframes.io holds for it
// from every station over the last day (one request).
func (s *Server) heardMessages(w http.ResponseWriter, r *http.Request) {
	src, ok := s.heardFor(w, r)
	if !ok {
		return
	}
	hex, ok := noteHex(w, r)
	if !ok {
		return
	}
	var ms []heard.Msg
	if r.URL.Query().Get("all") == "1" {
		var err error
		if ms, err = src.History(r.Context(), hex); err != nil {
			status := 502
			if errors.Is(err, context.Canceled) {
				status = 499
			}
			fail(w, status, err.Error())
			return
		}
	} else {
		ms = src.Heard(hex)
	}
	res := &waypoints.Resolver{Store: s.Store, Nav: s.nav()}
	raw := make([]store.Message, 0, len(ms))
	levelByID := make(map[int64]*float64, len(ms))
	for _, m := range ms {
		raw = append(raw, m.Message)
		levelByID[m.ID] = m.Level
	}
	joined, partOf, parts := assembleAndFold(raw)
	byID := make(map[int64]store.Message, len(joined))
	for _, m := range joined {
		byID[m.ID] = m
	}
	routes := s.newRouteResolver()
	out := make([]messageJSON, 0, len(joined))
	for i, m := range joined {
		j := s.messageBase(m, res)
		j.Assembled, j.PartOf = m.ID < 0, partOf[m.ID]
		j.Level = levelByID[m.ID]
		if j.Level == nil && len(parts[m.ID]) > 0 {
			j.Level = levelByID[parts[m.ID][0]]
		}
		for _, id := range parts[m.ID] {
			p := byID[id]
			j.Parts = append(j.Parts, partJSON{ID: id, T: p.T, Label: p.Label, MsgNum: p.MsgNum, Station: p.Station})
		}
		// A message that carries a route has it resolved here, as the map page's plans are, since these messages are not stored for the page to ask about. It
		// is told where the aircraft was (where the message says, else the nearest message that does) to choose among places that share a fix's name.
		if j.RouteInfo {
			if p, _, _, _, ok := routes.planOf(m, positionNear(joined, i)); ok {
				j.Plan = &p
			}
		}
		out = append(out, j)
	}
	writeJSON(w, 200, out)
}

// positionNear is where the aircraft was at message i of its messages (oldest first): the message's own position, else that of the nearest message
// before it that has one, else the nearest after; nil when none of them has.
func positionNear(ms []store.Message, i int) *[2]float64 {
	at := func(m store.Message) *[2]float64 {
		if m.Lat == nil || m.Lon == nil {
			return nil
		}
		return &[2]float64{*m.Lat, *m.Lon}
	}
	for k := i; k >= 0; k-- {
		if p := at(ms[k]); p != nil {
			return p
		}
	}
	for k := i + 1; k < len(ms); k++ {
		if p := at(ms[k]); p != nil {
			return p
		}
	}
	return nil
}
