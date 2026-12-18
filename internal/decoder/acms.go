package decoder

import (
	"fmt"
	"regexp"
	"strings"
)

// The Airbus A320 family's ACMS reports, on label H1, as American and United send them (Airbus's A350 and A380 send the same design; see a350.go):
//
//	A321,050415,1,1,TB000000/REP001,00,00,4/CCN900UW,NOV01,125824,KCLT,KBOS,0436/C0TIA05AAL031001/C106,85402,...
//	A321,050882,1,1,TB000000/REP035,00,00,4//C1035,APU RUN/C2N900UW,261105171819,171819,KPHX,KCMH,AAL1152,4200/C3...
//	A321,051035,1,1,TB000000/REP291,00,00,4/\r\nTRP KORD KSEA  8 8\r\n/A1 054101, 42.9940,- 94.9386,360,156.0,454,0.000235,...
//
// Most start with the tail, the day and time, the route and the flight number, and then numbers whose meaning is not given; the ones
// with a title (REP035 "APU RUN") say what raised them. The TRP reports (REP191, REP291) are a trajectory: every three minutes a
// time, a position and a heading, then more numbers. Read from the traffic of two aircraft; only those values are read.
var (
	acmsHeadRe  = regexp.MustCompile(`^(A3\d\d),\d+,\d+,\d+,TB\w+/REP(\d+),[^/]*/`)
	acmsRteRe   = regexp.MustCompile(`/C[C0-9]([A-Z0-9-]{4,7}),([A-Z]{3})(\d\d),(\d{6}), ?([A-Z]{3,4}),([A-Z]{4})(?:,(\d{3,4}))?`)
	acmsFullRe  = regexp.MustCompile(`/C2([A-Z0-9-]{4,7}),(\d{6})(\d{6}),\d{6},([A-Z]{4}),([A-Z]{4}),([A-Z]{3}\d{1,4})`)
	acmsTitleRe = regexp.MustCompile(`/C1(\d{3,4}),([^/,]+)/`)
	acmsAirline = regexp.MustCompile(`(AAL|UAL|DAL|ASA|ACA|SWA|JBU)\d`)
	trpHeadRe   = regexp.MustCompile(`(?m)^TRP ([A-Z]{4}) ([A-Z]{4}) +(\d+) +(\d+)`)
	// REP239, a position report in fixed columns (blanks stand for zeros): tail, flight, month, day, year, hhmm, five digits not read, latitude
	// (degrees and thousandths), longitude, altitude in hundreds of feet, total and static air temperature, wind direction and speed, then (after
	// more numbers) origin and destination and the Mach number. Checked against the times it was received and the aircraft's track.
	rep239Re   = regexp.MustCompile(`^239([A-Z0-9]{6})(\d{4})(\d\d)(\d\d)(\d\d)(\d\d)(\d\d)\d{5}([NS])(\d{5})([EW])([\d ]{6})([\d ]{3})([-\d ]{3})([-\d ]{3})([\d ]{3})([\d ]{3})(?:.*?([A-Z]{4})([A-Z]{4}) +\d+XXX\.XX-*(\d\.\d+)?)?`)
	trpPointRe = regexp.MustCompile(`(?:^|[/\s])(\d{6}), *(-? *\d{1,2}\.\d{4}), *(-? *\d{1,3}\.\d{4}), *(\d{1,3}),`)
)

func signed(s string) float64 { return atof(strings.ReplaceAll(s, " ", "")) }

