package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/avanha/fullflight/internal/airports"
	"github.com/avanha/fullflight/internal/decoder"
	"github.com/avanha/fullflight/internal/flightplan"
	"github.com/avanha/fullflight/internal/geo"
	"github.com/avanha/fullflight/internal/store"
)

// planJSON is a filed flight plan resolved to positions, for drawing and projecting along.
type planJSON struct {
	ID       int64              `json:"id"`
	T        time.Time          `json:"t"` // when the message arrived
	Callsign string             `json:"callsign,omitempty"`
	From     string             `json:"from"`
	To       string             `json:"to"`
	FromName string             `json:"from_name,omitempty"`
	ToName   string             `json:"to_name,omitempty"`
	Points   []flightplan.Point `json:"points"`
	Missing  []string           `json:"missing,omitempty"` // fixes whose position we could not find
	Kind     string             `json:"kind,omitempty"`    // "clearance": an oceanic clearance, the route over the ocean only, not a flight plan; "pdc": a pre-departure clearance; "winds": the route a request for winds names; "route": a route sent to the aircraft; "profile": the route ahead with the times and altitudes the aircraft predicts
	Detail   string             `json:"detail,omitempty"`  // a clearance's track, level and entry
	IDs      []int64            `json:"ids,omitempty"`     // every message that sent it (a plan is sent again, and heard by more than one station)
}

// routeResolver turns the route a message carries (a flight plan, a clearance, a request for winds, a route sent to the aircraft, a predicted route) into
// positions. A fix name's positions are what we have learned of it from aircraft's own reports if anything (that is current, and covers names the 2013
// database lacks), else the navigation database. It is made once for a batch of messages and used for each.
type routeResolver struct {
	s       *Server
	learned map[string][][2]float64
}

func (s *Server) newRouteResolver() *routeResolver {
	return &routeResolver{s: s, learned: map[string][][2]float64{}}
}

func (r *routeResolver) lookup(name string) [][2]float64 {
	var out [][2]float64
	for _, l := range r.s.Store.LearnedFixes(name) {
		out = append(out, [2]float64{l.Lat, l.Lon})
	}
	if len(out) > 0 {
		r.learned[name] = out
		return out
	}
	for _, p := range r.s.nav().Lookup(name) {
		if r.s.Store.SuspectFix(name, p.Lat, p.Lon) {
			continue // a flight plan showed the database wrong about it
		}
		out = append(out, [2]float64{p.Lat, p.Lon})
	}
	return out
}

func airportPos(code string) (float64, float64, bool) {
	a, ok := airports.Lookup(code)
	return a.Lat, a.Lon, ok
}

