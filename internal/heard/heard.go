// Package heard follows the aircraft one receiving station hears: which aircraft its messages came from in the last half hour, what
// they said, and where each is (from a position in a message, or from ADS-B when the sources have the aircraft). It exists for the
// station you run yourself, so you can see what it is hearing.
//
// It is made to cost little. Nothing is fetched until someone asks (the page polls while it is open), airframes.io is asked for what is
// new since the last time and at most every Refresh, ADS-B only every AdsbEvery, and the messages are kept in memory for Keep and not
// stored: a busy station delivers a hundred messages every few minutes, which would swamp the database.
package heard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/avanha/fullflight/internal/adsb"
	"github.com/avanha/fullflight/internal/airframes"
	"github.com/avanha/fullflight/internal/store"
)

const (
	// Keep is how long what the station heard is kept: the longest window the page offers.
	Keep = 30 * time.Minute
	// OtherRefresh is the least time between fetches of the messages of a station that is not your own (the Stations page's link): they are
	// looked at, not watched, so half as often as yours.
	OtherRefresh = time.Minute
	// AdsbEvery is the least time between asks of the ADS-B sources for where the heard aircraft are.
	AdsbEvery = time.Minute
	// MaxPages bounds one catch-up from airframes.io: a hundred messages a page, so a thousand and more messages.
	MaxPages = 12
	// PerAircraft is how many messages are kept for one aircraft.
	PerAircraft = 150
	// positionMaxAge is how old an ADS-B position may be and still be shown.
	positionMaxAge = 15 * time.Minute
)

// Messages is what the tracker needs of airframes.io.
type Messages interface {
	StationMessages(ctx context.Context, stationID int64, since time.Time, beforeID int64) ([]airframes.Message, error)
	StationByIdent(ctx context.Context, ident string) (*airframes.StationInfo, error)
	StationByID(ctx context.Context, id int64) (*airframes.StationInfo, error)
	Messages(ctx context.Context, hex string, since, until time.Time) ([]airframes.Message, error)
}

// Positions is what the tracker needs of the ADS-B sources.
type Positions interface {
	Hexes(ctx context.Context, hexes []string) ([]adsb.Aircraft, error)
}

// Msg is a message the station heard, decoded.
type Msg struct {
	store.Message
	Level *float64 // the signal level at the station, in dB
}

// Position is where an aircraft was last known to be.
type Position struct {
	Lat, Lon float64
	AltFt    *float64
	Track    *float64
	GS       *float64
	T        time.Time
	Source   string // "message", or the ADS-B source's name
	// Held is when the message that gave the position reached the station: it is kept as long as the message is, however long the report was
	// in coming (an ACMF report of 20:16 delivered at 20:28 must not leave the track while its message is still listed).
	Held time.Time
}

// Aircraft is one aircraft the station has heard.
type Aircraft struct {
	Hex      string
	Tail     string
	Flight   string // as the messages call it (Delta writes NW0912 for what ADS-B calls DAL912)
	Callsign string // as ADS-B calls it
	Type     string // from ADS-B, when the sources have it
	First    time.Time
	Last     time.Time
	Messages int
	Kind     string // of the newest message
	Summary  string
	Pos      *Position // where it is now (the newer of the last message's position and ADS-B's); nil: heard, but not placed
	// MsgPos is the last position a message delivered to the station gave, which Pos is not when ADS-B has a newer one. nil: none held.
	MsgPos *Position
	// Trail is every position known for it in the window, oldest first: those in messages, and those ADS-B gave each time it was asked.
	Trail []Position
}

// Station is the receiver being followed.
type Station struct {
	Ident    string
	ID       int64
	Lat, Lon *float64
	Airport  string
}

// Snapshot is what the page shows.
type Snapshot struct {
	Station  Station
	Asof     time.Time // when the station's messages were last fetched
	Minutes  int
	Aircraft []Aircraft // those heard within Minutes, the newest first
	Error    string     // the last thing that went wrong, which may leave the rest out of date
	Loading  bool       // the messages are being fetched or placed: what is listed is what has come so far
	Status   string     // what is being done, while Loading
}

