package store

import (
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"
)

// MaxNoteBytes bounds one note. Enough for a paragraph or three.
const MaxNoteBytes = 4000

var (
	ErrNoNote    = errors.New("no such note")
	ErrEmptyNote = errors.New("a note cannot be empty")
	ErrLongNote  = errors.New("note is too long")
)

// Note is something you wrote about an airframe, e.g. "The plane Yen took from SEA to HKG on 2026-10-27".
type Note struct {
	ID      int64
	Hex     string
	Text    string
	Created time.Time
	Updated time.Time
}

func cleanNote(text string) (string, error) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return "", ErrEmptyNote
	case len(text) > MaxNoteBytes:
		return "", ErrLongNote
	}
	return text, nil
}

// AddNote adds a note to an airframe. An airframe with a note is never purged.
func (s *Store) AddNote(hexAddr, text string, now time.Time) (Note, error) {
	text, err := cleanNote(text)
	if err != nil {
		return Note{}, err
	}
	res, err := s.db.Exec(`INSERT INTO airframe_note (hex, note, created, updated) VALUES (?,?,?,?)`, hexAddr, text, ts(now), ts(now))
	if err != nil {
		return Note{}, err
	}
	id, _ := res.LastInsertId()
	return Note{ID: id, Hex: hexAddr, Text: text, Created: now.UTC().Truncate(time.Second), Updated: now.UTC().Truncate(time.Second)}, nil
}

// UpdateNote rewrites a note of the given airframe. A note of another airframe is ErrNoNote.
func (s *Store) UpdateNote(hexAddr string, id int64, text string, now time.Time) (Note, error) {
	text, err := cleanNote(text)
	if err != nil {
		return Note{}, err
	}
	res, err := s.db.Exec(`UPDATE airframe_note SET note=?, updated=? WHERE id=? AND hex=?`, text, ts(now), id, hexAddr)
	if err != nil {
		return Note{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Note{}, ErrNoNote
	}
	return s.note(hexAddr, id)
}

// DeleteNote removes a note. Removing an airframe's last note makes it purgeable again.
func (s *Store) DeleteNote(hexAddr string, id int64) error {
	res, err := s.db.Exec(`DELETE FROM airframe_note WHERE id=? AND hex=?`, id, hexAddr)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoNote
	}
	return nil
}

func (s *Store) note(hexAddr string, id int64) (Note, error) {
	rows, err := s.db.Query(`SELECT id, hex, note, created, updated FROM airframe_note WHERE id=? AND hex=?`, id, hexAddr)
	if err != nil {
		return Note{}, err
	}
	notes, err := scanNotes(rows)
	if err != nil {
		return Note{}, err
	}
	if len(notes) == 0 {
		return Note{}, ErrNoNote
	}
	return notes[0], nil
}

// Notes returns an airframe's notes, newest first.
func (s *Store) Notes(hexAddr string) ([]Note, error) {
	rows, err := s.db.Query(`SELECT id, hex, note, created, updated FROM airframe_note WHERE hex=? ORDER BY created DESC, id DESC`, hexAddr)
	if err != nil {
		return nil, err
	}
	return scanNotes(rows)
}

func scanNotes(rows *sql.Rows) ([]Note, error) {
	defer rows.Close()
	var out []Note
	for rows.Next() {
		var n Note
		var c, u int64
		if err := rows.Scan(&n.ID, &n.Hex, &n.Text, &c, &u); err != nil {
			return nil, err
		}
		n.Created, n.Updated = time.Unix(c, 0).UTC(), time.Unix(u, 0).UTC()
		out = append(out, n)
	}
	return out, rows.Err()
}

// NoteSummary is how many notes an airframe has and the text of the newest.
func (s *Store) NoteSummary(hexAddr string) (count int, latest string) {
	s.db.QueryRow(`SELECT COUNT(*) FROM airframe_note WHERE hex=?`, hexAddr).Scan(&count)
	if count > 0 {
		s.db.QueryRow(`SELECT note FROM airframe_note WHERE hex=? ORDER BY created DESC, id DESC LIMIT 1`, hexAddr).Scan(&latest)
	}
	return
}

