package decoder

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/avanha/fullflight/internal/flightplan"
)

// ProfilePoint is one point of the route ahead as the flight computer predicts it: where, how high, and when it expects to be there.
type ProfilePoint struct {
	Lat   float64  `json:"lat"`
	Lon   float64  `json:"lon"`
	AltFt *float64 `json:"alt_ft,omitempty"`
	Time  string   `json:"time,omitempty"` // time of day, UTC, hhmmss
}

// Profile is the rest of the route, point by point, that a Southwest 737 MAX sends as `IDL0,…`: each point as its coordinates, an altitude in tens of
// feet (3600 is FL360, and the last one, at the destination, is its elevation) and the time of day, hhmmss, the aircraft expects to reach it.
// What the L or R and the number before some points mean, and the character after each time, are not known and are not read. The first point has no
// altitude or time: it is the one the aircraft has just passed.
type Profile struct {
	Points []ProfilePoint `json:"points"`
}

var (
	profileHead = regexp.MustCompile(`^(?:[A-Z0-9]{10})?(?:#M[A-Z0-9]{2})?IDL0,`)
	profileBlk  = regexp.MustCompile(`#M[A-Z0-9]{2}`) // a long message comes in blocks that each begin with the header again, which can fall inside a number
	profilePt   = regexp.MustCompile(`([NS]\d{5}[EW]\d{6})(?:,(\d{1,4}),(\d{6})\.[0-9A-F])?`)
)

// ParseProfile reads the points of an `IDL0` message, or reports that the text is not one. A block heard without the one before it does not
// begin with IDL0 and is not read. A message cut short gives the points that are whole.
func ParseProfile(text string) (Profile, bool) {
	t := strings.Join(strings.Fields(text), "")
	h := profileHead.FindString(t)
	if h == "" {
		return Profile{}, false
	}
	t = profileBlk.ReplaceAllString(t[len(h):], "")
	if i := strings.IndexByte(t, ':'); i >= 0 {
		t = t[:i] // what follows the points (the flight level, wind and temperature, it seems) is not read
	}
	var p Profile
	for _, m := range profilePt.FindAllStringSubmatch(t, -1) {
		lat, lon, ok := flightplan.ParseCoord(m[1])
		if !ok {
			continue
		}
		pt := ProfilePoint{Lat: lat, Lon: lon}
		if m[2] != "" {
			alt := float64(atoi(m[2]) * 10)
			pt.AltFt = &alt
			if hh, mm, ss := atoi(m[3][:2]), atoi(m[3][2:4]), atoi(m[3][4:]); hh < 24 && mm < 60 && ss < 60 {
				pt.Time = m[3]
			}
		}
		p.Points = append(p.Points, pt)
	}
	return p, len(p.Points) >= 2
}

func decodeProfile(m Message) (Result, bool) {
	p, ok := ParseProfile(m.Text)
	if !ok {
		return Result{}, false
	}
	r := Result{Kind: KindProfile, Label: m.Label, Dir: Downlink, Body: strings.TrimSpace(m.Text), Fields: map[string]any{"profile": p}}
	if r.Label == "" {
		r.Label = "H1"
	}
	last := p.Points[len(p.Points)-1]
	r.Summary = fmt.Sprintf("Predicted route ahead: %d points, to %s", len(p.Points), latlon(last.Lat, last.Lon))
	if last.Time != "" {
		r.Summary += " at " + hhmmss(last.Time)
	}
	var b strings.Builder
	b.WriteString(r.Summary)
	for _, pt := range p.Points {
		b.WriteString("\n" + latlon(pt.Lat, pt.Lon))
		if pt.AltFt != nil {
			b.WriteString(", " + groupThousands(int(*pt.AltFt)) + " ft")
		}
		if pt.Time != "" {
			b.WriteString(", " + hhmmss(pt.Time))
		}
	}
	r.Text = b.String()
	return r, true
}
