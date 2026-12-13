package decoder

import (
	"strings"
	"testing"
	"time"
)

// Cathay Pacific's movement messages, from B-LRM's and 780AA4's flights.
func TestCathayMovementReports(t *testing.T) {
	for _, c := range []struct {
		label, text, summary string
		event, at            string
	}{
		{"11", "OUT,V01,CX 110 20261104 1,YSSY,VHHH,2140,2133,2140,  591", "Cathay Pacific CX110 left the gate YSSY→VHHH at 21:33Z (scheduled 21:40Z, 7 minutes early)", "OUT", "2026-11-04T21:33:00Z"},
		{"12", "OFF,V01,CX 110 20261104 1,YSSY,VHHH,2140,2206,0638,  583", "Cathay Pacific CX110 took off YSSY→VHHH at 22:06Z (scheduled 21:40Z, 26 minutes late)", "OFF", "2026-11-04T22:06:00Z"},
		{"12", "M20ACX0561OFF,V01,CX 561 20261026 1,RJBB,VHHH,0756,0816,1133,  243", "Cathay Pacific CX561 took off RJBB→VHHH at 08:16Z (scheduled 07:56Z, 20 minutes late)", "OFF", "2026-10-26T08:16:00Z"},
		// a departure after midnight UTC is on the next day
		{"12", "OFF,V01,CX 884 20261104 1,VHHH,YSSY,2340,0010,0900,  500", "Cathay Pacific CX884 took off VHHH→YSSY at 00:10Z (scheduled 23:40Z, 30 minutes late)", "OFF", "2026-11-05T00:10:00Z"},
		{"13", "ONE,V01,CX 111 20261103 1,VHHH,YSSY,1952,  135", "Cathay Pacific CX111 landed VHHH→YSSY at 19:52Z", "ONE", ""},
		{"31", "ETA,V01,CX 259 20261025 1,VHHH,EGCC,0709,  122", "Cathay Pacific CX259 arrives VHHH→EGCC at 07:09Z", "ETA", ""},
	} {
		r, o := alaska(t, c.label, c.text)
		if r.Kind != KindOps || r.Summary != c.summary || o.Event != c.event || o.At != c.at || o.Info["fuel"] == "" {
			t.Errorf("%.40q: %v %q %+v", c.text, r.Kind, r.Summary, o)
		}
		if c.event == "OFF" && o.OffAt != o.At {
			t.Errorf("a takeoff is a departure time: %+v", o)
		}
	}
	// the text says each time once: the late departure and the ETA, and the fuel with its guessed unit
	if r, _ := Decode(Message{Label: "12", Text: "OFF,V01,CX 879 20261213 1,KSFO,VHHH,1928,1947,1025,  986"}); r.Text != "Cathay Pacific CX879 took off KSFO→VHHH at 19:47Z (scheduled 19:28Z, 19 minutes late)\nETA 10:25Z+1\nfuel 98.6 t" {
		t.Errorf("%q", r.Text)
	}
	if r, _ := Decode(Message{Label: "12", Text: "OFF,V01,CX 884 20261104 1,VHHH,YSSY,2340,0010,0900,  500"}); strings.Contains(r.Text, "+1") {
		t.Errorf("an ETA later on the clock than the departure is the same day: %q", r.Text)
	}
	if _, o := alaska(t, "12", "OFF,V01,CX 110 20261104 1,YSSY,VHHH,2140,2206,0638,  583"); o.Flight != "CX110" || o.Callsign != "CPA110" || o.Origin != "YSSY" || o.Dest != "VHHH" || o.ETA != "0638" {
		t.Errorf("%+v", o)
	}
	// the link's own messages on the same labels are left alone
	for _, text := range []string{"I11,V01,01,NOT\r", "I22,V01,CX 372 20261106 1", "GDR,V01,-----------------,----,----,0705,  419", "OFF,V01,CX 110 20261104 1,YSSY,VHHH,2540,2206,0638,  583"} {
		if r, _ := Decode(Message{Label: "12", Text: text}); r.Kind == KindOps {
			t.Errorf("read %q as %q", text, r.Summary)
		}
	}
}

// WestJet's position report on label 12 and its arrival time on label Q2, from C-FZWS.
func TestWestJetPositionAndArrivalTime(t *testing.T) {
	r, o := alaska(t, "12", "N 49.312,W 94.462,34000,160915, 108,.C-FZWS,1640")
	if r.Kind != KindOps || r.Pos == nil || r.Pos.Lat != 49.312 || r.Pos.Lon != -94.462 || *r.Pos.AltFt != 34000 || r.Identity.Tail != "C-FZWS" || o.ETA != "1640" || o.Info["fuel"] != "108" {
		t.Fatalf("%v %+v %+v", r.Kind, r.Pos, o)
	}
	if at := r.Pos.At(time.Date(2026, 11, 26, 16, 9, 17, 0, time.UTC)); !at.Equal(time.Date(2026, 11, 26, 16, 9, 15, 0, time.UTC)) {
		t.Errorf("placed at %v", at)
	}
	if r.Summary != "Airline position report 49.312N 94.462W, FL340, ETA 16:40Z" {
		t.Errorf("%q", r.Summary)
	}
	if r, _ := Decode(Message{Label: "12", Text: "N 38.865,W104.699,34000,203935, 242,.C-FZWS,2321", Flight: "WS2450"}); r.Pos == nil || r.Pos.Lon != -104.699 || !strings.HasPrefix(r.Summary, "WestJet position report 38.865N 104.699W") {
		t.Errorf("no space after the W: %v %q", r.Pos, r.Summary)
	}
	r, o = alaska(t, "Q2", "   1640 104/DS CYWG")
	if r.Kind != KindOps || o.Dest != "CYWG" || o.ETA != "1640" || o.Info["fuel"] != "104" || r.Summary != "Airline arrival time CYWG, ETA 16:40Z, fuel 104" {
		t.Errorf("%v %+v %q", r.Kind, o, r.Summary)
	}
	if r, _ := Decode(Message{Label: "12", Text: "N 49.312,W 94.462,34000,251915, 108,.C-FZWS,1640"}); r.Kind == KindOps {
		t.Errorf("no such time: %q", r.Summary)
	}
}
