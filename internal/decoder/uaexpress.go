package decoder

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// United Express' position report, label 32 (seen from N743SK, one aircraft, 92 reports):
//
//	P,R,2026-12-13 17:31:33,5952,60100,N41.136 W104.141,34378,004,46,-57,385,428,747,,
//
// the time it was made, two figures that fall as it flies (fuel on board in pounds, and the gross weight), latitude and longitude as
// decimal degrees, the altitude in feet, the wind (from 004 degrees at 46 knots), the outside temperature, ground speed, true airspeed
// and Mach in thousandths. The speeds were checked against the wind and the temperature (a northbound 428 kt true with a 46 kt headwind
// is 385 kt over the ground; 428 kt at -57 C is Mach 0.747); the fuel and weight are guesses from how they change. Read from samples,
// not a specification. The time has seconds and the report arrives within seconds of it, so it is placed at when it was received.
var uaExpressRe = regexp.MustCompile(`^P,R,\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2},(\d+),(\d+),([NS])(\d{1,2}\.\d+) ([EW])(\d{1,3}\.\d+),(-?\d+),(\d{3}),(\d+),(-?\d+),(\d+),(\d+),(\d+),`)

func decodeUAExpress(m Message) (Result, bool) {
	if m.Label != "32" {
		return Result{}, false
	}
	g := uaExpressRe.FindStringSubmatch(strings.TrimSpace(m.Text))
	if g == nil {
		return Result{}, false
	}
	num := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
	lat, lon, alt := num(g[4]), num(g[6]), num(g[7])
	if lat > 90 || lon > 180 {
		return Result{}, false
	}
	if g[3] == "S" {
		lat = -lat
	}
	if g[5] == "W" {
		lon = -lon
	}
	mach := num(g[13]) / 1000
	r := Result{Kind: KindPOS, Label: m.Label, Dir: m.Dir, Body: strings.TrimSpace(m.Text), Fields: map[string]any{
		"fuel": int(num(g[1])), "weight": int(num(g[2])), "mach": mach, "groundspeed": int(num(g[11])), "tas": int(num(g[12])),
		"wind": g[8] + "/" + g[9], "temp": int(num(g[10])),
	}}
	if r.Dir == Unknown {
		r.Dir = Downlink
	}
	r.Pos = &Pos{Lat: lat, Lon: lon, AltFt: &alt, Basis: BasisReceipt}
	// The wind and temperature are what the other position reports give a Result's Wx, so they reach the wind barb and the stored columns,
	// and the ground speed with them; withWind adds the line "Wind 004°/46 kt, temperature -57°C" to the text.
	dir, kt, temp, gs := num(g[8]), num(g[9]), num(g[10]), num(g[11])
	if dir <= 360 && kt <= 250 {
		r.Wx = &Weather{WindDirDeg: &dir, WindKt: &kt, TempC: &temp}
	}
	r.GS = &gs
	r.Summary = fmt.Sprintf("Position report %s FL%03.0f, M%.3f, %.0f kt", latlon(lat, lon), alt/100, mach, num(g[11]))
	r.Text = r.Summary
	return r, true
}
