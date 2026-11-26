package decoder

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Cathay Pacific's movement messages, labels 11 (out), 12 (off), 13 (on) and 31 (arrival time), read from B-LRM's and 780AA4's:
//
//	OUT,V01,CX 110 20261104 1,YSSY,VHHH,2140,2133,2140,  591    left the gate at 21:33; the other times are the scheduled one
//	OFF,V01,CX 110 20261104 1,YSSY,VHHH,2140,2206,0638,  583    took off at 22:06 (scheduled 21:40), arriving at 06:38
//	ONE,V01,CX 111 20261103 1,VHHH,YSSY,1952,  135             landed at 19:52
//	ETA,V01,CX 259 20261025 1,VHHH,EGCC,0709,  122             arriving at 07:09
//
// The flight and the date of its departure, a leg number (1), the route, the times (UTC) and a number that falls with the flight (591 at the
// gate, 583 after the taxi, 135 on landing: the fuel on board, perhaps in hundreds of kilograms). The times agree with when the messages
// arrived (an off at 22:06, received at 22:10). Some come behind a message number and the flight ("M20ACX0561OFF,V01,...").
var cxMoveRe = regexp.MustCompile(`^(?:[A-Z0-9]{10})?(OUT|OFF|ONE|ETA),V01,([A-Z0-9]{2}) ?(\d{1,4}) (\d{8}) \d,([A-Z]{4}),([A-Z]{4})((?:,\d{4})+),\s*(\d+)\s*$`)

func parseCathayMovement(text string) (opsParsed, bool) {
	m := cxMoveRe.FindStringSubmatch(strings.TrimSpace(strings.ReplaceAll(text, "\r", "")))
	if m == nil {
		return opsParsed{}, false
	}
	times := strings.Split(strings.TrimPrefix(m[7], ","), ",")
	for _, t := range times {
		if hhmm(t) == "" {
			return opsParsed{}, false
		}
	}
	day, err := time.Parse("20060102", m[4])
	if err != nil {
		return opsParsed{}, false
	}
	o := OpsReport{Airline: "Cathay Pacific", Event: m[1], Origin: m[5], Dest: m[6], Info: map[string]string{"fuel": m[8], "day": m[4]}}
	o.Callsign, o.Flight = opsFlight(m[2], m[3])
	// the time of the event as an exact time: on the day the flight was due to leave, or the one after when it was past midnight by then
	at := func(hhmmv, std string) string {
		t := day.Add(time.Duration(atoi(hhmmv[:2])*60+atoi(hhmmv[2:])) * time.Minute)
		if s := day.Add(time.Duration(atoi(std[:2])*60+atoi(std[2:])) * time.Minute); t.Before(s.Add(-6 * time.Hour)) {
			t = t.Add(24 * time.Hour)
		}
		return t.UTC().Format(time.RFC3339)
	}
	var what, last string
	switch m[1] {
	case "OUT":
		if len(times) < 2 {
			return opsParsed{}, false
		}
		o.Out, o.At, what, last = times[1], at(times[1], times[0]), "left the gate", times[1]
	case "OFF":
		if len(times) < 3 {
			return opsParsed{}, false
		}
		o.Off, o.ETA, last = times[1], times[2], times[1]
		o.At = at(times[1], times[0])
		o.OffAt, what = o.At, "took off"
	case "ONE":
		o.On, what, last = times[0], "landed", times[0]
	default:
		o.ETA, what, last = times[0], "arrives", times[0]
	}
	summary := fmt.Sprintf("%s %s %s %s at %s", reportStart(o), o.name(), what, route(o.Origin, o.Dest), hmZ(last))
	var extra []string
	if m[1] == "OFF" {
		extra = append(extra, "ETA "+hmZ(o.ETA))
	}
	if m[1] == "OUT" || m[1] == "OFF" {
		extra = append(extra, "scheduled "+hmZ(times[0]))
	}
	extra = append(extra, "fuel "+m[8]+" (perhaps hundreds of kilograms)")
	if _, e := strconv.Atoi(m[8]); e != nil {
		return opsParsed{}, false
	}
	return opsParsed{rep: o, summary: summary, extra: extra}, true
}
