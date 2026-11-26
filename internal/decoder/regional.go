package decoder

import (
	"fmt"
	"regexp"
	"strings"
)

// The position report some US regional airlines' Embraer 175s send on label 32 (read from N410SY, flying as OO3421, and checked against its
// ADS-B track: over 40 of them from three flights):
//
//	P,E,2026-11-26 20:33:13,4540,70681,N 40.309 W 105.041,17096,325,029,-13,381,351,558,2044,
//
// "P,E" (a position report; what E says is not known), the UTC date and time to the second, then:
//
//	4540, 70681        the fuel on board and the gross weight, in pounds (they fall together by the fuel burned, and the difference, the
//	                   weight without fuel, is the same all flight and what an E175 with its passengers weighs: it is read as pounds)
//	N 40.309 W 105.041 the position, in degrees
//	17096              the altitude in feet
//	325, 029           the wind: the direction it blows from and its speed in knots (it is the difference between the next two)
//	-13                the outside air temperature in degrees C
//	381, 351           the ground speed and the true airspeed in knots (the ground speed is what ADS-B showed, to a knot)
//	558                the Mach number, in thousandths (351 kt at -13 C is Mach 0.56)
//	2044               the time of arrival, UTC (it moves a few minutes as the flight goes on, and was right for the flights read)
//
// The text does not say whose it is (the flight airframes.io tagged it with does, see decodeOps).
var regionalPosRe = regexp.MustCompile(`^P,([A-Z]),\d{4}-\d{2}-\d{2} (\d{2}):(\d{2}):(\d{2}),(\d+),(\d+| *),([NS]) (\d{1,2}\.\d+) ([EW]) (\d{1,3}\.\d+),(-?\d+),(\d{3}),(\d{2,3}),(-?\d+),(\d+),(\d+),(\d+),(\d{4}| *),?$`)

func parseRegionalPosition(text string) (opsParsed, bool) {
	m := regionalPosRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil || (strings.TrimSpace(m[18]) != "" && hhmm(m[18]) == "") {
		return opsParsed{}, false
	}
	secs, ok := daySecs(atoi(m[2]), atoi(m[3]), atoi(m[4]))
	lat, lon := atof(m[8]), atof(m[10])
	if m[7] == "S" {
		lat = -lat
	}
	if m[9] == "W" {
		lon = -lon
	}
	alt, dir, kt, temp := atof(m[11]), atof(m[12]), atof(m[13]), atof(m[14])
	if !ok || lat > 90 || lon > 180 || dir > 360 {
		return opsParsed{}, false
	}
	eta, weight := strings.TrimSpace(m[18]), strings.TrimSpace(m[6]) // (both are blank on the ground, and sometimes in the air)
	o := OpsReport{Event: "P", ETA: eta, Info: map[string]string{"fuel_lb": m[5], "weight_lb": weight, "ground_speed_kt": m[15], "tas_kt": m[16], "mach": fmt.Sprintf("%.3f", atof(m[17])/1000)}}
	summary := fmt.Sprintf("%s position report %s, %s", reportStart(o), latlon(lat, lon), flightLevel(alt))
	if eta != "" {
		summary += ", ETA " + hmZ(eta)
	}
	extra := []string{
		fmt.Sprintf("wind %03.0f\u00b0/%.0fkt, %.0f\u00b0C", dir, kt, temp),
		fmt.Sprintf("ground speed %s kt, true airspeed %s kt, Mach %.3f", m[15], m[16], atof(m[17])/1000),
		fmt.Sprintf("fuel %s lb", groupThousands(atoi(m[5]))),
	}
	if weight != "" {
		extra[2] += fmt.Sprintf(", gross weight %s lb", groupThousands(atoi(weight)))
	}
	return opsParsed{rep: o, pos: &Pos{Lat: lat, Lon: lon, AltFt: &alt, Secs: secs, Basis: BasisDay}, wx: &Weather{WindDirDeg: &dir, WindKt: &kt, TempC: &temp}, summary: summary, extra: extra}, true
}
