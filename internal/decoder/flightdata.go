package decoder

import (
	"fmt"
	"regexp"
	"strings"
)

// The takeoff data and landing data an airline's ground system sends a crew (read from N676FR, an A321neo: label 31 for takeoff, 33 for landing).
// They are plain text, sent in blocks that a station may hear one at a time, so a block that does not hold a figure leaves it out.
//
//	KLAX T/O DATA                      FLT  4346  RLS  2  1937Z      the flight, the release and its time
//	PAX  218  203 AD / 15 CH           FOB 17600, TOCG /TOW  21.8 / 173246, the fuel and takeoff weight in pounds
//	KLAX 25R         DT H251           the first runway, then V1 155, VR 155, V2 156, and the flex temperature (52C FLEX)
//
//	KMIA LDG DATA                      FLIGHT 1520, LDW 157.0 (thousands of pounds), the time, the wind, OAT (C) and QNH
//	KMIA 09/12          9749           the runways; MLDW 174.6S is the most it may land at
//
// and the crew's request for it on label 33, `LDR01,6,J,08,KDEN,KMIA,09/12 ,12/09 ,,,,,0,07,,07,,5,0,0,0,0,,,,,157.0,`: the origin and destination, the
// two runways, and the weight it expects to land at (157.0, the figure the reply gives as LDW).
var (
	todHeadRe = regexp.MustCompile(`^([A-Z]{4}) T/O DATA`)
	ldgHeadRe = regexp.MustCompile(`^([A-Z]{4}) LDG DATA`)
	ldrRe     = regexp.MustCompile(`^LDR\d{2},\d,[A-Z],\d+,([A-Z]{4}),([A-Z]{4}),([^,]*),([^,]*),.*?,(\d+\.\d),$`)
	todFlt    = regexp.MustCompile(`FLT\s+(\d+)\s+RLS\s+\d+\s+(\d{4})Z`)
	todTOW    = regexp.MustCompile(`TOCG /TOW\s+[\d.]+ / (\d+)`)
	todFOB    = regexp.MustCompile(`\n\s+FOB\s+(\d{4,6})\n`)
	todPax    = regexp.MustCompile(`PAX\s+(\d+)\s+(\d+) AD / (\d+) CH`)
	todRwy    = regexp.MustCompile(`\n[A-Z]{4} (\d{2}[LRC]?)\s+DT`)
	todV      = regexp.MustCompile(`V1 (\d+)[^\n]*\nVR (\d+)\s+(\d+)C FLEX\nV2 (\d+)`)
	ldgFlt    = regexp.MustCompile(`FLIGHT\s+LDW\s+TIME\s*\n(\d+)\s+([\d.]+)\s+(\d{4})Z`)
	ldgWx     = regexp.MustCompile(`WIND\s+OAT C\s+QNH\s*\n(\d{3}/\d{2})\s+(-?\d+)\s+([\d.]+)`)
	ldgRwy    = regexp.MustCompile(`\n[A-Z]{4} (\d{2}[LRC]?)/`)
)

func parseTakeoffData(text string) (opsParsed, bool) {
	t := strings.ReplaceAll(text, "\r", "")
	h := todHeadRe.FindStringSubmatch(t)
	if h == nil {
		return opsParsed{}, false
	}
	o := OpsReport{Event: "TOD", Origin: h[1], Info: map[string]string{}}
	summary := h[1] + " takeoff data"
	var extra []string
	if f := todFlt.FindStringSubmatch(t); f != nil {
		summary += ", flight " + f[1]
		o.Info["flight_no"] = f[1]
		extra = append(extra, fmt.Sprintf("released at %s", hmZ(f[2])))
	}
	if w := todTOW.FindStringSubmatch(t); w != nil {
		summary += fmt.Sprintf(", takeoff weight %s lb", groupThousands(atoi(w[1])))
	}
	if r := todRwy.FindStringSubmatch(t); r != nil {
		summary += ", runway " + r[1]
		if v := todV.FindStringSubmatch(t); v != nil {
			extra = append(extra, fmt.Sprintf("runway %s: V1 %s, VR %s, V2 %s, flex %s°C", r[1], v[1], v[2], v[4], v[3]))
		}
	}
	if f := todFOB.FindStringSubmatch(t); f != nil {
		extra = append(extra, fmt.Sprintf("fuel %s lb", groupThousands(atoi(f[1]))))
		o.Info["fuel_lb"] = f[1]
	}
	if p := todPax.FindStringSubmatch(t); p != nil {
		extra = append(extra, fmt.Sprintf("%s passengers (%s adults, %s children)", p[1], p[2], p[3]))
	}
	return opsParsed{rep: o, summary: summary, extra: extra, ownTimes: true, uplink: true}, true
}

func parseLandingData(text string) (opsParsed, bool) {
	t := strings.ReplaceAll(text, "\r", "")
	if m := ldrRe.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
		o := OpsReport{Event: "LDR", Origin: m[1], Dest: m[2], Info: map[string]string{"landing_weight_klb": m[5]}}
		runways := strings.TrimRight(strings.TrimSpace(m[3]), "/") + ", " + strings.TrimRight(strings.TrimSpace(m[4]), "/")
		if strings.Trim(runways, ", ") == "" {
			runways = ""
		} else {
			runways = ", runways " + runways
		}
		return opsParsed{rep: o, summary: fmt.Sprintf("%s landing data request %s%s, landing weight %s lb", reportStart(o), route(o.Origin, o.Dest), runways, groupThousands(int(atof(m[5])*1000))), ownTimes: true}, true
	}
	h := ldgHeadRe.FindStringSubmatch(t)
	if h == nil {
		return opsParsed{}, false
	}
	o := OpsReport{Event: "LDG", Dest: h[1], Info: map[string]string{}}
	summary := h[1] + " landing data"
	var extra []string
	if f := ldgFlt.FindStringSubmatch(t); f != nil {
		summary += ", flight " + f[1] + fmt.Sprintf(", landing weight %s lb", groupThousands(int(atof(f[2])*1000)))
		extra = append(extra, "at "+hmZ(f[3]))
	}
	if r := ldgRwy.FindStringSubmatch(t); r != nil {
		summary += ", runway " + r[1]
	}
	if w := ldgWx.FindStringSubmatch(t); w != nil {
		extra = append(extra, fmt.Sprintf("wind %s, %s°C, QNH %s", w[1], w[2], w[3]))
	}
	return opsParsed{rep: o, summary: summary, extra: extra, ownTimes: true, uplink: true}, true
}