func parseACMS(text string) (opsParsed, bool) {
	t := cleanACMS(text)
	h := acmsHeadRe.FindStringSubmatch(t)
	if h == nil {
		if eng, ok := ParseACMSEngine(t); ok {
			o := OpsReport{Event: eng.Report, Info: map[string]string{"type": eng.Aircraft, "seq_id": eng.SeqID}}
			s := fmt.Sprintf("%s report %s (part %d/%d, climb)", eng.Aircraft, strings.TrimPrefix(eng.Report, "REP"), eng.Part, eng.TotalParts)
			return opsParsed{rep: o, engine: eng, summary: s, extra: eng.detailLines()}, true
		}
		return opsParsed{}, false
	}
	o := OpsReport{Event: "REP" + h[2], Info: map[string]string{"type": h[1]}}
	if h[2] == "239" {
		return parseRep239(h[1], strings.TrimPrefix(t, h[0]))
	}
	var lines []string
	var p *Pos
	if th := trpHeadRe.FindStringSubmatch(t); th != nil {
		o.Origin, o.Dest, o.Event = th[1], th[2], "trajectory"
		type pt struct {
			hms      string
			lat, lon float64
			hdg      int
		}
		var pts []pt
		for _, m := range trpPointRe.FindAllStringSubmatch(t, -1) {
			lat, lon := signed(m[2]), signed(m[3])
			hh, mm, ss := atoi(m[1][:2]), atoi(m[1][2:4]), atoi(m[1][4:])
			if hh > 23 || mm > 59 || ss > 59 || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
				continue
			}
			pts = append(pts, pt{m[1], lat, lon, atoi(m[4])})
		}
		if len(pts) == 0 {
			return opsParsed{}, false
		}
		for _, q := range pts {
			lines = append(lines, fmt.Sprintf("%s:%s:%sZ %s, heading %d°", q.hms[:2], q.hms[2:4], q.hms[4:], latlon(q.lat, q.lon), q.hdg))
		}
		last := pts[len(pts)-1]
		secs := float64(atoi(last.hms[:2])*3600 + atoi(last.hms[2:4])*60 + atoi(last.hms[4:]))
		p = &Pos{Lat: last.lat, Lon: last.lon, Secs: secs, Basis: BasisDay}
		o.Info["points"] = fmt.Sprint(len(pts))
		s := fmt.Sprintf("%s trajectory report %s at %s: %s", h[1], route(o.Origin, o.Dest), hmZ(last.hms[:4]), latlon(last.lat, last.lon))
		if len(pts) > 1 {
			s += fmt.Sprintf(" (newest of %d points)", len(pts))
		}
		return opsParsed{rep: o, pos: p, summary: s, extra: lines}, true
	}
	var tail, flightWord string
	if m := acmsFullRe.FindStringSubmatch(t); m != nil {
		tail, flightWord = m[1], m[6]
		o.Origin, o.Dest = m[4], m[5]
		if at, ok := eventTime(m[2], m[3], true); ok {
			o.At = at.Format("2006-01-02T15:04:05Z07:00")
		}
		o.Callsign = m[6]
	} else if m := acmsRteRe.FindStringSubmatch(t); m != nil {
		tail = m[1]
		o.Info["day"], o.Info["month"], o.Info["time"] = m[3], m[2], hmZ(m[4][:4])
		o.Origin, o.Dest = icaoOf(strings.TrimSpace(m[5])), m[6]
		if a := acmsAirline.FindStringSubmatch(t); a != nil && m[7] != "" {
			o.Callsign, o.Flight = opsFlight(a[1], m[7])
			o.Airline = opsAirline(a[1])
			flightWord = o.Callsign
		}
	} else {
		return opsParsed{}, false
	}
	if o.Origin == "XXXX" {
		o.Origin = ""
	}
	if o.Dest == "XXXX" {
		o.Dest = ""
	}
	if o.Callsign != "" && o.Flight == "" {
		o.Callsign, o.Flight = opsFlight(o.Callsign[:3], o.Callsign[3:])
		o.Airline = opsAirline(flightWord[:3])
	}
	o.Reg = tail
	what := fmt.Sprintf("%s report %s", h[1], h[2])
	if m := acmsTitleRe.FindStringSubmatch(t); m != nil {
		o.Info["title"] = strings.TrimSpace(m[2])
		what += ": " + o.Info["title"]
		lines = append(lines, "Raised by: "+o.Info["title"])
	}
	var eng *ACMSEngineReport
	if e, ok := ParseACMSEngine(t); ok {
		eng = e
		if len(e.Phases) > 0 || h[2] == "004" || h[2] == "026" {
			tag := e.ReportName
			if len(e.Phases) > 1 {
				if tag != "" {
					tag += fmt.Sprintf(", %d phases", len(e.Phases))
				} else {
					tag = fmt.Sprintf("%d phases", len(e.Phases))
				}
			}
			if tag != "" && !strings.Contains(what, ":") {
				what += " (" + tag + ")"
			}
		}
		lines = append(lines, e.detailLines()...)
	}
	s := what
	if o.Callsign != "" {
		s += " " + o.Callsign
	}
	if r := route(o.Origin, o.Dest); r != "" {
		s += " " + r
	}
	if o.Info["time"] != "" { // these are held and delivered days late: say when it was written
		s += fmt.Sprintf(" at %s on %s %s", o.Info["time"], o.Info["day"], o.Info["month"])
	}
	return opsParsed{rep: o, engine: eng, summary: s, extra: lines, tail: tail}, true
}

func parseRep239(family, body string) (opsParsed, bool) {
	m := rep239Re.FindStringSubmatch(body)
	if m == nil {
		return opsParsed{}, false
	}
	num := func(s string) float64 { return atof(strings.ReplaceAll(strings.TrimSpace(s), " ", "0")) }
	hh, mm := atoi(m[6]), atoi(m[7])
	lat, lon := atof(m[9])/1000, num(m[11])/1000
	if m[8] == "S" {
		lat = -lat
	}
	if m[10] == "W" {
		lon = -lon
	}
	alt, tat, sat := atof(strings.TrimSpace(m[12]))*100, atof(strings.TrimSpace(m[13])), atof(strings.TrimSpace(m[14]))
	dir, kt := atof(strings.TrimSpace(m[15])), atof(strings.TrimSpace(m[16]))
	if hh > 23 || mm > 59 || lat > 90 || lon > 180 || dir > 360 {
		return opsParsed{}, false
	}
	o := OpsReport{Event: "REP239", Reg: m[1], Origin: m[17], Dest: m[18], Info: map[string]string{"type": family, "flight_number": m[2], "total_air_temp_c": fmt.Sprint(tat)}}
	if at, ok := eventTime(m[5]+m[3]+m[4], m[6]+m[7]+"00", true); ok {
		o.At = at.Format("2006-01-02T15:04:05Z07:00")
	}
	if m[19] != "" {
		o.Info["mach"] = m[19]
	}
	s := fmt.Sprintf("%s position report %s, %s", family, latlon(lat, lon), flightLevel(alt))
	if r := route(o.Origin, o.Dest); r != "" {
		s = fmt.Sprintf("%s position report %s %s, %s", family, r, latlon(lat, lon), flightLevel(alt))
	}
	extra := []string{fmt.Sprintf("wind %03.0f\u00b0/%.0fkt, %.0f\u00b0C (total air temperature %.0f\u00b0C)", dir, kt, sat, tat)}
	if m[19] != "" {
		extra = append(extra, "Mach "+m[19])
	}
	return opsParsed{rep: o, pos: &Pos{Lat: lat, Lon: lon, AltFt: &alt, Secs: float64(hh*3600 + mm*60), Basis: BasisDay, Minute: true}, wx: &Weather{WindDirDeg: &dir, WindKt: &kt, TempC: &sat}, summary: s, extra: extra, tail: m[1]}, true
}
