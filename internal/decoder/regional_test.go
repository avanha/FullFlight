package decoder

import (
	"math"
	"strings"
	"testing"
	"time"
)

// Real position reports from N410SY, an E175 flying OO3421, on label 32.
func TestRegionalPositionReport(t *testing.T) {
	r, o := alaska(t, "32", "P,E,2026-11-26 20:33:13,4540,70681,N 40.309 W 105.041,17096,325,029,-13,381,351,558,2044,")
	if r.Kind != KindOps || r.Pos == nil || r.Pos.Lat != 40.309 || r.Pos.Lon != -105.041 || r.Pos.AltFt == nil || *r.Pos.AltFt != 17096 {
		t.Fatalf("%v %+v", r.Kind, r.Pos)
	}
	if w := r.Wx; w == nil || *w.WindDirDeg != 325 || *w.WindKt != 29 || *w.TempC != -13 {
		t.Errorf("weather %+v", w)
	}
	if o.ETA != "2044" || o.Info["fuel_lb"] != "4540" || o.Info["weight_lb"] != "70681" || o.Info["ground_speed_kt"] != "381" || o.Info["tas_kt"] != "351" || o.Info["mach"] != "0.558" {
		t.Errorf("%+v", o)
	}
	if at := r.Pos.At(time.Date(2026, 11, 26, 20, 33, 14, 0, time.UTC)); !at.Equal(time.Date(2026, 11, 26, 20, 33, 13, 0, time.UTC)) {
		t.Errorf("placed at %v: it is timed to the second", at)
	}
	if want := "Airline position report 40.309N 105.041W, FL171, ETA 20:44Z"; r.Summary != want {
		t.Errorf("%q", r.Summary)
	}
	for _, line := range []string{"wind 325°/29kt, -13°C", "ground speed 381 kt, true airspeed 351 kt, Mach 0.558", "fuel 4,540 lb, gross weight 70,681 lb"} {
		if !strings.Contains(r.Text, line) {
			t.Errorf("%q missing from %q", line, r.Text)
		}
	}
	// the airline is the one of the flight airframes.io tagged it with
	if r, _ := Decode(Message{Label: "32", Text: "P,E,2026-11-26 20:33:13,4540,70681,N 40.309 W 105.041,17096,325,029,-13,381,351,558,2044,", Flight: "OO3421"}); !strings.HasPrefix(r.Summary, "SkyWest position report") {
		t.Errorf("%q", r.Summary)
	}
	// on the ground the weight is blank, and the time of arrival may be
	r, o = alaska(t, "32", "P,E,2026-11-20 04:18:24,10220,     ,N 37.627 W 122.370,326,334,010,13,154,161,245,0317,")
	if r.Kind != KindOps || r.Pos == nil || r.Pos.Lat != 37.627 || *r.Pos.AltFt != 326 || o.ETA != "0317" || o.Info["weight_lb"] != "" || strings.Contains(r.Text, "gross weight") || !strings.Contains(r.Text, "fuel 10,220 lb") {
		t.Errorf("blank weight: %v %+v %q", r.Kind, o, r.Text)
	}
	r, o = alaska(t, "32", "P,E,2026-11-20 17:02:59,4950,69243,N 34.547 W 117.104,27076,264,061,-37,428,378,632,    ,")
	if r.Kind != KindOps || o.ETA != "" || r.Summary != "Airline position report 34.547N 117.104W, FL271" {
		t.Errorf("blank arrival time: %v %+v %q", r.Kind, o, r.Summary)
	}
	for _, bad := range []string{
		"P,E,2026-11-26 20:33:13,4540,70681,N 40.309 W 105.041,17096,325,029,-13,381,351,558,2560,", // no such time of arrival
		"P,E,2026-11-26 25:33:13,4540,70681,N 40.309 W 105.041,17096,325,029,-13,381,351,558,2044,", // no such time
		"P,E,2026-11-26 20:33:13,4540,70681,N 40.309 W 105.041,17096,325,029,-13,381,351,558",       // cut short
		"Q,E,2026-11-26 20:33:13,4540,70681,N 40.309 W 105.041,17096,325,029,-13,381,351,558,2044,",
	} {
		if r, _ := Decode(Message{Label: "32", Text: bad}); r.Kind == KindOps {
			t.Errorf("read %q as %q", bad, r.Summary)
		}
	}
}

// What the fields are was worked out from the reports themselves: the ground speed is how fast the position moves, and the wind is what
// makes it differ from the true airspeed. Two reports of a flight into San Diego, two minutes apart at 35,000 ft.
func TestRegionalPositionReportsAgreeWithEachOther(t *testing.T) {
	a, _ := Decode(Message{Label: "32", Text: "P,E,2026-11-26 01:44:39,5460,64436,N 34.705 W 118.657,34997,353,094,-50,521,430,738,0216,"})
	b, _ := Decode(Message{Label: "32", Text: "P,E,2026-11-26 01:46:39,5350,64326,N 34.450 W 118.503,34997,352,087,-48,508,429,732,0216,"})
	if a.Pos == nil || b.Pos == nil {
		t.Fatal("not read")
	}
	r := math.Pi / 180
	dLat, dLon := (b.Pos.Lat-a.Pos.Lat)*60, (b.Pos.Lon-a.Pos.Lon)*60*math.Cos(a.Pos.Lat*r)
	nm := math.Hypot(dLat, dLon)
	kt := nm / ((b.Pos.Secs - a.Pos.Secs) / 3600)
	if math.Abs(kt-515) > 12 { // 521 then 508 knots: the mean
		t.Errorf("the track covers %.0f kt between them", kt)
	}
	// tailwind: 94 kt from 353 degrees on a track of about 150 is 80-odd kt behind it, which is the ground speed less the true airspeed (521 - 430)
	track := math.Mod(math.Atan2(dLon, dLat)/r+360, 360)
	tail := 94 * math.Cos((353-track+180)*r)
	if math.Abs(tail-(521-430)) > 15 {
		t.Errorf("track %.0f, a tailwind of %.0f against %d", track, tail, 521-430)
	}
	// and the Mach number is the true airspeed at that temperature: 430 kt at -50 C
	if m := 430 / (38.967854 * math.Sqrt(273.15-50)); math.Abs(m-0.738) > 0.01 {
		t.Errorf("Mach %.3f", m)
	}
}
