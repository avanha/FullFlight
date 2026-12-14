package decoder

import (
	"math"
	"strings"
	"testing"
)

// Real position reports from N676FR (an A321neo), which sends each on labels 21 and 22 a second apart.
func TestFrontierPositionReports(t *testing.T) {
	for _, c := range []struct {
		label, text, summary string
	}{
		{"21", "POSN 39.888W104.815,  70,195024,11119,32830,  23,-17,195730,KDEN", "Airline position report 39.888N 104.815W, FL111, to KDEN, ETA 19:57Z"},
		{"22", "N 395316W1044854,-------,195024,11119, ,      , ,M 17,32830  23,  70,", "Airline position report 39.888N 104.815W, FL111"},
	} {
		r, err := Decode(Message{Label: c.label, Text: c.text})
		if err != nil {
			t.Fatal(err)
		}
		if r.Kind != KindOps || r.Summary != c.summary || r.Pos == nil || math.Abs(r.Pos.Lat-39.888) > 0.001 || math.Abs(r.Pos.Lon+104.815) > 0.001 || *r.Pos.AltFt != 11119 || r.Pos.Secs != 19*3600+50*60+24 {
			t.Fatalf("%s: %v %q %+v", c.label, r.Kind, r.Summary, r.Pos)
		}
		if w := r.Wx; w == nil || *w.WindDirDeg != 328 || *w.WindKt != 23 || *w.TempC != -17 {
			t.Errorf("%s: weather %+v", c.label, w)
		}
		for _, line := range []string{"wind 328°/23 kt, -17°C", "fuel 7,000 lb"} {
			if !strings.Contains(r.Text, line) {
				t.Errorf("%s: %q missing from %q", c.label, line, r.Text)
			}
		}
	}
	// zeros written as spaces: a wind from 001°, and a longitude of two digits; a positive temperature has no sign, and may be blank
	r, _ := Decode(Message{Label: "21", Text: "POSN 39.600W119.396, 118,182318,36047,  176,  48,-59,193524,KPDX"})
	if r.Wx == nil || *r.Wx.WindDirDeg != 1 || *r.Wx.WindKt != 48 || r.Pos == nil || r.Pos.Lon != -119.396 {
		t.Errorf("wind from 001: %+v", r.Wx)
	}
	r, _ = Decode(Message{Label: "21", Text: "POSN 33.022W 97.071,  75,010330,2370,18775,  36, 13,010636,KDFW"})
	if r.Wx == nil || *r.Wx.TempC != 13 || *r.Wx.WindDirDeg != 187 || r.Pos == nil || r.Pos.Lon != -97.071 {
		t.Errorf("two digit longitude: %+v", r.Wx)
	}
	r, _ = Decode(Message{Label: "22", Text: "N 324601W 971312,-------,025354,10022, ,      , ,,24165  23, 210,"})
	if r.Kind != KindOps || r.Pos == nil || r.Wx == nil || r.Wx.TempC != nil || r.Pos.Lon > -97.2 || r.Pos.Lon < -97.3 {
		t.Errorf("no temperature: %v %+v", r.Kind, r.Pos)
	}
	// the airline of the flight airframes.io tagged it with
	if r, _ := Decode(Message{Label: "21", Text: "POSN 39.888W104.815,  70,195024,11119,32830,  23,-17,195730,KDEN", Flight: "F91234"}); !strings.Contains(r.Summary, "position report") {
		t.Errorf("%q", r.Summary)
	}
	// Southwest's label 22 is still read
	if r, _ := Decode(Message{Label: "22", Text: "OFF02\nKMDW,KLAS,1820,29.0"}); r.Kind != KindOps || r.Pos != nil || !strings.Contains(r.Summary, "took off") {
		t.Errorf("Southwest's takeoff: %v %q", r.Kind, r.Summary)
	}
}
