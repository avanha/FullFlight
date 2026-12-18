package heard

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/avanha/fullflight/internal/adsb"
	"github.com/avanha/fullflight/internal/airframes"
	"github.com/avanha/fullflight/internal/store"
)

var t0 = time.Date(2026, 11, 26, 16, 0, 0, 0, time.UTC)

// fakeAF serves a station's messages the way airframes.io does: newest first, a page at a time, from before_id.
type fakeAF struct {
	msgs    []airframes.Message
	calls   []string
	err     error
	byIdent int
	byID    int
	lat     *float64
	history []airframes.Message
	gate    chan struct{} // when set, a page after the first waits for it
}

func (f *fakeAF) StationMessages(_ context.Context, id int64, since time.Time, beforeID int64) ([]airframes.Message, error) {
	if f.gate != nil && beforeID != 0 {
		<-f.gate
	}
	f.calls = append(f.calls, fmt.Sprintf("station=%d since=%s before=%d", id, since.Format("15:04:05"), beforeID))
	if f.err != nil {
		return nil, f.err
	}
	var out []airframes.Message
	for _, m := range f.msgs {
		if !m.Timestamp.Before(since) && (beforeID == 0 || m.ID < beforeID) {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if len(out) > airframes.PageSize {
		out = out[:airframes.PageSize]
	}
	return out, nil
}

func (f *fakeAF) StationByIdent(_ context.Context, ident string) (*airframes.StationInfo, error) {
	f.byIdent++
	if ident != "OV-KEIK-VDL" {
		return nil, errors.New("airframes.io does not know the station " + ident)
	}
	return &airframes.StationInfo{ID: 237407385, Ident: ident, Latitude: f.lat, NearestAirport: "KEIK"}, nil
}

func (f *fakeAF) StationByID(_ context.Context, id int64) (*airframes.StationInfo, error) {
	f.byID++
	return &airframes.StationInfo{ID: id, Ident: "OV-KEIK-VDL", Latitude: f.lat}, nil
}

func (f *fakeAF) Messages(_ context.Context, hex string, since, until time.Time) ([]airframes.Message, error) {
	return f.history, nil
}

type fakeADSB struct {
	calls [][]string
	ac    map[string]adsb.Aircraft
	err   error
}

func (f *fakeADSB) Hexes(_ context.Context, hexes []string) ([]adsb.Aircraft, error) {
	f.calls = append(f.calls, hexes)
	if f.err != nil {
		return nil, f.err
	}
	var out []adsb.Aircraft
	for _, h := range hexes {
		if a, ok := f.ac[h]; ok {
			out = append(out, a)
		}
	}
	return out, nil
}

var nextID int64 = 8236970000

// msg is a message from the station: the aircraft's address is the airframe's.
func msg(hex string, at time.Time) airframes.Message {
	nextID++
	m := airframes.Message{ID: nextID, Timestamp: at, Text: airframes.FlexString("text " + hex)}
	m.Airframe.ICAO, m.Airframe.Tail = airframes.FlexString(hex), "N621DN"
	m.Station.ID, m.Station.Ident = 237407385, "OV-KEIK-VDL"
	return m
}

// decode is a stand-in for our own decode: it files the message under the aircraft and reads a position out of the text "pos lat lon".
func decode(hex string, raw airframes.Message) (store.Message, bool) {
	m := store.Message{ID: raw.ID, Hex: hex, T: raw.Timestamp, Text: string(raw.Text), Kind: "ops_report", Summary: "report", Decoded: "{big}"}
	var lat, lon float64
	if n, _ := fmt.Sscanf(string(raw.Text), "pos %f %f", &lat, &lon); n == 2 {
		m.Lat, m.Lon = &lat, &lon
	}
	return m, true
}

func newTracker(af *fakeAF, ax *fakeADSB, now *time.Time) *Tracker {
	t := &Tracker{Source: af, Ident: "OV-KEIK-VDL", Now: func() time.Time { return *now }, Decode: decode}
	if ax != nil {
		t.ADSB = ax
	}
	return t
}

func TestWhatTheStationHeardIsListedByAircraftNewestFirst(t *testing.T) {
	now := t0
	af := &fakeAF{}
	af.msgs = append(af.msgs,
		msg("A81A4C", t0.Add(-20*time.Minute)), msg("A6ED3B", t0.Add(-12*time.Minute)), msg("A81A4C", t0.Add(-3*time.Minute)),
		msg("AD1927", t0.Add(-1*time.Minute)), msg("A81A4C", t0.Add(-40*time.Minute))) // the last is outside what is kept
	tr := newTracker(af, nil, &now)

	snap, err := tr.Snapshot(context.Background(), 30)
	if err != nil || snap.Error != "" {
		t.Fatalf("%v %q", err, snap.Error)
	}
	var got []string
	for _, a := range snap.Aircraft {
		got = append(got, fmt.Sprintf("%s:%d", a.Hex, a.Messages))
	}
	if strings.Join(got, " ") != "AD1927:1 A81A4C:2 A6ED3B:1" {
		t.Errorf("aircraft %v", got)
	}
	if a := snap.Aircraft[1]; a.Tail != "N621DN" || a.First != t0.Add(-20*time.Minute) || a.Last != t0.Add(-3*time.Minute) || a.Kind != "ops_report" {
		t.Errorf("A81A4C: %+v", a)
	}
	if snap.Station.ID != 237407385 || snap.Station.Ident != "OV-KEIK-VDL" || snap.Station.Airport != "KEIK" {
		t.Errorf("station %+v", snap.Station)
	}
	// the window narrows the list without asking for anything more
	n := len(af.calls)
	for minutes, want := range map[int]int{5: 2, 10: 2, 15: 3, 30: 3} {
		s, _ := tr.Snapshot(context.Background(), minutes)
		if len(s.Aircraft) != want || s.Minutes != minutes {
			t.Errorf("%d minutes: %d aircraft, want %d", minutes, len(s.Aircraft), want)
		}
	}
	if len(af.calls) != n {
		t.Errorf("changing the window asked airframes.io again: %v", af.calls[n:])
	}
	if s, _ := tr.Snapshot(context.Background(), 0); s.Minutes != 30 {
		t.Errorf("no window means the longest: %d", s.Minutes)
	}
}

// The first look goes back as far as is kept, a page at a time; later ones ask only for what is new, no more often than Refresh, and a
// message seen twice is counted once.
func TestFetchPagesBackThenAsksOnlyForWhatIsNew(t *testing.T) {
	now := t0
	af := &fakeAF{}
	for i := 0; i < 230; i++ {
		af.msgs = append(af.msgs, msg(fmt.Sprintf("A%05X", i%7), t0.Add(-time.Duration(230-i)*5*time.Second)))
	}
	tr := newTracker(af, nil, &now)
	snap, _ := tr.Snapshot(context.Background(), 30)
	total := 0
	for _, a := range snap.Aircraft {
		total += a.Messages
	}
	if total != 230 || len(af.calls) != 3 {
		t.Fatalf("%d messages in %d requests: %v", total, len(af.calls), af.calls)
	}
	if !strings.Contains(af.calls[0], "before=0") || strings.Contains(af.calls[1], "before=0") {
		t.Errorf("paging: %v", af.calls)
	}

	af.calls = nil
	now = now.Add(10 * time.Second)
	tr.Snapshot(context.Background(), 30)
	if len(af.calls) != 0 {
		t.Errorf("asked again within the refresh time: %v", af.calls)
	}
	af.msgs = append(af.msgs, msg("A00001", now.Add(-2*time.Second)))
	now = now.Add(30 * time.Second)
	snap, _ = tr.Snapshot(context.Background(), 30)
	if len(af.calls) != 1 || !strings.Contains(af.calls[0], "since=15:58:55") { // a minute before the newest message
		t.Errorf("the next ask: %v", af.calls)
	}
	total = 0
	for _, a := range snap.Aircraft {
		total += a.Messages
	}
	if total != 231 {
		t.Errorf("%d messages after the second look, want 231 (the overlap must not count twice)", total)
	}
}

func TestMessagesLeaveWhenTheyAreOlderThanIsKept(t *testing.T) {
	now := t0
	af := &fakeAF{msgs: []airframes.Message{msg("A81A4C", t0.Add(-25*time.Minute))}}
	tr := newTracker(af, nil, &now)
	if s, _ := tr.Snapshot(context.Background(), 30); len(s.Aircraft) != 1 {
		t.Fatal("not heard")
	}
	now = now.Add(10 * time.Minute)
	if s, _ := tr.Snapshot(context.Background(), 30); len(s.Aircraft) != 0 || len(tr.Heard("A81A4C")) != 0 {
		t.Errorf("still held after %v: %+v", Keep, s.Aircraft)
	}
}

func TestAPositionFromAMessageOrFromAdsb(t *testing.T) {
	now := t0
	af := &fakeAF{}
	m1 := msg("A81A4C", t0.Add(-8*time.Minute))
	m1.Text = "pos 40.0 -105.0"
	m2 := msg("A6ED3B", t0.Add(-2*time.Minute))
	m3 := msg("AD1927", t0.Add(-1*time.Minute))
	m3.Text = "pos 39.0 -104.0"
	af.msgs = []airframes.Message{m1, m2, m3}
	seen, alt := 3.0, 31000.0
	lat, lon := 39.5, -104.5
	ax := &fakeADSB{ac: map[string]adsb.Aircraft{
		"A6ED3B": {Hex: "A6ED3B", Lat: &lat, Lon: &lon, AltBaro: adsb.AltBaro{Feet: &alt}, SeenPos: &seen, Type: "B738", Flight: "DAL912  ", Source: "adsb.lol"},
		"AD1927": {Hex: "AD1927", Lat: &lat, Lon: &lon, SeenPos: &seen, Source: "adsb.fi"}, // newer than the message's
	}}
	tr := newTracker(af, ax, &now)
	snap, _ := tr.Snapshot(context.Background(), 15)
	by := map[string]Aircraft{}
	for _, a := range snap.Aircraft {
		by[a.Hex] = a
	}
	if p := by["A81A4C"].Pos; p == nil || p.Source != "message" || p.Lat != 40.0 || p.Lon != -105.0 {
		t.Errorf("a message's position: %+v", p)
	}
	if p := by["A6ED3B"].Pos; p == nil || p.Source != "adsb.lol" || p.Lat != 39.5 || p.AltFt == nil || *p.AltFt != 31000 || !p.T.Equal(t0.Add(-3*time.Second)) {
		t.Errorf("an ADS-B position: %+v", p)
	}
	if by["A6ED3B"].Callsign != "DAL912" {
		t.Errorf("the callsign ADS-B gives: %q", by["A6ED3B"].Callsign)
	}
	if by["A6ED3B"].Type != "B738" {
		t.Errorf("type %q", by["A6ED3B"].Type)
	}
	if p := by["AD1927"].Pos; p == nil || p.Source != "adsb.fi" {
		t.Errorf("the newer of the two: %+v", p)
	}
	// an aircraft with no position anywhere is listed, unplaced
	af.msgs = append(af.msgs, msg("ABCDEF", t0.Add(-1*time.Second)))
	now = now.Add(time.Minute)
	snap, _ = tr.Snapshot(context.Background(), 15)
	for _, a := range snap.Aircraft {
		if a.Hex == "ABCDEF" && a.Pos != nil {
			t.Errorf("a position from nowhere: %+v", a.Pos)
		}
	}
}

// ADS-B is asked in lists of MaxHexes, and no more often than AdsbEvery; a failure is reported and does not lose the rest.
func TestAdsbIsAskedInBatchesAndNotOften(t *testing.T) {
	now := t0
	af := &fakeAF{}
	for i := 0; i < 60; i++ {
		af.msgs = append(af.msgs, msg(fmt.Sprintf("A%05X", i), t0.Add(-time.Minute)))
	}
	ax := &fakeADSB{}
	tr := newTracker(af, ax, &now)
	tr.Snapshot(context.Background(), 15)
	if len(ax.calls) != 3 || len(ax.calls[0]) != adsb.MaxHexes || len(ax.calls[2]) != 10 {
		t.Fatalf("batches: %d", len(ax.calls))
	}
	now = now.Add(35 * time.Second) // airframes.io again, ADS-B not yet
	tr.Snapshot(context.Background(), 15)
	if len(ax.calls) != 3 {
		t.Errorf("ADS-B asked again after 35s: %d calls", len(ax.calls))
	}
	now = now.Add(30 * time.Second)
	ax.err = errors.New("all sources failed")
	snap, err := tr.Snapshot(context.Background(), 15)
	if err != nil || len(ax.calls) != 6 || !strings.Contains(snap.Error, "ADS-B") || len(snap.Aircraft) != 60 {
		t.Errorf("a failing ADS-B: %v %d calls %q %d aircraft", err, len(ax.calls), snap.Error, len(snap.Aircraft))
	}
}

func TestAirframesFailureLeavesWhatWeHold(t *testing.T) {
	now := t0
	af := &fakeAF{msgs: []airframes.Message{msg("A81A4C", t0.Add(-time.Minute))}}
	tr := newTracker(af, nil, &now)
	tr.Snapshot(context.Background(), 15)
	af.err = errors.New("HTTP 502")
	now = now.Add(time.Minute)
	snap, err := tr.Snapshot(context.Background(), 15)
	if err != nil || len(snap.Aircraft) != 1 || !strings.Contains(snap.Error, "HTTP 502") {
		t.Errorf("%v %+v %q", err, snap.Aircraft, snap.Error)
	}
	af.err = nil
	now = now.Add(time.Minute)
	if snap, _ = tr.Snapshot(context.Background(), 15); snap.Error != "" {
		t.Errorf("the error is not forgotten: %q", snap.Error)
	}
}

func TestTheStationIsFoundByNameOnceOrByNumber(t *testing.T) {
	now := t0
	af := &fakeAF{}
	tr := newTracker(af, nil, &now)
	for i := 0; i < 3; i++ {
		now = now.Add(time.Minute)
		if _, err := tr.Snapshot(context.Background(), 15); err != nil {
			t.Fatal(err)
		}
	}
	if af.byIdent != 1 || !strings.Contains(af.calls[0], "station=237407385") {
		t.Errorf("looked up %d times; %v", af.byIdent, af.calls)
	}
	// by number: its position is fetched, and a failure to fetch it does not stop the page
	lat := 39.97
	af2 := &fakeAF{lat: &lat}
	tr2 := &Tracker{Source: af2, ID: 237407385, Ident: "OV-KEIK-VDL", Now: func() time.Time { return now }, Decode: decode}
	s, err := tr2.Snapshot(context.Background(), 15)
	if err != nil || s.Station.Lat == nil || *s.Station.Lat != 39.97 || af2.byID != 1 || af2.byIdent != 0 {
		t.Errorf("%v %+v", err, s.Station)
	}
	// unknown, or none named
	tr3 := &Tracker{Source: &fakeAF{}, Ident: "NO-SUCH", Now: func() time.Time { return now }, Decode: decode}
	if _, err := tr3.Snapshot(context.Background(), 15); err == nil || !strings.Contains(err.Error(), "does not know") {
		t.Errorf("unknown: %v", err)
	}
	if _, err := (&Tracker{Source: &fakeAF{}, Now: func() time.Time { return now }}).Snapshot(context.Background(), 15); err == nil {
		t.Error("no station named")
	}
}

func TestMessagesOfOneAircraftAreKeptOldestFirstWithoutTheBigDecode(t *testing.T) {
	now := t0
	af := &fakeAF{}
	for i := 0; i < PerAircraft+20; i++ {
		af.msgs = append(af.msgs, msg("A81A4C", t0.Add(-time.Duration(PerAircraft+30-i)*time.Second)))
	}
	af.msgs = append(af.msgs, msg("A6ED3B", t0))
	tr := newTracker(af, nil, &now)
	tr.Snapshot(context.Background(), 15)
	ms := tr.Heard("a81a4c")
	if len(ms) != PerAircraft || !ms[0].T.Before(ms[len(ms)-1].T) || ms[0].Decoded != "" {
		t.Errorf("%d messages, first %v, decode kept %q", len(ms), ms[0].T, ms[0].Decoded)
	}
	if tr.Heard("000000") != nil {
		t.Error("an aircraft never heard")
	}
}

func TestHistoryIsWhatAirframesHoldsForTheAircraft(t *testing.T) {
	now := t0
	af := &fakeAF{history: []airframes.Message{msg("A81A4C", t0.Add(-time.Hour)), msg("A81A4C", t0.Add(-3*time.Hour)), msg("A81A4C", t0.Add(-2*time.Hour))}}
	lvl := -30.0
	af.history[0].Level = &lvl
	tr := newTracker(af, nil, &now)
	h, err := tr.History(context.Background(), "a81a4c")
	if err != nil || len(h) != 3 || !h[0].T.Before(h[2].T) {
		t.Fatalf("%v %v", err, h)
	}
	if h[2].Level == nil || *h[2].Level != -30 {
		t.Errorf("level %v", h[2].Level)
	}
	if _, err := tr.History(context.Background(), "nothex"); err == nil {
		t.Error("a bad address")
	}
}

// The last position the station heard is kept apart from where the aircraft is now, and the points between them make its track: those
// in messages, and the ADS-B ones, one for each place the aircraft was seen at when asked.
func TestTheTrailIsTheMessagePositionsAndTheAdsbOnesAndTheLastHeardIsKept(t *testing.T) {
	now := t0
	af := &fakeAF{}
	m1 := msg("A81A4C", t0.Add(-9*time.Minute))
	m1.Text = "pos 40.0 -105.5"
	m2 := msg("A81A4C", t0.Add(-6*time.Minute))
	m2.Text = "pos 40.0 -105.2"
	m3 := msg("AD1927", t0.Add(-8*time.Minute))
	m3.Text = "pos 39.0 -104.0"
	af.msgs = []airframes.Message{m1, m2, m3}
	ax := &fakeADSB{ac: map[string]adsb.Aircraft{}}
	seen := 2.0
	place := func(hex string, lat, lon float64) {
		la, lo := lat, lon
		ax.ac[hex] = adsb.Aircraft{Hex: hex, Lat: &la, Lon: &lo, SeenPos: &seen, Source: "adsb.lol"}
	}
	tr := newTracker(af, ax, &now)
	by := func(min int) map[string]Aircraft {
		snap, err := tr.Snapshot(context.Background(), min)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]Aircraft{}
		for _, a := range snap.Aircraft {
			out[a.Hex] = a
		}
		return out
	}
	a := by(15)["A81A4C"]
	if a.MsgPos == nil || a.MsgPos.Lon != -105.2 || len(a.Trail) != 2 || a.Pos == nil || a.Pos.Source != "message" {
		t.Fatalf("two message positions: last %+v, trail %+v, now %+v", a.MsgPos, a.Trail, a.Pos)
	}
	place("A81A4C", 40.05, -105.0)
	now = now.Add(time.Minute)
	a = by(15)["A81A4C"]
	if a.Pos == nil || a.Pos.Source != "adsb.lol" || a.MsgPos == nil || a.MsgPos.Lon != -105.2 || len(a.Trail) != 3 || a.Trail[2].Lon != -105.0 {
		t.Fatalf("ADS-B after the messages: last heard %+v, trail %+v, now %+v", a.MsgPos, a.Trail, a.Pos)
	}
	for i := 1; i < len(a.Trail); i++ {
		if a.Trail[i].T.Before(a.Trail[i-1].T) {
			t.Errorf("the trail is not in time order: %+v", a.Trail)
		}
	}
	// asked again with the aircraft in the same place: no new point; moved: one more
	now = now.Add(time.Minute)
	if a = by(15)["A81A4C"]; len(a.Trail) != 3 {
		t.Errorf("a point for an aircraft that had not moved: %d", len(a.Trail))
	}
	place("A81A4C", 40.1, -104.8)
	now = now.Add(time.Minute)
	if a = by(15)["A81A4C"]; len(a.Trail) != 4 || a.Pos.Lon != -104.8 {
		t.Errorf("a moved aircraft: %+v", a.Trail)
	}
	// the window decides which aircraft are listed, not how much of one's track: every dot drawn has its line (a ten minute window still has the
	// older message position, which a trail cut at the window would have left a dot with no line to the next)
	if a = by(10)["A81A4C"]; len(a.Trail) != 4 || a.MsgPos == nil {
		t.Errorf("ten minutes: %d trail points, last heard %+v", len(a.Trail), a.MsgPos)
	}
	// one message position and no ADS-B: a trail of one, and nothing more
	if o := by(15)["AD1927"]; len(o.Trail) != 1 || o.MsgPos == nil || o.Pos == nil {
		t.Errorf("one position: %+v", o)
	}
	// and an aircraft that is no longer in the window leaves nothing behind
	now = now.Add(31 * time.Minute)
	if got := by(30); len(got) != 0 {
		t.Errorf("%d aircraft after the half hour", len(got))
	}
	for _, x := range tr.air {
		t.Errorf("kept %s", x.a.Hex)
	}
}

// A position the decoder marked impossible is not where the aircraft is, and is not on its track.
func TestASuspectPositionIsNotOnTheTrail(t *testing.T) {
	now := t0
	af := &fakeAF{}
	good := msg("A81A4C", t0.Add(-4*time.Minute))
	good.Text = "pos 40.0 -105.0"
	bad := msg("A81A4C", t0.Add(-2*time.Minute))
	bad.Text = "pos 10.0 20.0"
	af.msgs = []airframes.Message{good, bad}
	tr := newTracker(af, nil, &now)
	tr.Decode = func(hex string, raw airframes.Message) (store.Message, bool) {
		m, ok := decode(hex, raw)
		if strings.Contains(m.Text, "10.0 20.0") {
			m.Suspect = "300 nm in two minutes"
		}
		return m, ok
	}
	snap, _ := tr.Snapshot(context.Background(), 15)
	a := snap.Aircraft[0]
	if a.Pos == nil || a.Pos.Lat != 40.0 || len(a.Trail) != 1 || a.MsgPos == nil || a.MsgPos.Lat != 40.0 {
		t.Errorf("now %+v, last heard %+v, trail %+v", a.Pos, a.MsgPos, a.Trail)
	}
	if got := tr.Heard("A81A4C"); len(got) != 2 || got[1].Lat == nil {
		t.Errorf("the message itself is kept, to be drawn as a grey dot: %d", len(got))
	}
}

// With Async, the page is answered at once from what is held: the first page of messages is there while the next is still on its way, the
// later (older) messages are put in their place when they arrive, and Loading says so meanwhile.
func TestAsyncSnapshotAnswersWhileTheRestIsFetched(t *testing.T) {
	now := t0
	af := &fakeAF{gate: make(chan struct{})}
	for i := 0; i < 130; i++ { // newest first by id: ids rise with time
		af.msgs = append(af.msgs, msg("A81A4C", t0.Add(-time.Duration(130-i)*10*time.Second)))
	}
	af.msgs = append(af.msgs, msg("AD1927", t0.Add(-25*time.Minute))) // on the second page
	// ids rise with time, so the older ones have the lower ids: msg() numbered them in order, the last made the highest; give it its place
	af.msgs[len(af.msgs)-1].ID = af.msgs[0].ID - 1
	ax := &fakeADSB{ac: map[string]adsb.Aircraft{}}
	tr := newTracker(af, ax, &now)
	tr.Async = true
	wait := func(cond func(Snapshot) bool) Snapshot {
		for i := 0; i < 500; i++ {
			s, err := tr.Snapshot(context.Background(), 30)
			if err != nil {
				t.Fatal(err)
			}
			if cond(s) {
				return s
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("timed out")
		return Snapshot{}
	}
	// the first look returns at once, with nothing yet and Loading
	start := time.Now()
	first, err := tr.Snapshot(context.Background(), 30)
	if err != nil || !first.Loading || time.Since(start) > time.Second {
		t.Fatalf("first answer: %v loading=%v after %v", err, first.Loading, time.Since(start))
	}
	if first.Station.Ident != "OV-KEIK-VDL" {
		t.Errorf("the station before it is found: %+v", first.Station)
	}
	// page one is in while page two is held up
	mid := wait(func(s Snapshot) bool { return len(s.Aircraft) == 1 && s.Aircraft[0].Messages > 0 })
	if !mid.Loading || !strings.Contains(mid.Status, "fetching") || len(tr.Heard("AD1927")) != 0 {
		t.Errorf("part way: loading=%v status=%q older=%d", mid.Loading, mid.Status, len(tr.Heard("AD1927")))
	}
	if len(tr.Heard("A81A4C")) == 0 {
		t.Error("the newest page is not shown while the next is fetched")
	}
	close(af.gate)
	done := wait(func(s Snapshot) bool { return !s.Loading && len(s.Aircraft) == 2 })
	if done.Status != "" {
		t.Errorf("status when done: %q", done.Status)
	}
	got := tr.Heard("A81A4C")
	if len(got) != 130 {
		t.Fatalf("%d messages", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i].T.Before(got[i-1].T) {
			t.Fatalf("messages out of order at %d: the older page was put after the newer", i)
		}
	}
	// ADS-B was asked about both once the messages were in
	if len(ax.calls) != 1 || len(ax.calls[0]) != 2 {
		t.Errorf("ADS-B calls: %v", ax.calls)
	}
}

// An unknown station is reported once the lookup has failed, not while it is under way.
func TestAsyncUnknownStationIsReported(t *testing.T) {
	now := t0
	tr := &Tracker{Source: &fakeAF{}, Ident: "NOPE", Now: func() time.Time { return now }, Decode: decode, Async: true}
	var err error
	for i := 0; i < 500; i++ {
		if _, err = tr.Snapshot(context.Background(), 15); err != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err == nil || !strings.Contains(err.Error(), "does not know") {
		t.Errorf("%v", err)
	}
}

// A report that was a long time in reaching the station (N8612K's ACMF report of 20:16, delivered at 20:28) stays on the track as long as its
// message is held: the message is listed by when it arrived, and a dot on the map must not lose its line because the report is older.
func TestALateReportStaysOnTheTrailWhileItsMessageIsHeld(t *testing.T) {
	now := t0
	af := &fakeAF{}
	late := msg("A81A4C", t0.Add(-12*time.Minute))
	late.Text = "pos 40.1 -103.5"
	next := msg("A81A4C", t0.Add(-2*time.Minute))
	next.Text = "pos 39.7 -105.4"
	af.msgs = []airframes.Message{late, next}
	tr := newTracker(af, nil, &now)
	tr.Decode = func(hex string, raw airframes.Message) (store.Message, bool) {
		m, ok := decode(hex, raw)
		if m.Lat != nil && *m.Lat == 40.1 {
			pt := m.T.Add(-25 * time.Minute) // the report was made 37 minutes before now
			m.PosT = &pt
		}
		return m, ok
	}
	get := func() Aircraft {
		s, err := tr.Snapshot(context.Background(), 30)
		if err != nil || len(s.Aircraft) != 1 {
			t.Fatalf("%v %d", err, len(s.Aircraft))
		}
		return s.Aircraft[0]
	}
	now = t0.Add(5 * time.Minute) // its time is 42 minutes ago, its message 17
	if a := get(); len(a.Trail) != 2 || a.Trail[0].Lat != 40.1 || a.Trail[1].Lat != 39.7 {
		t.Errorf("the late report is dropped while its message is held: %+v", a.Trail)
	}
	now = t0.Add(20 * time.Minute) // its message is 32 minutes old: gone, and the later one is still there
	af.msgs = nil
	if a := get(); len(a.Trail) != 1 || a.Trail[0].Lat != 39.7 {
		t.Errorf("after its message has gone: %+v", a.Trail)
	}
}

// What is kept of a message's decode is the fields of one that carries a route, which is what draws it; nothing for any other.
func TestRouteFieldsAreKept(t *testing.T) {
	big := `{"fields":{"pwi":{"what":"request"}},"tree":{"huge":true}}`
	if got := routeFields("wind_forecast", big); got != `{"fields":{"pwi":{"what":"request"}}}` {
		t.Errorf("a wind request: %s", got)
	}
	if got := routeFields("ops_report", big); got != "" {
		t.Errorf("another kind: %s", got)
	}
	if got := routeFields("flight_plan", `{"tree":null}`); got != "" {
		t.Errorf("no fields: %s", got)
	}
}
