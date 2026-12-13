package decoder

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// NetJets' position report, label 10, every ten minutes over VDL2 (seen from N967QS, one aircraft, 56 reports):
//
//	/N28.274/W080.593/10/0.75/336/410/KTEB/0041/0071/00016/DUCEN/OVENP/2239/FEMON/2235/
//
// latitude and longitude as degrees, minutes and tenths of a minute (the figures after the point never pass 599), a field that is
// always 10, Mach, the heading, the flight level, the destination, its ETA (HHMM, UTC), two figures: the first falls steadily
// through a flight (71, 65, 60, 54, 49, 45, 39 at twenty minute steps, 0.27 a minute) and the second wanders (16, 14, 15, 16, 13, 19). The first is
// probably the fuel on board, but its unit is not known: as hundreds of pounds it would be 1,600 lb an hour and 7,100 at the start, more than
// the aircraft (a Citation Latitude, from ADS-B) is likely to burn and hold, so it is not shown with a unit, and the next three fixes along the route, nearest first, with a time after two of them that does not agree with the distances (the fixes are placed on the map, the times are not read). Near the ground a waypoint can be a runway
// (RW17R) or dashes. There is no time in the report that is its own (the times are ETAs), so it is placed at when it was received.
// Read from samples, not a specification.
var netJetsRe = regexp.MustCompile(`^/([NS])(\d{2})\.(\d{2})(\d)/([EW])(\d{3})\.(\d{2})(\d)/10/(\d\.\d{2})/(\d{3})/(\d{3})/([A-Z]{4})/(\d{4})/(\d{4})/(\d{5})/(.*)$`)

// netJetsFixRe is a named fix: five letters, or fewer for an older one.
var netJetsFixRe = regexp.MustCompile(`^[A-Z]{3,5}$`)

func decodeNetJets(m Message) (Result, bool) {
	if m.Label != "10" {
		return Result{}, false
	}
	g := netJetsRe.FindStringSubmatch(strings.TrimSpace(m.Text))
	if g == nil {
		return Result{}, false
	}
	atoi := func(s string) int { v, _ := strconv.Atoi(s); return v }
	lat := float64(atoi(g[2])) + (float64(atoi(g[3]))+float64(atoi(g[4]))/10)/60
	lon := float64(atoi(g[6])) + (float64(atoi(g[7]))+float64(atoi(g[8]))/10)/60
	if lat > 90 || lon > 180 || atoi(g[3]) > 59 || atoi(g[7]) > 59 || atoi(g[13][:2]) > 23 || atoi(g[13][2:]) > 59 {
		return Result{}, false
	}
	if g[1] == "S" {
		lat = -lat
	}
	if g[5] == "W" {
		lon = -lon
	}
	alt := float64(atoi(g[11])) * 100
	mach, _ := strconv.ParseFloat(g[9], 64)
	r := Result{Kind: KindPOS, Label: m.Label, Dir: m.Dir, Body: strings.TrimSpace(m.Text), Fields: map[string]any{
		"mach": mach, "heading": atoi(g[10]), "dest": g[12], "eta": g[13][:2] + ":" + g[13][2:], "value": atoi(g[14]), "rate": atoi(g[15]),
	}}
	if r.Dir == Unknown {
		r.Dir = Downlink
	}
	r.Pos = &Pos{Lat: lat, Lon: lon, AltFt: &alt, Basis: BasisReceipt}
	var fixes []string
	for _, f := range strings.Split(g[16], "/") {
		if f = strings.TrimSpace(f); f != "" && strings.Trim(f, "-") != "" {
			fixes = append(fixes, f)
			// The names are the next three fixes along its route, nearest first (checked against the FAA's positions); the times are
			// not read, as they do not agree with the distances. A runway or a time is not a fix to place.
			if netJetsFixRe.MatchString(f) {
				r.Fixes = append(r.Fixes, FixRef{Name: f, Role: "ahead"})
			}
		}
	}
	if len(fixes) > 0 {
		r.Fields["fixes"] = strings.Join(fixes, " ")
	}
	r.Summary = fmt.Sprintf("Position report %s FL%03.0f, M%.2f, to %s ETA %sZ", latlon(lat, lon), alt/100, mach, g[12], g[13])
	r.Text = r.Summary
	return r, true
}