// TailSeen is one registration an airframe has been seen with.
type TailSeen struct {
	Tail      string
	Type      string
	FirstSeen time.Time
	LastSeen  time.Time
}

// KnownAirframe is everything we hold about one aircraft, by its hex address.
type KnownAirframe struct {
	Hex        string
	Tails      []TailSeen // newest first; empty for a hex we only know from a watch or a note
	Type       string     // the type entered by hand, else the newest non-empty one a feed gave
	FeedType   string     // the newest non-empty type a feed gave, even when one entered by hand wins
	TypeManual bool       // Type was entered by hand

	// When we first and last received anything from the aircraft, ADS-B or datalink: from the data
	// itself, not from the airframe table, whose times only record when a registration was looked up or
	// sighted (throttled) and never move for an aircraft heard only by datalink. Zero if never heard.
	FirstSeen    time.Time
	LastSeen     time.Time
	LastADSB     time.Time
	LastDatalink time.Time

	Watched   bool // on an open watch
	Notes     int
	LastNote  string
	Messages  int
	Positions int
}

// KnownAirframes lists every airframe: those recorded from sightings and lookups, and any hex that is on
// a watch or has a note even if we have never recorded its registration.
func (s *Store) KnownAirframes() ([]KnownAirframe, error) {
	byHex := map[string]*KnownAirframe{}
	get := func(h string) *KnownAirframe {
		if byHex[h] == nil {
			byHex[h] = &KnownAirframe{Hex: h}
		}
		return byHex[h]
	}

	rows, err := s.db.Query(`SELECT hex, tail, icao_type, first_seen, last_seen FROM airframe ORDER BY last_seen DESC`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h string
		var t TailSeen
		var f, l int64
		if err := rows.Scan(&h, &t.Tail, &t.Type, &f, &l); err != nil {
			rows.Close()
			return nil, err
		}
		t.FirstSeen, t.LastSeen = time.Unix(f, 0).UTC(), time.Unix(l, 0).UTC()
		a := get(h)
		a.Tails = append(a.Tails, t)
		if a.Type == "" {
			a.Type = t.Type // rows come newest first
		}
	}
	rows.Close()
	for _, a := range byHex {
		a.FeedType = a.Type
	}

	each := func(q string, f func(h string, n int)) error {
		rs, err := s.db.Query(q)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var h string
			var n int
			if err := rs.Scan(&h, &n); err != nil {
				return err
			}
			f(h, n)
		}
		return rs.Err()
	}
	// A tail watch whose address is not yet latched (the next ADS-B poll does it) is the airframe that registration was seen on.
	// A paused one is not watched: nothing is polled for it, and Watch on the airframes page resumes it.
	if err := each(`SELECT hex, COUNT(*) FROM (
			SELECT hex FROM watch WHERE hex != '' AND status IN ('waiting','tracking')
			UNION ALL SELECT a.hex FROM watch w JOIN airframe a ON a.tail = w.ident WHERE w.kind = 'tail' AND w.hex = '' AND w.status IN ('waiting','tracking'))
		GROUP BY hex`,
		func(h string, _ int) { get(h).Watched = true }); err != nil {
		return nil, err
	}
	if err := each(`SELECT hex, COUNT(*) FROM airframe_note GROUP BY hex`, func(h string, n int) { get(h).Notes = n }); err != nil {
		return nil, err
	}
	typed, err := s.manualTypes()
	if err != nil {
		return nil, err
	}
	for h, t := range typed {
		a := get(h)
		a.Type, a.TypeManual = t, true
	}
	// hexes we have only watched also get listed, whatever their state
	if err := each(`SELECT hex, COUNT(*) FROM watch WHERE hex != '' GROUP BY hex`, func(h string, _ int) { get(h) }); err != nil {
		return nil, err
	}
	if err := each(`SELECT hex, COUNT(*) FROM message GROUP BY hex`, func(h string, n int) {
		if a := byHex[h]; a != nil {
			a.Messages = n
		}
	}); err != nil {
		return nil, err
	}
	if err := each(`SELECT hex, COUNT(*) FROM position GROUP BY hex`, func(h string, n int) {
		if a := byHex[h]; a != nil {
			a.Positions = n
		}
	}); err != nil {
		return nil, err
	}
	// when it was actually heard from
	heard := func(q string, f func(a *KnownAirframe, first, last time.Time)) error {
		rs, err := s.db.Query(q)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var h string
			var lo, hi int64
			if err := rs.Scan(&h, &lo, &hi); err != nil {
				return err
			}
			f(get(h), time.Unix(lo, 0).UTC(), time.Unix(hi, 0).UTC())
		}
		return rs.Err()
	}
	widen := func(a *KnownAirframe, first, last time.Time) {
		if a.FirstSeen.IsZero() || first.Before(a.FirstSeen) {
			a.FirstSeen = first
		}
		if last.After(a.LastSeen) {
			a.LastSeen = last
		}
	}
	if err := heard(`SELECT hex, MIN(ts), MAX(ts) FROM position GROUP BY hex`, func(a *KnownAirframe, first, last time.Time) {
		a.LastADSB = last
		widen(a, first, last)
	}); err != nil {
		return nil, err
	}
	if err := heard(`SELECT hex, MIN(ts), MAX(ts) FROM message GROUP BY hex`, func(a *KnownAirframe, first, last time.Time) {
		a.LastDatalink = last
		widen(a, first, last)
	}); err != nil {
		return nil, err
	}
	for _, a := range byHex {
		if a.Notes > 0 {
			_, a.LastNote = s.NoteSummary(a.Hex)
		}
	}

	out := make([]KnownAirframe, 0, len(byHex))
	for _, a := range byHex {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].LastSeen.Equal(out[j].LastSeen) {
			return out[i].LastSeen.After(out[j].LastSeen)
		}
		return out[i].Hex < out[j].Hex
	})
	return out, nil
}

