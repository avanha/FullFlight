package decoder

import (
	"strings"
	"testing"
	"time"
)

// Real messages from N956AK, an Alaska Airlines 737, checked against its ADS-B track and its landing.

func alaska(t *testing.T, label, text string) (Result, OpsReport) {
	t.Helper()
	r, err := Decode(Message{Label: label, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	o, _ := r.Fields["ops"].(OpsReport)
	return r, o
}

func TestAlaskaMovementReports(t *testing.T) {
	r, o := alaska(t, "80", "1101 OFFRP  1388/31 KBUR/KSEA .N956AK\r\n/OUT 1744/OFF 1804/FOB 0172/ETA 2004/CAB 1739/OIL 1748/AFT     /CARGO 1728/SRVC     ")
	if r.Kind != KindOps || o.Flight != "AS1388" || o.Origin != "KBUR" || o.Dest != "KSEA" || r.Identity.Tail != "N956AK" || o.Out != "1744" || o.Off != "1804" || o.ETA != "2004" {
		t.Errorf("OFFRP: %v %+v %q", r.Kind, o, r.Summary)
	}
	r, o = alaska(t, "80", "1201 ONRP   0670/01 KLAX/KPDX .N956AK\r\n/ON  2016/FOB 0087")
	if r.Kind != KindOps || o.Flight != "AS670" || o.Origin != "KLAX" || o.Dest != "KPDX" || o.On != "2016" {
		t.Errorf("ONRP: %v %+v", r.Kind, o)
	}
	r, o = alaska(t, "80", "3701 INRANG 1614/31 KSEA/KLAX .N956AK\r\n/ETA 0154")
	if r.Kind != KindOps || o.Flight != "AS1614" || o.Origin != "KSEA" || o.Dest != "KLAX" || o.ETA != "0154" {
		t.Errorf("INRANG: %v %+v", r.Kind, o)
	}
	r, o = alaska(t, "80", "1701 FAROUT 0649/01 KPDX/KBUR .N956AK\r\n/OUT 2307/FAROUT 230947/FOB 0156")
	if r.Kind != KindOps || o.Flight != "AS649" || o.Origin != "KPDX" || o.Dest != "KBUR" || o.Out != "2307" || o.Off != "" {
		t.Errorf("FAROUT: %v %+v", r.Kind, o)
	}
}

func TestAlaskaTakeoffAndPerformanceReports(t *testing.T) {
	r, o := alaska(t, "H1", "B44B\r\nN956AK    21388KBURKSEATO311026180429\r\n2201 61560A91460A915BCG3B-L200-0003\r\n   758 1669119411850183  263  243153040\r\nPRI   -3OFFOFFOFFAUTOAUTOCLOSEDON ON \r\n   770 983 9510150  330  345\r\n 9278 9281 928")
	if r.Kind != KindOps || o.Flight != "AS1388" || o.Origin != "KBUR" || o.Dest != "KSEA" || o.OffAt != "2026-10-31T18:04:29Z" || r.Identity.Tail != "N956AK" {
		t.Errorf("takeoff: %v %+v", r.Kind, o)
	}
	r, o = alaska(t, "H1", "B03A     \r\nAPM     N956AK          ASA557  PHNLKLAX301026021414,737789     ,BCG3BL2000003,.791,,467.5,268.7,,,-14.43,,,35016,,,154922,,,2569,2546,,, 86.86, 86.80,,, 1.9,519.2,,,0,0,,0,0,,0,0,0,0,0,0,,, 22.1")
	if r.Kind != KindOps || o.Event != "APM" || o.Flight != "AS557" || o.Callsign != "ASA557" || o.Origin != "PHNL" || o.Dest != "KLAX" || o.At != "2026-10-30T02:14:14Z" || o.Airline != "Alaska" {
		t.Errorf("performance report: %v %+v", r.Kind, o)
	}
}

// The ABS position report: the longitude and the time and altitude run together, and the report was delivered a day late.
func TestAlaskaPositionReport(t *testing.T) {
	r, o := alaska(t, "H1", "ABS001DA_N956AK  KSEAKMCO271\r\n 46962-1197061642030855-483278032XA0/9W0190230000--\r\n")
	if r.Kind != KindOps || o.Origin != "KSEA" || o.Dest != "KMCO" || r.Identity.Tail != "N956AK" || r.Pos == nil || r.Pos.Lat != 46.962 || r.Pos.Lon != -119.706 || *r.Pos.AltFt != 30855 {
		t.Fatalf("%v %+v %+v", r.Kind, o, r.Pos)
	}
	if w := r.Wx; w == nil || *w.TempC != -48 || *w.WindDirDeg != 278 || *w.WindKt != 32 {
		t.Errorf("weather %+v", w)
	}
	if at := r.Pos.At(time.Date(2026, 10, 30, 5, 51, 30, 0, time.UTC)); !at.Equal(time.Date(2026, 10, 29, 16, 42, 30, 0, time.UTC)) {
		t.Errorf("placed at %v", at)
	}
}

// The same report from WestJet's C-FZWS: its text does not say whose it is (nor, in the registration field, what the registration is, "C"),
// so the airline is the one of the flight airframes.io tagged it with, and the report is not Alaska's.
func TestTheABSPositionReportIsNamedForTheFlightItWasTaggedWith(t *testing.T) {
	text := "ABS001DA_C       CYWGMMPR813\r\n 39851-1043152032033999-558347058XA0IH-0190250000--\r\n"
	for flight, want := range map[string]string{"WS2450": "WestJet position report CYWG", "AS0485": "Alaska position report CYWG", "": "Airline position report CYWG"} {
		r, err := Decode(Message{Label: "H1", Text: text, Flight: flight})
		if err != nil || r.Kind != KindOps || !strings.HasPrefix(r.Summary, want) {
			t.Errorf("tagged %q: %v %q", flight, err, r.Summary)
		}
		if r.Identity.Tail != "" {
			t.Errorf("a registration of %q: %q", "C", r.Identity.Tail)
		}
		if o, _ := r.Fields["ops"].(OpsReport); o.Origin != "CYWG" || o.Dest != "MMPR" || r.Pos == nil || r.Pos.Lat != 39.851 || r.Pos.Lon != -104.315 {
			t.Errorf("%+v %+v", o, r.Pos)
		}
	}
}

// The other phase reports of the same family (first lines only): climb, cruise, descent, approach, power-up, and United's, whose flight field
// is not a flight number.
func TestBoeingPhaseReports(t *testing.T) {
	for _, c := range []struct {
		text, event, flight, origin, dest, at, summary string
	}{
		{"B31AN956AK    1346 KSEAKMCOCL271026162545128810606\r\nB0A91460A915BCG3B-L200-0003", "CL", "AS1346", "KSEA", "KMCO", "2026-10-27T16:25:45Z", "Alaska AS1346 climb report KSEA→KMCO at 16:25:45Z"},
		{"B43B\r\nN956AK    2419 KMCOKSEAER271026232848\r\n3537186260A91460A915BCG3B-L200-0003", "ER", "AS2419", "KMCO", "KSEA", "2026-10-27T23:28:48Z", "Alaska AS2419 cruise report KMCO→KSEA at 23:28:48Z"},
		{"B07B\r\n4N985AK 2973753 MMPRKSFODC231126052222\r\n3819299160B32660B338BCG3B-L200-0003", "DC", "", "MMPR", "KSFO", "2026-11-23T05:22:22Z", "Alaska descent report MMPR→KSFO at 05:22:22Z"},
		{"B09B\r\nN956AK    1649 KPDXKBURPO011126230019\r\n2177 51860A91400000-BCG3B-L200", "PO", "AS1649", "KPDX", "KBUR", "2026-11-01T23:00:19Z", "Alaska AS1649 PO report KPDX→KBUR at 23:00:19Z"},
		{"B39B\r\nN17362   1951684KFLLKLAXCL301026190415\r\n2177 51860A91400000-BCG3B-L200", "CL", "", "KFLL", "KLAX", "2026-10-30T19:04:15Z", "Airline climb report KFLL→KLAX at 19:04:15Z"},
	} {
		r, o := alaska(t, "H1", c.text)
		if r.Kind != KindOps || o.Event != c.event || o.Flight != c.flight || o.Origin != c.origin || o.Dest != c.dest || o.At != c.at || r.Summary != c.summary {
			t.Errorf("%s: %v %+v %q", c.event, r.Kind, o, r.Summary)
		}
	}
	// text that merely starts like one is not read
	if r, _ := alaska(t, "H1", "B09B\r\nN956AK    1649 KPDXKBURXX011126230019\r\n2177"); r.Kind == KindOps {
		t.Errorf("an unknown code without the report's own marker was read: %q", r.Summary)
	}
}
