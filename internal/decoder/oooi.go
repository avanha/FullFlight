package decoder

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The out, off, on and in times of a flight (OOOI) on labels QP, QQ, QR and QS, which three airlines were heard sending, each writing what follows
// the first part its own way. The first part is the flight's origin, its destination and the time (hhmm) of the event:
//
//	QP  KLAXKDEN1943 178     ,,                 left the gate; the fuel on board in hundreds of pounds (Frontier's)
//	QQ  KLAXKDEN2005 176,220112                 took off, fuel, and the time of arrival (hhmmss)
//	QR  KDENKLAX1830 145,                       landed, fuel
//	QS  KDENKLAX1839 143 NO                     at the gate, fuel (the NO is not known)
//	QQ  KLAXNFFN0715FI 0811/DD 24/FOB 0705/ETA 1737     Fiji Airways': the flight, the day, the fuel in hundreds of kg, the time of arrival
//	QR  KCLTKBOS1358OS KBOS /FUL0199/APH 0137142        (the third airline's: its tail is not read)
//
// The Frontier fuel was checked against the fuel in its position reports (176 at takeoff, 173 two minutes after it) and the ground's reply to the
// gate message ("PREVIOUS FLT IN AT: 101839 / FUEL ON BOARD WAS 14300", and 143 at 18:39); Fiji's is in the unit its other reports are (see
// details.md). Read from samples, not a specification.
var (
	oooiRe    = regexp.MustCompile(`^([A-Z]{4})([A-Z]{4})(\d{4})(.*)$`)
	oooiFuel  = regexp.MustCompile(`^ (\d{3,4})(?:[ ,]|$)`)
	oooiETA6  = regexp.MustCompile(`^[^,]*,(\d{6})`)
	oooiFiji  = regexp.MustCompile(`FI (\d{4})/DD (\d{2})(?:/FOB (\d{4}))?(?:/ETA (\d{4}))?`)
	oooiEvent = map[string][2]string{"QP": {"OUT", "left the gate"}, "QQ": {"OFF", "took off"}, "QR": {"ON", "landed"}, "QS": {"IN", "reached the gate"}}
)

func parseOOOI(label, text string) (opsParsed, bool) {
	ev, ok := oooiEvent[label]
	m := oooiRe.FindStringSubmatch(strings.TrimSpace(strings.ReplaceAll(text, "\r", "")))
	if !ok || m == nil || hhmm(m[3]) == "" {
		return opsParsed{}, false
	}
	o := OpsReport{Event: ev[0], Origin: m[1], Dest: m[2], Info: map[string]string{}}
	switch ev[0] {
	case "OUT":
		o.Out = m[3]
	case "OFF":
		o.Off = m[3]
	case "ON":
		o.On = m[3]
	default:
		o.In = m[3]
	}
	var fuel string
	if f := oooiFiji.FindStringSubmatch(m[4]); f != nil {
		o.Airline = "Fiji Airways"
		o.Callsign, o.Flight = "FJI"+strconv.Itoa(atoi(f[1])), "FJ"+strconv.Itoa(atoi(f[1])) // (Fiji is not in the airline table)
		o.Info["day"] = f[2]
		if f[3] != "" {
			o.Info["fuel_hundreds_kg"] = f[3]
			fuel = ", fuel " + tonnes(atoi(f[3]))
		}
		if hhmm(f[4]) != "" {
			o.ETA = f[4]
		}
	} else if f := oooiFuel.FindStringSubmatch(m[4]); f != nil {
		o.Info["fuel_lb"] = fmt.Sprint(atoi(f[1]) * 100)
		fuel = fmt.Sprintf(", fuel %s lb", groupThousands(atoi(f[1])*100))
		if e := oooiETA6.FindStringSubmatch(m[4]); e != nil && hhmm(e[1][:4]) != "" {
			o.ETA = e[1][:4]
		}
	}
	summary := fmt.Sprintf("%s %s %s at %s%s", reportStart(o), ev[1], route(o.Origin, o.Dest), hmZ(m[3]), fuel)
	if o.ETA != "" {
		summary += ", ETA " + hmZ(o.ETA)
	}
	return opsParsed{rep: o, summary: summary, ownTimes: true}, true
}