// ErrBadType is a type that is not an ICAO aircraft type designator: two to four letters or digits, e.g. B748.
var ErrBadType = errors.New("an aircraft type is its ICAO code of two to four letters or digits, e.g. B748")

// ManualType is the type entered by hand for a hex, or "".
func (s *Store) ManualType(hex string) string {
	var t string
	s.db.QueryRow(`SELECT icao_type FROM airframe_type WHERE hex=?`, hex).Scan(&t)
	return t
}

func (s *Store) manualTypes() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT hex, icao_type FROM airframe_type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var h, t string
		if err := rows.Scan(&h, &t); err != nil {
			return nil, err
		}
		out[h] = t
	}
	return out, rows.Err()
}

// SetManualType enters the type of an airframe by hand, or clears it when the type is empty, so the feeds' type shows again.
// It returns the code as stored (upper case).
func (s *Store) SetManualType(hex, typ string, now time.Time) (string, error) {
	typ = strings.ToUpper(strings.TrimSpace(typ))
	if typ == "" {
		_, err := s.db.Exec(`DELETE FROM airframe_type WHERE hex=?`, hex)
		return "", err
	}
	if len(typ) < 2 || len(typ) > 4 {
		return "", ErrBadType
	}
	for _, c := range typ {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return "", ErrBadType
		}
	}
	_, err := s.db.Exec(`INSERT INTO airframe_type (hex, icao_type, updated) VALUES (?,?,?)
		ON CONFLICT (hex) DO UPDATE SET icao_type=excluded.icao_type, updated=excluded.updated`, hex, typ, ts(now))
	return typ, err
}