// Tracker follows one station. Its zero value is not usable: set Source, Ident or ID, and the rest as needed.
type Tracker struct {
	Source  Messages
	ADSB    Positions // nil: no positions but the messages'
	Ident   string    // the station's name (OV-KEIK-VDL)
	ID      int64     // its number; found from the name when it is not given
	Refresh time.Duration
	Now     func() time.Time
	// Decode turns one message into our decode of it, filed under the aircraft's address.
	Decode func(hex string, raw airframes.Message) (store.Message, bool)
	// Async makes Snapshot answer at once with what is held and fetch what is due in the background. The page, which shows what it is given
	// and asks again soon, then draws without waiting for airframes.io and the ADS-B sources.
	Async bool

	run        sync.Mutex // held for a whole refresh, so there is one at a time
	mu         sync.Mutex // guards what follows; never held across a request
	station    Station
	stationAt  time.Time // when we last tried to learn the station
	fetchedAt  time.Time
	adsbAt     time.Time
	newest     time.Time // the newest message's time, so the next fetch asks only for what is after it
	seen       map[int64]bool
	air        map[string]*track
	lastErr    string
	running    bool   // a refresh is under way
	status     string // what it is doing
	stationErr string // why the station could not be found
}

type track struct {
	a     Aircraft
	msgs  []Msg
	msgP  *Position // from the newest message that had one
	adsb  *Position
	asked bool // the ADS-B sources have been asked about it
	// Every position held for the aircraft, to draw its track: those messages gave, and those ADS-B gave when asked (a new one only when
	// the aircraft has moved), both oldest first and dropped after Keep.
	msgPts, adsbPts []Position
}

var hexRe = regexp.MustCompile(`^[0-9A-F]{6}$`)

func (t *Tracker) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

func (t *Tracker) refresh() time.Duration {
	if t.Refresh > 0 {
		return t.Refresh
	}
	return 30 * time.Second
}

// Snapshot lists the aircraft heard in the last minutes. With Async set it answers at once with what is held (the page is asked again soon
// after, and meanwhile Loading says that the messages are still being fetched); otherwise it first brings what the station heard up to
// date, if that is not new enough. A failure to reach airframes.io is reported in Error with whatever was held; it is an error only when the
// station could not be found at all.
func (t *Tracker) Snapshot(ctx context.Context, minutes int) (Snapshot, error) {
	if t.Async {
		t.kick()
	} else if err := t.refreshNow(ctx); err != nil {
		return Snapshot{}, err
	}
	return t.view(minutes)
}

// view is the aircraft held, heard in the last minutes.
func (t *Tracker) view(minutes int) (Snapshot, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	if t.station.ID == 0 && t.stationErr != "" {
		return Snapshot{}, errors.New(t.stationErr)
	}
	if minutes <= 0 || time.Duration(minutes)*time.Minute > Keep {
		minutes = int(Keep / time.Minute)
	}
	cut := now.Add(-time.Duration(minutes) * time.Minute)
	station := t.station
	if station.ID == 0 { // not found yet: what the config gave
		station = Station{Ident: t.Ident, ID: t.ID}
	}
	snap := Snapshot{Station: station, Asof: t.fetchedAt, Minutes: minutes, Error: t.lastErr, Loading: t.running, Status: t.status}
	for _, tr := range t.air {
		if tr.a.Last.Before(cut) {
			continue
		}
		a := tr.a
		a.Pos = tr.position(now)
		if tr.msgP != nil && now.Sub(tr.msgP.Held) <= Keep {
			p := *tr.msgP
			a.MsgPos = &p
		}
		a.Trail = tr.trail(time.Time{}) // all it holds, as the marks are: a dot with no line to the next would show where the window cut it
		snap.Aircraft = append(snap.Aircraft, a)
	}
	sort.Slice(snap.Aircraft, func(i, j int) bool {
		if !snap.Aircraft[i].Last.Equal(snap.Aircraft[j].Last) {
			return snap.Aircraft[i].Last.After(snap.Aircraft[j].Last)
		}
		return snap.Aircraft[i].Hex < snap.Aircraft[j].Hex
	})
	return snap, nil
}