// planOf reads the route a message carries, or reports that it carries none. key says which messages carry the same route (it is sent again, and heard
// by more than one station); given is how many of a flight plan's fixes came with coordinates (a station may have heard only part of a message); dropped
// are the points taken out of a flight plan's route as detours, for the caller to remember as wrong if it keeps such things. near, if not nil, is where the
// aircraft was: of the places that share the name of the route's first fix, the one nearest it is taken (the route's other fixes follow from that).
func (r *routeResolver) planOf(m store.Message, near *[2]float64) (p planJSON, key string, given int, dropped []flightplan.Point, ok bool) {
	lookup := r.lookup
	switch m.Kind {
	case "oceanic_clearance":
		var d struct {
			Fields struct {
				Clearance *decoder.Clearance `json:"clearance"`
			} `json:"fields"`
		}
		if json.Unmarshal([]byte(m.Decoded), &d) != nil || d.Fields.Clearance == nil {
			return
		}
		c := d.Fields.Clearance
		if c.What != "clearance" || c.Route == nil {
			return
		}
		pts, missing := flightplan.ResolveFrom(c.Route, lookup, airportPos, near) // no origin or destination: just the fixes
		detail := c.Track
		if detail != "" {
			detail += " \u00b7 "
		}
		detail += fmt.Sprintf("FL%d M%.2f \u00b7 entry %s %s", c.Level, c.Mach, c.Entry, c.EntryTime)
		return planJSON{ID: m.ID, T: m.T, Callsign: c.Callsign, To: c.Dest, Points: pts, Missing: missing, Kind: "clearance", Detail: detail, IDs: []int64{m.ID}},
			"clearance|" + c.Callsign + "|" + routeKey(c.Route), 0, nil, true
	case "departure_clearance":
		var d struct {
			Fields struct {
				PDC *decoder.DepartureClearance `json:"pdc"`
			} `json:"fields"`
		}
		if json.Unmarshal([]byte(m.Decoded), &d) != nil || d.Fields.PDC == nil || d.Fields.PDC.Route == nil {
			return
		}
		c := d.Fields.PDC
		route := *c.Route // from the origin airport, to no airport: the clearance stops short of the destination
		route.From = c.Origin
		pts, missing := flightplan.ResolveFrom(&route, lookup, airportPos, near)
		pts, missing, _ = dropDetours(pts, missing)
		at := m.At // issued on its day and time, whenever it was delivered
		if at.IsZero() {
			at = m.T
		}
		detail := c.SID
		if c.Runway != "" {
			detail = fmt.Sprintf("runway %s, %s", c.Runway, c.SID)
		}
		if c.Transition != "" {
			detail += " (" + c.Transition + ")"
		}
		detail += fmt.Sprintf(" \u00b7 climb %d ft \u00b7 departure %s \u00b7 squawk %s \u00b7 issued on day %s at %sZ", c.ClimbTo, c.DepFreq, c.Squawk, c.Day, c.Time)
		if c.Remark != "" {
			detail += " \u00b7 " + strings.ToLower(c.Remark)
		}
		return planJSON{ID: m.ID, T: at, Callsign: c.Callsign, From: c.Origin, To: c.Dest, Points: pts, Missing: missing, Kind: "pdc", Detail: detail, IDs: []int64{m.ID}},
			"pdc|" + c.Callsign + "|" + c.Origin + "|" + routeKey(c.Route), 0, nil, true
	case "route_profile":
		// The points come with their coordinates, so there is nothing to look up; each is named by when and how high the aircraft expects to be.
		var d struct {
			Fields struct {
				Profile *decoder.Profile `json:"profile"`
			} `json:"fields"`
		}
		if json.Unmarshal([]byte(m.Decoded), &d) != nil || d.Fields.Profile == nil {
			return
		}
		var pts []flightplan.Point
		key = "profile|"
		for _, q := range d.Fields.Profile.Points {
			var name []string
			if len(q.Time) == 6 {
				name = append(name, q.Time[:2]+":"+q.Time[2:4]+":"+q.Time[4:]+"Z")
			}
			if q.AltFt != nil {
				name = append(name, fmt.Sprintf("%.0f ft", *q.AltFt))
			}
			pts = append(pts, flightplan.Point{Name: strings.Join(name, " "), Lat: q.Lat, Lon: q.Lon, Kind: "given"})
			key += fmt.Sprintf("%.4f,%.4f ", q.Lat, q.Lon)
		}
		if len(pts) < 2 {
			return
		}
		return planJSON{ID: m.ID, T: m.T, Points: pts, Kind: "profile", Detail: "route ahead with the times and altitudes the aircraft predicts", IDs: []int64{m.ID}}, key, 0, nil, true
	case "wind_forecast", "route_uplink":
		// A request for winds names the route the flight computer is flying (the fixes it wants winds at), and a route uplink is that route sent
		// to it: the route ahead, which we may have no flight plan for. It is drawn when that message is selected; it is not the flight's filed plan.
		var d struct {
			Fields struct {
				PWI   *decoder.PWI         `json:"pwi"`
				Route *decoder.RouteUplink `json:"route"`
			} `json:"fields"`
		}
		if json.Unmarshal([]byte(m.Decoded), &d) != nil {
			return
		}
		var names []string
		kind, detail := "winds", "route of a request for winds"
		switch {
		case d.Fields.PWI != nil && d.Fields.PWI.What == "request":
			names = d.Fields.PWI.Route
			if d.Fields.PWI.Partial {
				detail += " (last part only)"
			}
			levels := make([]string, 0, len(d.Fields.PWI.ReqFLs))
			for _, fl := range d.Fields.PWI.ReqFLs {
				levels = append(levels, fmt.Sprint(fl))
			}
			if len(levels) > 0 {
				detail += " at FL" + strings.Join(levels, "/")
			}
		case d.Fields.Route != nil:
			names = d.Fields.Route.Route
			kind, detail = "route", "route sent to the aircraft"
		default:
			return
		}
		plan := &flightplan.Plan{}
		for _, name := range names {
			if name == "" {
				continue
			}
			f := flightplan.Fix{Name: name}
			if lat, lon, ok := flightplan.ParseCoord(name); ok { // an oceanic point written as its coordinates: N41000W140000
				f.Lat, f.Lon, f.HasPos = lat, lon, true
			}
			plan.Fixes = append(plan.Fixes, f)
		}
		if len(plan.Fixes) < 2 {
			return
		}
		// (the route may begin or end with an airport, which is no fix)
		withAirports := func(name string) [][2]float64 {
			if pos := lookup(name); len(pos) > 0 {
				return pos
			}
			if lat, lon, ok := airportPos(name); ok && len(name) == 4 {
				return [][2]float64{{lat, lon}}
			}
			return nil
		}
		pts, missing := flightplan.ResolveFrom(plan, withAirports, airportPos, near)
		pts, missing, _ = dropDetours(pts, missing)
		return planJSON{ID: m.ID, T: m.T, Points: pts, Missing: missing, Kind: kind, Detail: detail, IDs: []int64{m.ID}}, kind + "|" + routeKey(plan), 0, nil, true
	case "flight_plan", "fms_position": // (an FMS report carries its plan)
		var d struct {
			Fields struct {
				Plan *flightplan.Plan `json:"plan"`
			} `json:"fields"`
		}
		if json.Unmarshal([]byte(m.Decoded), &d) != nil || d.Fields.Plan == nil {
			return
		}
		fp := d.Fields.Plan
		pts, missing := flightplan.ResolveFrom(fp, lookup, airportPos, near)
		for i := range pts {
			if pts[i].Kind == "fix" && len(r.learned[pts[i].Name]) > 0 {
				pts[i].Kind = "learned"
			}
		}
		// A learned position is the aircraft's own; one from the database that sends the route far off and back is the wrong place of that
		// name, and is remembered as such.
		pts, missing, dropped = dropDetours(pts, missing)
		j := planJSON{ID: m.ID, T: m.T, Callsign: fp.Callsign, From: fp.From, To: fp.To, Points: pts, Missing: missing, IDs: []int64{m.ID}}
		if a, ok := airports.Lookup(fp.From); ok {
			j.FromName = a.Name
		}
		if a, ok := airports.Lookup(fp.To); ok {
			j.ToName = a.Name
		}
		return j, fp.Callsign + "|" + fp.From + "|" + fp.To + "|" + routeKey(fp), len(pts) - len(missing), dropped, true
	}
	return
}

