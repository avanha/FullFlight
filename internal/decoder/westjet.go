package decoder

import (
	"fmt"
	"regexp"
	"strings"
)

// WestJet's 737s (read from C-FZWS, flying as WS383 and WS2450) send two short reports besides the ABS one.
//
// Label 12, a position report:
//
//	N 49.312,W 94.462,34000,160915, 108,.C-FZWS,1640
//
// the position in degrees, the altitude in feet, the time as hhmmss UTC (it agrees with the time the message reached us), a number that falls
// with the flight (108 at 34,000 ft in the morning, 304 on the next flight's departure, 218 three hours on: about 0.8 a minute, which is what
// a 737 MAX burns in hundreds of pounds: it is read as the fuel on board, but the unit is a guess, and no report of this kind is stored now to check it against), the registration and the time of arrival.
//
// Label Q2, the arrival time:
//
//	1640 104/DS CYWG
//
// the time of arrival, the same fuel figure (104 a few minutes after the 108 above), and the destination.
var (
	wjPosRe = regexp.MustCompile(`^([NS]) ?(\d{1,2}\.\d+),([EW]) ?(\d{1,3}\.\d+),(\d+),(\d{6}), ?(\d+),\.([A-Z0-9-]{4,}),(\d{4})$`)
	wjETARe = regexp.MustCompile(`^(\d{4}) (\d+)/DS ([A-Z]{4})$`)
)

func parseWestJetPosition(text string) (opsParsed, bool) {
	m := wjPosRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil || hhmm(m[9]) == "" {
		return opsParsed{}, false
	}
	secs, ok := daySecs(atoi(m[6][:2]), atoi(m[6][2:4]), atoi(m[6][4:]))
	lat, lon, alt := atof(m[2]), atof(m[4]), atof(m[5])
	if m[1] == "S" {
		lat = -lat
	}
	if m[3] == "W" {
		lon = -lon
	}
	if !ok || lat > 90 || lon > 180 {
		return opsParsed{}, false
	}
	o := OpsReport{Event: "P", Reg: m[8], ETA: m[9], Info: map[string]string{"fuel": m[7]}}
	summary := fmt.Sprintf("%s position report %s, %s, ETA %s", reportStart(o), latlon(lat, lon), flightLevel(alt), hmZ(m[9]))
	return opsParsed{rep: o, pos: &Pos{Lat: lat, Lon: lon, AltFt: &alt, Secs: secs, Basis: BasisDay}, summary: summary, tail: m[8],
		extra: []string{fmt.Sprintf("fuel %s (hundreds of pounds, probably)", m[7])}}, true
}

func parseArrivalTime(text string) (opsParsed, bool) {
	m := wjETARe.FindStringSubmatch(strings.TrimSpace(strings.ReplaceAll(text, "\r", "")))
	if m == nil || hhmm(m[1]) == "" {
		return opsParsed{}, false
	}
	o := OpsReport{Event: "ETA", Dest: m[3], ETA: m[1], Info: map[string]string{"fuel": m[2]}}
	return opsParsed{rep: o, summary: fmt.Sprintf("%s arrival time %s, ETA %s, fuel %s", reportStart(o), m[3], hmZ(m[1]), m[2])}, true
}
