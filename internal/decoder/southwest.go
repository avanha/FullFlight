package decoder

import (
	"fmt"
	"regexp"
	"strings"
)

// Southwest's wheels-up report, on label 22, read from N8528Q's (the only kind of its movement messages seen so far):
//
//	OFF02
//	KMDW,KLAS,1820,29.0       the origin, the destination, the time of takeoff, and a number we do not read (29.0)
//
// The message names no flight; airframes.io's tag on it does.
var swaOffRe = regexp.MustCompile(`^OFF\d{2}\s*/?\s*([A-Z]{4}),([A-Z]{4}),(\d{4}),`)

func parseSouthwestOff(text string) (opsParsed, bool) {
	m := swaOffRe.FindStringSubmatch(strings.TrimSpace(strings.ReplaceAll(text, "\r", "")))
	if m == nil || hhmm(m[3]) == "" {
		return opsParsed{}, false
	}
	o := OpsReport{Airline: "Southwest", Event: "OFF", Origin: m[1], Dest: m[2], Off: m[3]}
	return opsParsed{rep: o, summary: fmt.Sprintf("%s took off %s at %s", o.Airline, route(o.Origin, o.Dest), hmZ(m[3]))}, true
}
