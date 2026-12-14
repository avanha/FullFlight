package decoder

import (
	"strings"
	"testing"
)

// The out, off, on and in messages of three airlines, from N676FR (Frontier's, fuel in hundreds of pounds), Fiji Airways' C880A8 (hundreds of kg)
// and a third airline's, whose tail is not read.
func TestOOOI(t *testing.T) {
	for _, c := range []struct{ label, text, want string }{
		{"QP", "KLAXKDEN1943 178     ,,", "Airline left the gate KLAX→KDEN at 19:43Z, fuel 17,800 lb"},
		{"QQ", "KLAXKDEN2005 176,220112", "Airline took off KLAX→KDEN at 20:05Z, fuel 17,600 lb, ETA 22:01Z"},
		{"QR", "KDENKLAX1830 145,", "Airline landed KDEN→KLAX at 18:30Z, fuel 14,500 lb"},
		{"QS", "KDENKLAX1839 143 NO", "Airline reached the gate KDEN→KLAX at 18:39Z, fuel 14,300 lb"},
		{"QQ", "KLAXNFFN0715FI 0811/DD 24/FOB 0705/ETA 1737", "Fiji Airways took off KLAX→NFFN at 07:15Z, fuel 70.5 t, ETA 17:37Z"},
		{"QR", "NFFNYSSY0110FI 0911/DD 24/FOB 0128", "Fiji Airways landed NFFN→YSSY at 01:10Z, fuel 12.8 t"},
		{"QP", "YSSYNFFN02550308     FI 0910/DD 25", "Fiji Airways left the gate YSSY→NFFN at 02:55Z"},
		{"QR", "KCLTKBOS1358OS KBOS /FUL0199/APH 0137142", "Airline landed KCLT→KBOS at 13:58Z"},
	} {
		r, err := Decode(Message{Label: c.label, Text: c.text})
		if err != nil {
			t.Fatal(err)
		}
		if r.Kind != KindOps || r.Summary != c.want {
			t.Errorf("%s %q: %v %q", c.label, c.text, r.Kind, r.Summary)
		}
	}
	r, _ := Decode(Message{Label: "QQ", Text: "KLAXNFFN0715FI 0811/DD 24/FOB 0705/ETA 1737"})
	if o, _ := r.Fields["ops"].(OpsReport); o.Off != "0715" || o.ETA != "1737" || o.Flight != "FJ811" || o.Origin != "KLAX" {
		t.Errorf("%+v", o)
	}
	// the airline of the flight airframes.io tagged it with names a report that does not
	if r, _ := Decode(Message{Label: "QQ", Text: "KLAXKDEN2005 176,220112", Flight: "F91234"}); !strings.Contains(r.Summary, "took off KLAX→KDEN") {
		t.Errorf("%q", r.Summary)
	}
	// a time that is not one is not read
	if r, _ := Decode(Message{Label: "QQ", Text: "KLAXKDEN2575 176,220112"}); r.Kind == KindOps {
		t.Errorf("a time of 25:75 read")
	}
}

// Frontier's takeoff and landing data (label 31 and 33), a landing data request, and the figures that agree with the position reports.
func TestTakeoffAndLandingData(t *testing.T) {
	tod := "KLAX T/O DATA\r\nFLT  4346  RLS  2  1937Z\r\nPAX  218  203 AD / 15 CH\r\n      FOB          17600\r\nTOCG /TOW  21.8 / 173246\r\n \r\nKLAX 25R         DT H251\r\nFLEX - PACKS ON\r\n \r\nV1 155  FL/THS   1/UP1.8\r\nVR 155          52C FLEX\r\nV2 156          EO  1128\r\n"
	r, _ := Decode(Message{Label: "31", Text: tod})
	if r.Kind != KindOps || r.Summary != "KLAX takeoff data, flight 4346, takeoff weight 173,246 lb, runway 25R" {
		t.Fatalf("%v %q", r.Kind, r.Summary)
	}
	for _, line := range []string{"released at 19:37Z", "runway 25R: V1 155, VR 155, V2 156, flex 52°C", "fuel 17,600 lb", "218 passengers (203 adults, 15 children)"} {
		if !strings.Contains(r.Text, line) {
			t.Errorf("%q missing from %q", line, r.Text)
		}
	}
	ldg := "KMIA LDG DATA\r\nFLIGHT    LDW       TIME\r\n1520      157.0    0117Z\r\nWIND      OAT C      QNH\r\n117/03      26     30.09\r\n \r\nKMIA 09/12          9749\r\nPACKS ON       \r\n"
	r, _ = Decode(Message{Label: "33", Text: ldg})
	if r.Summary != "KMIA landing data, flight 1520, landing weight 157,000 lb, runway 09" || !strings.Contains(r.Text, "wind 117/03, 26°C, QNH 30.09") {
		t.Errorf("%q / %q", r.Summary, r.Text)
	}
	r, _ = Decode(Message{Label: "33", Text: "LDR01,6,J,13,KLAS,KIAH,26R/,26L/,,,,,0,08,,08,,5,0,0,0,0,,,,,170.0,"})
	if want := "Airline landing data request KLAS→KIAH, runways 26R, 26L, landing weight 170,000 lb"; r.Summary != want {
		t.Errorf("%q", r.Summary)
	}
	// a block with neither header is left alone, as is Cathay's label 31
	if r, _ := Decode(Message{Label: "31", Text: "ZONE 4    45\r\nREMARKS\r\nCAUTION - ZFW LESS"}); r.Kind == KindOps {
		t.Errorf("a later block read as takeoff data")
	}
}