// refreshNow brings what is held up to date, waiting for a refresh already under way (this is the way tests and callers that cannot
// answer with less go).
func (t *Tracker) refreshNow(ctx context.Context) error {
	t.run.Lock()
	defer t.run.Unlock()
	return t.runRefresh(ctx)
}

// kick starts a refresh in the background if one is due and none is under way.
func (t *Tracker) kick() {
	t.mu.Lock()
	now := t.now()
	due := t.station.ID == 0 || t.fetchedAt.IsZero() || now.Sub(t.fetchedAt) >= t.refresh() || now.Before(t.fetchedAt) ||
		(t.ADSB != nil && len(t.air) > 0 && now.Sub(t.adsbAt) >= AdsbEvery)
	busy := t.running
	t.mu.Unlock()
	if !due || busy || !t.run.TryLock() {
		return
	}
	t.mu.Lock()
	t.running = true // before it answers, so the first answer already says so
	t.mu.Unlock()
	go func() {
		defer t.run.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		t.runRefresh(ctx)
	}()
}

// runRefresh is one refresh, marked as under way while it runs. The caller holds t.run.
func (t *Tracker) runRefresh(ctx context.Context) error {
	t.mu.Lock()
	t.running = true
	t.mu.Unlock()
	err := t.bringUpToDate(ctx)
	t.mu.Lock()
	t.running, t.status = false, ""
	t.stationErr = ""
	if err != nil {
		t.stationErr = err.Error()
	}
	t.mu.Unlock()
	return err
}

// bringUpToDate learns the station if need be, fetches what is new from airframes.io if the copy is Refresh old, and asks the ADS-B sources where
// the aircraft are (all of them every AdsbEvery; those not yet asked about at once). The network is used without the lock held, and what
// each page brings is filed as it arrives, so a reader sees the first of it while the rest is on the way.
func (t *Tracker) bringUpToDate(ctx context.Context) error {
	now := t.now()
	if err := t.learnStation(ctx, now); err != nil {
		return err
	}
	t.mu.Lock()
	due := now.Sub(t.fetchedAt) >= t.refresh() || now.Before(t.fetchedAt)
	t.mu.Unlock()
	if due {
		t.fetch(ctx, now)
	}
	if t.ADSB != nil {
		t.placeByAdsb(ctx, now)
	}
	return nil
}

// position is the newer of the two positions we may have, or nil when there is none or the newest is older than we keep anything.
func (tr *track) position(now time.Time) *Position {
	best := tr.msgP
	if tr.adsb != nil && (best == nil || tr.adsb.T.After(best.T)) {
		best = tr.adsb
	}
	if best == nil || now.Sub(best.T) > Keep {
		return nil
	}
	p := *best
	return &p
}

