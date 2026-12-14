package decoder

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The position report an A321neo sends twice, a second apart, on labels 21 and 22 (read from N676FR, Frontier's; the text does not name the
// airline, the flight airframes.io tags it with does, see decodeOps). The same fields, written two ways:
//
//	21  POSN 39.888W104.815, 70,195024,11119,32830, 23,-17,195730,KDEN
//	22  N 395316W1044854,-------,195024,11119, ,      , ,M 17,32830  23,  70,
//
//	39.888N 104.815W       the position, in degrees and thousandths (label 21), or degrees, minutes and seconds (label 22)
//	-------                label 22 only: a waypoint's place, always dashes in what was read
//	195024                 the time, UTC, hhmmss
//	11119                  the altitude in feet
//	32830, 23              the wind: its direction, from, in the first three digits, and its speed in knots in the second figure; the two
//	                       digits after the direction vary at random (74, 04, 26 ... in the cruise) and are not read. Zeros are written as
//	                       spaces, so a wind from 001° reads "  1"
//	-17, "M 17"            the outside air temperature in degrees C (label 22 writes the minus as M; positive ones as a bare number)
//	70                     the fuel on board in hundreds of pounds
//	195730, KDEN           the time of arrival and the destination (label 21 only)
//
// The wind speed was checked against the track: with it, the true airspeed of the cruise comes out at Mach 0.74 to 0.75 each time, which the two
// digits after the direction do not give (Mach 0.72 to 0.88). The fuel falls 0.8 a minute in the cruise (4,800 lb an hour, 2.2 t, an A321neo's) and
// was 173 just after takeoff from LAX with 17,600 lb on board in the takeoff data.
var (
	frontierPosRe = regexp.MustCompile(`^POSN (-?\d{1,2}\.\d+)([EW]) *(\d{1,3}\.\d+)$`)
	frontierDMSRe = regexp.MustCompile(`^([NS]) *(\d{2})(\d{2})(\d{2})([EW]) *(\d{1,3}?)(\d{2})(\d{2})$`)
)

func parseFrontierPosition(label, text string) (opsParsed, bool) {
	f := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r", "")), ",")
	var wind, speed, temp, fuel string
	var timeS, alt, eta, dest string
	var p struct{ lat, lon float64 }
	switch label {
	case "21":
		m := frontierPosRe.FindStringSubmatch(f[0])
		if len(f) != 9 || m == nil {
			return opsParsed{}, false
		}
		p.lat, p.lon = atof(m[1]), atof(m[3])
		if m[2] == "W" {
			p.lon = -p.lon
		}
		fuel, timeS, alt, wind, speed, temp, eta, dest = f[1], f[2], f[3], f[4], f[5], f[6], f[7], f[8]
	case "22":
		m := frontierDMSRe.FindStringSubmatch(f[0])
		if len(f) != 11 || m == nil || len(f[8]) < 6 {
			return opsParsed{}, false
		}
		p.lat = float64(atoi(m[2])) + float64(atoi(m[3]))/60 + float64(atoi(m[4]))/3600
		p.lon = float64(atoi(m[6])) + float64(atoi(m[7]))/60 + float64(atoi(m[8]))/3600
		if m[1] == "S" {
			p.lat = -p.lat
		}
		if m[5] == "W" {
			p.lon = -p.lon
		}
		timeS, alt, fuel = f[2], f[3], f[9]
		temp = strings.Replace(f[7], "M", "-", 1)
		wind, speed = f[8][:5], f[8][5:]
	default:
		return opsParsed{}, false
	}
	wind, speed, fuel, temp = strings.ReplaceAll(wind, " ", "0"), strings.TrimSpace(speed), strings.TrimSpace(fuel), strings.ReplaceAll(temp, " ", "")
	timeS, alt = strings.TrimSpace(timeS), strings.TrimSpace(alt)
	if len(timeS) != 6 || len(wind) != 5 || speed == "" || fuel == "" || alt == "" || !digits(wind) || !digits(speed) || !digits(fuel) || !digits(timeS) {
		return opsParsed{}, false
	}
	secs, ok := daySecs(atoi(timeS[:2]), atoi(timeS[2:4]), atoi(timeS[4:]))
	dir, kt := float64(atoi(wind[:3])), float64(atoi(speed))
	altFt, err := strconv.Atoi(alt)
	if !ok || err != nil || dir > 360 || p.lat > 90 || p.lat < -90 || p.lon > 180 || p.lon < -180 {
		return opsParsed{}, false
	}
	a := float64(altFt)
	o := OpsReport{Event: "POS", Dest: strings.TrimSpace(dest), Info: map[string]string{"fuel_lb": strconv.Itoa(atoi(fuel) * 100)}}
	summary := fmt.Sprintf("%s position report %s, %s", reportStart(o), latlon(p.lat, p.lon), flightLevel(a))
	if o.Dest != "" {
		summary += ", to " + o.Dest
	}
	if e := strings.TrimSpace(eta); len(e) == 6 && hhmm(e[:4]) != "" {
		o.ETA = e[:4]
		summary += ", ETA " + hmZ(o.ETA)
	}
	extra := []string{fmt.Sprintf("wind %03.0f°/%.0f kt", dir, kt), fmt.Sprintf("fuel %s lb", groupThousands(atoi(fuel)*100))}
	wx := &Weather{WindDirDeg: &dir, WindKt: &kt}
	if t, err := strconv.Atoi(temp); err == nil {
		tc := float64(t)
		wx.TempC = &tc
		extra[0] += fmt.Sprintf(", %d°C", t)
	}
	return opsParsed{rep: o, pos: &Pos{Lat: p.lat, Lon: p.lon, AltFt: &a, Secs: secs, Basis: BasisDay}, wx: wx, summary: summary, extra: extra}, true
}

func digits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
