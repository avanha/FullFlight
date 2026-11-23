package decoder

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Periodic system reports from Singapore Airlines aircraft (9V-SFQ), on label H1 and opening with a station name:
//
//	/SKYSWSQ.
//	 A RPT14 PG1  L-ECS AIR SUP SYS AUTO
//	 B 9V-SFQ 21NOV26 1926 SIA7293 NZAA/YMML 685-2270-012 PW-508 CL
//
// A names the report, its page and what it is about; B gives the registration, the date and time of day it was made, the flight
// and its route (the origin only, or one airport, is not read as a route), then numbers that stay in the message text. They come
// every few seconds in a cycle of several reports, and the route they carry is the one the flight was flying, so they tell us it
// when nothing else does.
var (
	sgAHeadRe = regexp.MustCompile(`(?m)^\s*A (RPT\d+) +PG(\d+) +(.*?)\s*$`)
	sgBHeadRe = regexp.MustCompile(`(?m)^\s*B ([A-Z0-9-]+) (\d{2}[A-Z]{3}\d{2}) (\d{4}) ([A-Z]{3})(\d{1,4}) ([A-Z]{4})(?:/([A-Z]{4}))?\b`)
)

func parseSingaporeReport(text string) (opsParsed, bool) {
	t := strings.ReplaceAll(text, "\r", "")
	if !strings.HasPrefix(t, "/") {
		return opsParsed{}, false
	}
	a, b := sgAHeadRe.FindStringSubmatch(t), sgBHeadRe.FindStringSubmatch(t)
	if a == nil || b == nil {
		return opsParsed{}, false
	}
	at, err := time.Parse("02Jan06 1504", b[2]+" "+b[3])
	if err != nil {
		return opsParsed{}, false
	}
	callsign, flight := opsFlight(b[4], b[5])
	o := OpsReport{Event: a[1], Reg: b[1], Callsign: callsign, Flight: flight, Origin: b[6], Dest: b[7],
		At: at.UTC().Format(time.RFC3339), Info: map[string]string{"page": a[2], "title": a[3]}}
	if o.Dest == "" {
		o.Origin, o.Info["airport"] = "", b[6]
	}
	s := fmt.Sprintf("%s %s %s: %s", flight, a[1], route(b[6], b[7]), a[3])
	return opsParsed{rep: o, summary: s, tail: o.Reg}, true
}