// trail is the aircraft's positions since cut (all, with a zero time), from messages and ADS-B together, oldest first.
func (tr *track) trail(cut time.Time) []Position {
	var out []Position
	for _, set := range [][]Position{tr.msgPts, tr.adsbPts} {
		for _, p := range set {
			if !p.T.Before(cut) {
				out = append(out, p)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T.Before(out[j].T) })
	return out
}

// Heard returns the messages the station delivered for one aircraft, oldest first.
func (t *Tracker) Heard(hex string) []Msg {
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.air[strings.ToUpper(hex)]
	if tr == nil {
		return nil
	}
	return append([]Msg(nil), tr.msgs...)
}

// History is an aircraft's messages from every station (what airframes.io holds for the last day, up to a page of them), decoded,
// oldest first. It is one request, made when someone asks to see more than this station heard.
func (t *Tracker) History(ctx context.Context, hex string) ([]Msg, error) {
	hex = strings.ToUpper(hex)
	if !hexRe.MatchString(hex) {
		return nil, fmt.Errorf("%q is not an aircraft address", hex)
	}
	now := t.now()
	raws, err := t.Source.Messages(ctx, hex, now.Add(-24*time.Hour), now.Add(time.Minute))
	if err != nil {
		return nil, err
	}
	var out []Msg
	for _, raw := range raws {
		if m, ok := t.decode(hex, raw); ok {
			out = append(out, Msg{Message: m, Level: raw.Level})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T.Before(out[j].T) })
	return out, nil
}

func (t *Tracker) decode(hex string, raw airframes.Message) (store.Message, bool) {
	if t.Decode == nil {
		return store.Message{}, false
	}
	m, ok := t.Decode(hex, raw)
	if ok {
		m.Decoded = routeFields(m.Kind, m.Decoded) // not the whole decode tree: large, and not shown
	}
	return m, ok
}

// routeFields keeps, of a message's decode, the fields of one that carries a route (a plan, a clearance, a request for winds, a route sent to the aircraft,
// a predicted route), which are small and are what draws it; every other message keeps nothing.
func routeFields(kind, decoded string) string {
	switch kind {
	case "flight_plan", "fms_position", "oceanic_clearance", "departure_clearance", "wind_forecast", "route_uplink", "route_profile":
	default:
		return ""
	}
	var d struct {
		Fields json.RawMessage `json:"fields"`
	}
	if json.Unmarshal([]byte(decoded), &d) != nil || len(d.Fields) == 0 {
		return ""
	}
	b, _ := json.Marshal(d)
	return string(b)
}

// learnStation finds the station's number and where it is, once (and again a few minutes after a failure).
func (t *Tracker) learnStation(ctx context.Context, now time.Time) error {
	t.mu.Lock()
	if t.station.ID != 0 && (t.station.Lat != nil || now.Sub(t.stationAt) < 10*time.Minute) {
		t.mu.Unlock()
		return nil
	}
	t.stationAt = now
	known := t.station.ID != 0
	t.mu.Unlock()
	var info *airframes.StationInfo
	var err error
	switch {
	case t.ID != 0:
		info, err = t.Source.StationByID(ctx, t.ID)
	case t.Ident != "":
		info, err = t.Source.StationByIdent(ctx, t.Ident)
	default:
		return errors.New("no station is set: put airframes.station.ident or airframes.station.id in the config")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err != nil {
		if known {
			return nil // we have its number, which is what matters: only its position is missing
		}
		if t.ID != 0 { // the number was given: go on with it, and without a place until it can be fetched
			t.station = Station{Ident: t.Ident, ID: t.ID}
			return nil
		}
		return err
	}
	t.station = Station{Ident: info.Ident, ID: info.ID, Lat: info.Latitude, Lon: info.Longitude, Airport: string(info.NearestAirport)}
	if t.station.Ident == "" {
		t.station.Ident = t.Ident
	}
	return nil
}

// fetch reads what the station delivered since the last time, newest page first, and files each message under its aircraft as each page
// arrives (the pages go back in time, so an aircraft's older messages are put in their place).
func (t *Tracker) fetch(ctx context.Context, now time.Time) {
	t.mu.Lock()
	t.fetchedAt = now
	since := now.Add(-Keep)
	if !t.newest.IsZero() && t.newest.After(since) {
		since = t.newest.Add(-time.Minute) // a little back: a message can reach airframes.io after a newer one
	}
	if t.seen == nil {
		t.seen, t.air = map[int64]bool{}, map[string]*track{}
	}
	t.lastErr = ""
	id := t.station.ID
	t.mu.Unlock()
	var beforeID int64
	for page := 1; page <= MaxPages; page++ {
		t.setStatus(fmt.Sprintf("fetching what the station heard (page %d)", page))
		batch, err := t.Source.StationMessages(ctx, id, since, beforeID)
		t.mu.Lock()
		if err != nil {
			t.lastErr = "airframes.io: " + err.Error()
			t.mu.Unlock()
			break
		}
		oldest := int64(0)
		var fresh []airframes.Message
		for _, m := range batch {
			if oldest == 0 || m.ID < oldest {
				oldest = m.ID
			}
			if !t.seen[m.ID] {
				fresh = append(fresh, m)
			}
		}
		sort.Slice(fresh, func(i, j int) bool { return fresh[i].Timestamp.Before(fresh[j].Timestamp) }) // oldest first
		for _, raw := range fresh {
			t.seen[raw.ID] = true
			hex := strings.ToUpper(string(raw.Airframe.ICAO))
			if !hexRe.MatchString(hex) {
				continue
			}
			m, ok := t.decode(hex, raw)
			if !ok {
				continue
			}
			if raw.Timestamp.After(t.newest) {
				t.newest = raw.Timestamp
			}
			t.file(hex, raw, m)
		}
		t.mu.Unlock()
		if len(batch) < airframes.PageSize || oldest == 0 || oldest == beforeID {
			break
		}
		beforeID = oldest
	}
	t.mu.Lock()
	t.prune(now)
	t.mu.Unlock()
}

func (t *Tracker) setStatus(s string) {
	t.mu.Lock()
	t.status = s
	t.mu.Unlock()
}

// file adds a message to its aircraft.
func (t *Tracker) file(hex string, raw airframes.Message, m store.Message) {
	tr := t.air[hex]
	if tr == nil {
		tr = &track{a: Aircraft{Hex: hex, First: m.T}}
		t.air[hex] = tr
	}
	tr.msgs = append(tr.msgs, Msg{Message: m, Level: raw.Level})
	if n := len(tr.msgs); n > 1 && tr.msgs[n-1].T.Before(tr.msgs[n-2].T) { // from an older page
		sort.SliceStable(tr.msgs, func(i, j int) bool { return tr.msgs[i].T.Before(tr.msgs[j].T) })
	}
	if len(tr.msgs) > PerAircraft {
		tr.msgs = tr.msgs[len(tr.msgs)-PerAircraft:]
	}
	tr.a.Messages = len(tr.msgs) // (prune counts again when it drops the old)
	if m.T.After(tr.a.Last) {
		tr.a.Last, tr.a.Kind, tr.a.Summary = m.T, m.Kind, m.Summary
	}
	if m.T.Before(tr.a.First) {
		tr.a.First = m.T
	}
	if tail := firstNonEmpty(m.Tail, string(raw.Airframe.Tail), string(raw.Tail)); tail != "" {
		tr.a.Tail = strings.ToUpper(tail)
	}
	if f := firstNonEmpty(m.Flight, m.Callsign, string(raw.FlightNumber), string(raw.Flight.Flight)); f != "" {
		tr.a.Flight = strings.ToUpper(f)
	}
	if m.Lat != nil && m.Lon != nil && m.Suspect == "" { // an impossible position is on the map as a dot, but is not where the aircraft is, nor on its track
		at := m.T
		if m.PosT != nil {
			at = *m.PosT
		}
		if tr.msgP == nil || at.After(tr.msgP.T) {
			p := &Position{Lat: *m.Lat, Lon: *m.Lon, AltFt: m.AltFt, T: at, Source: "message", Track: m.Trk, GS: m.GS, Held: m.T}
			tr.msgP = p
		}
		if n := len(tr.msgPts); n == 0 || tr.msgPts[n-1].Lat != *m.Lat || tr.msgPts[n-1].Lon != *m.Lon || !tr.msgPts[n-1].T.Equal(at) {
			tr.msgPts = append(tr.msgPts, Position{Lat: *m.Lat, Lon: *m.Lon, AltFt: m.AltFt, T: at, Source: "message", Track: m.Trk, GS: m.GS, Held: m.T})
			sort.SliceStable(tr.msgPts, func(i, j int) bool { return tr.msgPts[i].T.Before(tr.msgPts[j].T) })
		}
	}
}

// prune drops what is older than Keep, and the aircraft left with nothing.
func (t *Tracker) prune(now time.Time) {
	cut := now.Add(-Keep)
	for hex, tr := range t.air {
		i := 0
		for i < len(tr.msgs) && tr.msgs[i].T.Before(cut) {
			i++
		}
		tr.msgs = tr.msgs[i:]
		tr.msgPts, tr.adsbPts = heldSince(tr.msgPts, cut), since(tr.adsbPts, cut)
		if len(tr.msgs) == 0 {
			delete(t.air, hex)
			continue
		}
		tr.a.Messages = len(tr.msgs)
		tr.a.First = tr.msgs[0].T
	}
	if len(t.seen) > 20000 { // the ids of messages long gone
		keep := map[int64]bool{}
		for _, tr := range t.air {
			for _, m := range tr.msgs {
				keep[m.ID] = true
			}
		}
		t.seen = keep
	}
}

// since is the positions at or after cut (they are in time order).
func since(ps []Position, cut time.Time) []Position {
	i := 0
	for i < len(ps) && ps[i].T.Before(cut) {
		i++
	}
	return ps[i:]
}

// heldSince is the message positions whose messages arrived at or after cut (the positions are in the order of the times they were for, which
// is not that of their arrival).
func heldSince(ps []Position, cut time.Time) []Position {
	var out []Position
	for _, p := range ps {
		if !p.Held.Before(cut) {
			out = append(out, p)
		}
	}
	return out
}

// placeByAdsb asks the ADS-B sources where the heard aircraft are, a few at a time: all of them every AdsbEvery, and in between those that
// have not been asked about yet (the aircraft the last fetch brought).
func (t *Tracker) placeByAdsb(ctx context.Context, now time.Time) {
	t.mu.Lock()
	all := now.Sub(t.adsbAt) >= AdsbEvery || now.Before(t.adsbAt)
	hexes := make([]string, 0, len(t.air))
	for hex, tr := range t.air {
		if all || !tr.asked {
			hexes = append(hexes, hex)
		}
	}
	if all && len(hexes) > 0 {
		t.adsbAt = now
	}
	t.mu.Unlock()
	sort.Strings(hexes)
	for len(hexes) > 0 {
		n := min(adsb.MaxHexes, len(hexes))
		batch := hexes[:n]
		hexes = hexes[n:]
		t.setStatus(fmt.Sprintf("asking where %d aircraft are", len(batch)+len(hexes)))
		ac, err := t.ADSB.Hexes(ctx, batch)
		t.mu.Lock()
		for _, hex := range batch {
			if tr := t.air[hex]; tr != nil {
				tr.asked = true // asked, whatever the answer: a failing source is not asked again at every poll
			}
		}
		if err != nil {
			t.lastErr = "ADS-B: " + err.Error()
			t.mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			continue
		}
		for _, a := range ac {
			t.placeOne(a, now)
		}
		t.mu.Unlock()
	}
}

// placeOne files what an ADS-B source gave for one aircraft. The caller holds t.mu.
func (t *Tracker) placeOne(a adsb.Aircraft, now time.Time) {
	tr := t.air[strings.ToUpper(a.Hex)]
	if tr == nil {
		return
	}
	if a.Type != "" {
		tr.a.Type = a.Type
	}
	if c := a.Callsign(); c != "" {
		tr.a.Callsign = c
	}
	if !a.HasPosition(positionMaxAge) {
		return
	}
	seen := time.Duration(0)
	if a.SeenPos != nil {
		seen = time.Duration(*a.SeenPos * float64(time.Second))
	}
	tr.adsb = &Position{Lat: *a.Lat, Lon: *a.Lon, T: now.Add(-seen), Source: a.Source, Track: a.Track, GS: a.GS}
	if a.AltBaro.Feet != nil && !a.AltBaro.OnGround {
		alt := *a.AltBaro.Feet
		tr.adsb.AltFt = &alt
	}
	if n := len(tr.adsbPts); n == 0 || tr.adsbPts[n-1].Lat != *a.Lat || tr.adsbPts[n-1].Lon != *a.Lon {
		tr.adsbPts = append(tr.adsbPts, *tr.adsb) // only a new place: an aircraft on the ground would add one a minute
	}
	if tr.a.Tail == "" && a.Reg != "" {
		tr.a.Tail = strings.ToUpper(a.Reg)
	}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}
