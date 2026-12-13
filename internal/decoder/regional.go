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
// "P,E" (a position report; the letter is the aircraft: E for the Embraer 175 of these, R for the CRJs, going by the aircraft-type strings
// of their label 1B messages, "ER7521…" and "CRJR2201…"), the UTC date and time to the second, then:
//
//	4540, 70681        the fuel on board and the gross weight, in pounds (they fall together by the fuel burned, and the difference, the
//	                   weight without fuel, is the same all flight and what an E175 with its passengers weighs: it is read as pounds)
//	                   (checked against the burn: the fuel falls 3,600 a hour, 9 to 10 a nautical mile, in all four aircraft; in pounds that is
//	                   1,650 kg an hour, an E175's or CRJ-700's cruise burn, and in kilograms it would be twice what they burn)
//	N 40.309 W 105.041 the position, in degrees (the CRJs write it without the space after the letter: N40.309 W105.041)
//	17096              the altitude in feet
//	325, 029           the wind: the direction it blows from and its speed in knots (one digit or more) (it is the difference between the next two)
//	-13                the outside air temperature in degrees C
//	381, 351           the ground speed and the true airspeed in knots (the ground speed is what ADS-B showed, to a knot)
//	558                the Mach number, in thousandths (351 kt at -13 C is Mach 0.56)
//	2044               the time of arrival, UTC (it moves a few minutes as the flight goes on, and was right for the flights read)
//
// The text does not say whose it is (the flight airframes.io tagged it with does, see decodeOps). Seen from SkyWest's, flying for United
// and Alaska, and read from N410SY, N743SK and N639SY.
var regionalPosRe = regexp.MustCompile(`^P,([A-Z]),\d{4}-\d{2}-\d{2} (\d{2}):(\d{2}):(\d{2}),(\d+),(\d+| *),([NS]) ?(\d{1,2}\.\d+) ([EW]) ?(\d{1,3}\.\d+),(-?\d+),(\d{3}),(\d{1,3}),([+-]?\d+),(\d+),(\d+),(\d+),(\d{4}| *),?$`)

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

// The small events the same aircraft send on other labels (read from N743SK's start-up on 12 Dec, whose messages came in this order, and from
// N639SY and others):
//
//	1E  P,R,2026-12-12 14:42:19,6144,1,R,       engine 1 running      (2 is the second engine, A the APU; R running, S stopped)
//	    P,E,2026-12-13 19:11:53,5940,A,S,191153, the APU stopped (the time may be written again, as hhmmss)
//	13  P,R,2026-12-12 14:29:30,6196,PF,C,      PF, CA and CF were all closed before the pushback at 14:30, and O is open: doors (PF the passenger
//	                                            door forward; CA and CF are probably the cargo doors, aft and forward; that is a guess)
//	12  P,R,2026-12-12 14:30:15,6196,R,N38.798 W104.700,   a position at the airport, with R or S before it (what they say is not known:
//	                                            the first was at pushback, the second at 14:35, the third at 14:45)
//	47  P,R,2026-12-12 14:52:58,5324,N38.778 W104.686,     a position
//
// The fuel on board in pounds comes first in each (it is the figure the position reports carry, and falls the same way).
var regionalEventRe = regexp.MustCompile(`^P,([A-Z]),\d{4}-\d{2}-\d{2} (\d{2}):(\d{2}):(\d{2}),(\d+),(.*)$`)
var regionalPlaceRe = regexp.MustCompile(`^(?:([RS]),)?([NS]) ?(\d{1,2}\.\d+) ([EW]) ?(\d{1,3}\.\d+),$`)

var regionalUnits = map[string]string{"1": "engine 1", "2": "engine 2", "A": "the APU"}

func parseRegionalEvent(label, text string) (opsParsed, bool) {
	m := regionalEventRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return opsParsed{}, false
	}
	secs, ok := daySecs(atoi(m[2]), atoi(m[3]), atoi(m[4]))
	if !ok {
		return opsParsed{}, false
	}
	o := OpsReport{Event: "P" + label, Info: map[string]string{"fuel_lb": m[5]}}
	fuel := fmt.Sprintf("fuel %s lb", groupThousands(atoi(m[5])))
	rest := m[6]
	switch label {
	case "1E", "13":
		f := strings.Split(strings.TrimSuffix(rest, ","), ",")
		if len(f) < 2 || len(f) > 3 || (len(f) == 3 && !regexp.MustCompile(`^\d{6}$`).MatchString(f[2])) {
			return opsParsed{}, false
		}
		var what string
		if label == "1E" {
			unit, ok := regionalUnits[f[0]]
			state := map[string]string{"R": "running", "S": "stopped"}[f[1]]
			if !ok || state == "" {
				return opsParsed{}, false
			}
			o.Info["unit"], o.Info["state"] = f[0], f[1]
			what = unit + " " + state
			if f[0] == "A" {
				what = "APU " + state
			}
		} else {
			state := map[string]string{"O": "open", "C": "closed"}[f[1]]
			if len(f) != 2 || !regexp.MustCompile(`^[A-Z]{2}$`).MatchString(f[0]) || state == "" {
				return opsParsed{}, false
			}
			o.Info["door"], o.Info["state"] = f[0], f[1]
			what = "door " + f[0] + " " + state
		}
		return opsParsed{rep: o, summary: fmt.Sprintf("%s %s", reportStart(o), what), extra: []string{fuel}}, true
	case "12", "47":
		g := regionalPlaceRe.FindStringSubmatch(rest)
		if g == nil || (label == "47") != (g[1] == "") {
			return opsParsed{}, false
		}
		lat, lon := atof(g[3]), atof(g[5])
		if g[2] == "S" {
			lat = -lat
		}
		if g[4] == "W" {
			lon = -lon
		}
		if lat > 90 || lon > 180 {
			return opsParsed{}, false
		}
		summary := fmt.Sprintf("%s position report %s", reportStart(o), latlon(lat, lon))
		if g[1] != "" {
			o.Info["state"] = g[1]
			summary += ", " + g[1]
		}
		return opsParsed{rep: o, pos: &Pos{Lat: lat, Lon: lon, Secs: secs, Basis: BasisDay}, summary: summary, extra: []string{fuel}}, true
	}
	return opsParsed{}, false
}