// plans serves the flight plans an aircraft sent, oldest first. A plan is often sent several times (heard by
// more than one station, or re-sent when the crew changes it); identical ones are reported once, at the
// time of the newest. Fixes named without coordinates are placed from what we have learned of them, else from the
// navigation database.
func (s *Server) plans(w http.ResponseWriter, r *http.Request) {
	hex := strings.ToUpper(r.PathValue("hex"))
	since, until := s.window(r, 96, 24*30)
	ms, err := s.Store.Messages(hex, since, until, 2000)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	rr := s.newRouteResolver()
	out := []planJSON{}
	seen := map[string]int{}  // identical plans: index of the one kept
	given := map[string]int{} // how many of its fixes came with coordinates (a station may have heard only part of a message)
	for _, m := range ms {    // oldest first
		p, key, n, dropped, ok := rr.planOf(m, nil)
		if !ok {
			continue
		}
		for _, d := range dropped {
			s.Store.MarkFixSuspect(d.Name, d.Lat, d.Lon, fmt.Sprintf("sent the route of the flight plan of %s %s\u2192%s far off its course", p.Callsign, p.From, p.To), m.T)
		}
		if k, dup := seen[key]; dup {
			out[k].T, out[k].ID = p.T, p.ID
			out[k].IDs = append(out[k].IDs, p.ID)
			if p.Kind == "" && n >= given[key] { // a flight plan: the newer copy is at least as complete
				out[k].Points, out[k].Missing, given[key] = p.Points, p.Missing, n
			}
			continue
		}
		given[key] = n
		seen[key] = len(out)
		out = append(out, p)
	}
	writeJSON(w, 200, out)
}

// dropDetours takes out of a resolved route the named points from the database that send it a long way off and back: the navigation database is from
// 2013, and a fix introduced since can share its name with an older one on the far side of the world. A point is dropped when the
// route goes over 300 nm out of its way to reach it, and is listed as not placed. The points taken out are returned too.
func dropDetours(pts []flightplan.Point, missing []string) (kept []flightplan.Point, notPlaced []string, dropped []flightplan.Point) {
	out := pts[:0:0]
	for i, p := range pts {
		if p.Kind == "fix" {
			if i > 0 && i+1 < len(pts) {
				prev, next := out[len(out)-1], pts[i+1]
				in, onward, direct := geo.DistNM(prev.Lat, prev.Lon, p.Lat, p.Lon), geo.DistNM(p.Lat, p.Lon, next.Lat, next.Lon), geo.DistNM(prev.Lat, prev.Lon, next.Lat, next.Lon)
				if in+onward-direct > 300 && in+onward > 2*direct {
					missing = append(missing, p.Name)
					dropped = append(dropped, p)
					continue
				}
			}
		}
		out = append(out, p)
	}
	return out, missing, dropped
}

func routeKey(p *flightplan.Plan) string {
	var b strings.Builder
	for _, f := range p.Fixes {
		b.WriteString(f.Name)
		b.WriteByte(' ')
	}
	return b.String()
}
