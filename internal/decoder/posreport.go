package decoder

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/avanha/fullflight/internal/airports"
)

// The airline position report that starts "*POS" (label H1; seen from UPS 747s), about every ten minutes:
//
//	*POS
//	10280938N3426W11820222249025727M2071494
//
// MMDDHHMM in UTC (it has a date, so the time is known even if the message is delivered days late), latitude
// DDMM, longitude DDDMM, flight level, the direction the wind blows from, wind speed in knots, Mach in
// thousandths, temperature (M minus, P plus, whole degrees), one digit we cannot explain, and a four digit
// number that falls steadily through a flight (fuel on board, in hundreds of pounds: UPS's 747-400 N575UP loses 3.3 a minute, 330 lb, 9 tonnes an hour, which is a 747-400's burn; in hundreds of kilograms it would be twice that).
// One airline sends the minutes with a tenth (N40536W105149 is 40°53.6' N 105°14.9' W).
// Read from samples, not a specification: messages sent on time match their own clocks to the minute.
//
// At the top of descent the same report is sent once more, with a ground address in front and the route behind (the airports
// as IATA codes, "TODHKGANC" being from HKG to ANC):
//
//	/SDFAD5X.*POS
//	10312124N6044W15241209154017664M3900367TODHKGANC
var posRptRe = regexp.MustCompile(`^(?:/[A-Z0-9]{7}\.)?\*POS\s+(\d{2})(\d{2})(\d{2})(\d{2})([NS])(\d{2})(\d{2})(\d)?([EW])(\d{3})(\d{2})(\d)?(\d{3})(\d{3})(\d{3})(\d{3})([MP])(\d{2})(\d)(\d{4})(?:TOD([A-Z]{6}|[A-Z]{8}))?\s*$`)

func parsePosRpt(body string, r *Result) {
	m := posRptRe.FindStringSubmatch(body)
	if m == nil {
		return
	}
	atoi := func(s string) int { v, _ := strconv.Atoi(s); return v }
	month, day, hh, mm := atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4])
	// the minutes may carry a tenth (N40536W105149), which some airlines send
	tenth := func(s string) float64 { return float64(atoi(s)) / 10 }
	lat := float64(atoi(m[6])) + (float64(atoi(m[7]))+tenth(m[8]))/60
	lon := float64(atoi(m[10])) + (float64(atoi(m[11]))+tenth(m[12]))/60
	if month < 1 || month > 12 || day < 1 || day > 31 || hh > 23 || mm > 59 || lat > 90 || lon > 180 || atoi(m[7]) > 59 || atoi(m[11]) > 59 {
		return
	}
	if m[5] == "S" {
		lat = -lat
	}
	if m[9] == "W" {
		lon = -lon
	}
	alt := float64(atoi(m[13])) * 100
	r.Pos = &Pos{Lat: lat, Lon: lon, AltFt: &alt, Secs: float64(month*1000000 + day*10000 + hh*100 + mm), Basis: BasisDate, Minute: true}
	dir, kt, temp := float64(atoi(m[14])), float64(atoi(m[15])), float64(atoi(m[18]))
	if m[17] == "M" {
		temp = -temp
	}
	w := &Weather{TempC: &temp}
	if dir <= 360 && kt <= 250 {
		w.WindDirDeg, w.WindKt = &dir, &kt
	}
	r.Wx = w
	r.Fields["mach"] = float64(atoi(m[16])) / 1000
	r.Fields["extra"] = atoi(m[19]) // unexplained
	r.Fields["value"] = atoi(m[20]) // falls through the flight: fuel on board, probably
	if m[21] != "" {
		half := len(m[21]) / 2
		r.Fields["top_of_descent"] = true
		r.Fields["origin"], r.Fields["dest"] = routeCode(m[21][:half]), routeCode(m[21][half:])
	}
}

// routeCode gives an airport as its ICAO code where we know it, which is how the other route reports write it.
func routeCode(code string) string {
	if a, ok := airports.Lookup(code); ok && a.ICAO != "" {
		return a.ICAO
	}
	return code
}

func posRptSummary(r Result) string {
	if r.Pos == nil {
		return "Position report"
	}
	s := "Position report " + latlon(r.Pos.Lat, r.Pos.Lon)
	if r.Pos.AltFt != nil {
		s += fmt.Sprintf(" FL%03.0f", *r.Pos.AltFt/100)
	}
	if mach, ok := r.Fields["mach"].(float64); ok && mach > 0.4 {
		s += fmt.Sprintf(", M%.3f", mach)
	}
	if r.Fields["top_of_descent"] == true {
		s += fmt.Sprintf(", top of descent %v→%v", r.Fields["origin"], r.Fields["dest"])
	}
	return s
}
