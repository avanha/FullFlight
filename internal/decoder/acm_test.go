package decoder

import (
	"strings"
	"testing"
)

// Real aircraft condition monitoring reports (Air France, KLM, Air Canada), a position report from TC-NCE, and A380 flight data link
// messages from a British Airways aircraft.
const (
	text_acm_af211  = "ACM01ACM211BSF-GSQL  AFR98E  LFPGKIAH131126  67TR120825148223112ANTACM40\r\n 685030251 0 01020664520\r\n000000000000906898100200A\r\n"
	text_acm_af230  = "ACM01ACM230FSF-GSQL  AFR003  KJFKLFPG131126  66ER063028458313112ANTACM40\r\n 689068981002\r\n9062841002\r\n"
	text_acm_klm211 = "ACM01ACM211BSPH-BQI  KLM809  EHAMWMKK091126 124TR193858 8561310BKLMACM59\r\n172503013) 0 01020631640\r\n"
	text_acm_klm108 = "ACM01ACM108BSAPH-BQI  KLM809  EHAMWMKK091126 124PO191620 72033164BSM79949\r\n274 15462419724368E  103  103\r\n"
	text_acm_aca    = "ACM01ACM108BSAC-FIUR  ACA858  EGLLEGLL311026  19TI10313040486316ABSM79965\r\n 37 18852165821271A  136  138\r\n"
	text_pc_cruise  = "PC25AG/09NOV26 16:17:00,34974,1648,  90,N 41.667 E 27.006"
	text_pc_west    = "PC74PL/07NOV26 11:18:00,8514,1125, 106,N 52.045 E   .794"
)

func TestConditionMonitoringReports(t *testing.T) {
	for _, c := range []struct {
		text, summary, flight, callsign, tail, route, at string
	}{
		{text_acm_af211, "Air France condition monitoring report 211 AFR98E LFPG→KIAH at 12:08Z", "AF98E", "AFR98E", "F-GSQL", "LFPG>KIAH", "2026-11-13T12:08:25Z"},
		{text_acm_af230, "Air France condition monitoring report 230 AFR3 KJFK→LFPG at 06:30Z", "AF3", "AFR3", "F-GSQL", "KJFK>LFPG", "2026-11-13T06:30:28Z"},
		{text_acm_klm211, "KLM condition monitoring report 211 KLM809 EHAM→WMKK at 19:38Z", "KL809", "KLM809", "PH-BQI", "EHAM>WMKK", "2026-11-09T19:38:58Z"},
		{text_acm_klm108, "KLM condition monitoring report 108 KLM809 EHAM→WMKK at 19:16Z", "KL809", "KLM809", "PH-BQI", "EHAM>WMKK", "2026-11-09T19:16:20Z"}, // a stray A before the registration
		{text_acm_aca, "Air Canada condition monitoring report 108 ACA858 at 10:31Z", "AC858", "ACA858", "C-FIUR", ">", "2026-10-31T10:31:30Z"},               // on the ground: EGLL to EGLL is no route
	} {
		r, err := Decode(Message{Label: "H1", Text: c.text})
		if err != nil {
			t.Fatal(err)
		}
		o, _ := r.Fields["ops"].(OpsReport)
		if r.Kind != KindOps || r.Summary != c.summary || o.Flight != c.flight || o.Callsign != c.callsign || o.Reg != c.tail || o.Origin+">"+o.Dest != c.route || o.At != c.at {
			t.Errorf("%s:\n%v %q\n%+v", c.summary, r.Kind, r.Summary, o)
		}
		if r.Identity.Tail != c.tail || r.Identity.Flight != c.flight {
			t.Errorf("identity %+v", r.Identity)
		}
	}
}

func TestPositionReportOnLabel16(t *testing.T) {
	r, err := Decode(Message{Label: "16", Text: text_pc_cruise})
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != KindAOC || r.Pos == nil || r.Pos.Lat != 41.667 || r.Pos.Lon != 27.006 || r.Pos.AltFt == nil || *r.Pos.AltFt != 34974 || r.Pos.Basis != BasisDate || r.Pos.Secs != 11091617 {
		t.Fatalf("%v %+v", r.Kind, r.Pos)
	}
	if want := "Airline position report 41.667N 27.006E FL350"; r.Summary != want {
		t.Errorf("summary %q, want %q", r.Summary, want)
	}
	// a longitude under one degree has no zero in front of it
	r, _ = Decode(Message{Label: "16", Text: text_pc_west})
	if r.Pos == nil || r.Pos.Lon != 0.794 || r.Pos.Lat != 52.045 {
		t.Errorf("%+v", r.Pos)
	}
	// the message is not mistaken for another airline's position report, and a position that cannot be is left out
	if r, _ = Decode(Message{Label: "16", Text: "PC25AG/09NOV26 16:17:00,34974,1648,  90,N 91.667 E 27.006"}); r.Pos != nil {
		t.Errorf("a latitude of 91 degrees: %+v", r.Pos)
	}
}

func TestFlightDataLinkIsNotQantasEverywhere(t *testing.T) {
	r, _ := Decode(Message{Label: "RF", Text: ",FDAACK01261109231725/329633,342,,1,608B"})
	if r.Kind != KindOps || r.Summary != "Flight data acknowledged" {
		t.Errorf("an acknowledgement says whose it is only if the message does: %v %q", r.Kind, r.Summary)
	}
	r, _ = Decode(Message{Label: "RF", Text: ",FDASUB01261106171504/342811,365,,1,98A9"})
	if r.Summary != "Flight data submitted" {
		t.Errorf("%q", r.Summary)
	}
	// where it has a flight, the airline follows from the number
	r, _ = Decode(Message{Label: "RF", Text: ",FDASUB01261101034409,LHR,,SIN,,BA0011,261101,0530,388,,G-XLEI,/351247,361,,1,AC2A"})
	if want := "British Airways flight data submitted: BA11 EGLL→WSSS, scheduled 05:30Z"; r.Summary != want {
		t.Errorf("summary %q, want %q", r.Summary, want)
	}
}

func TestBAFSTPositionReport(t *testing.T) {
	// G-XLEI after take-off from Heathrow: ADS-B had it at 51.4643, -0.5118 at 10:15:13, 1925 ft, 161 kt
	r, err := Decode(Message{Label: "15", Text: "FST01EGLLKMIAN514642W00050960191380  15 P11C029076265269159  19011015"})
	if err != nil || r.Kind != KindAOC || r.Pos == nil || r.Pos.Basis != BasisDay || r.Pos.Secs != 10*3600+15*60 {
		t.Fatalf("fst: %v %+v %v", r.Kind, r.Pos, err)
	}
	near(t, "lat", r.Pos.Lat, 51.4642, 1e-6)
	near(t, "lon", r.Pos.Lon, -0.5096, 1e-6)
	near(t, "alt", *r.Pos.AltFt, 1900, 0)
	if r.GS == nil || *r.GS != 159 || r.Fields["eta"] != "19:01Z" || r.Fields["temp_c"] != 11 || r.Fields["fuel_left"] != 1380 || r.Fields["fuel_used"] != 15 {
		t.Errorf("fields %+v gs %v", r.Fields, r.GS)
	}
	if !strings.Contains(r.Text, "Fuel left 138.0 t, used 1.5 t") {
		t.Errorf("the fuel is in tonnes (it is sent in hundreds of kg): %q", r.Text)
	}
	if want := "Airline position report EGLL→KMIA 51.464N 0.510W FL019"; !strings.HasPrefix(r.Summary, want) {
		t.Errorf("summary %q", r.Summary)
	}
	// cruise, and the other direction with the fuel fields a different width
	r, _ = Decode(Message{Label: "15", Text: "FST01EGLLKMIAN537277W00912193401223 171 M46C021063295297470  19041105"})
	if r.Pos == nil || *r.Pos.AltFt != 34000 || *r.GS != 470 || r.Fields["temp_c"] != -46 || r.Pos.Lon > -9.12 {
		t.Errorf("cruise: %+v %+v", r.Pos, r.Fields)
	}
	r, _ = Decode(Message{Label: "15", Text: "FST01KMIAEGLLN511570W0010349102 183 883  M2C042055013019285  05340525"})
	if r.Pos == nil || *r.Pos.AltFt != 10200 || r.Fields["fuel_left"] != 183 || r.Fields["fuel_used"] != 883 || r.Fields["eta"] != "05:34Z" {
		t.Errorf("descent: %+v %+v", r.Pos, r.Fields)
	}
	if r, _ = Decode(Message{Label: "15", Text: "FST01EGLLKMIAN914642W00050960191380  15 P11C029076265269159  19011015"}); r.Pos != nil {
		t.Errorf("latitude over 90 was placed")
	}
}

func TestBAFSTShortLayout(t *testing.T) {
	// a short-haul Airbus, 14 November: ADS-B had 52.899 N 4.827 E at 19:52:04, 462 kt, a minute after this report
	r, _ := Decode(Message{Label: "15", Text: "FST01EGLLEDDHN52879E0046590370  34  18     26223      464  20261951"})
	if r.Kind != KindAOC || r.Pos == nil || r.Pos.Secs != 19*3600+51*60 || r.GS == nil || *r.GS != 464 || r.Fields["eta"] != "20:26Z" || r.Fields["fuel_left"] != 34 || r.Fields["fuel_used"] != 18 {
		t.Fatalf("short fst: %v %+v %+v", r.Kind, r.Pos, r.Fields)
	}
	near(t, "lat", r.Pos.Lat, 52.879, 1e-6)
	near(t, "lon", r.Pos.Lon, 4.659, 1e-6)
	near(t, "alt", *r.Pos.AltFt, 37000, 0)
	if r, _ = Decode(Message{Label: "15", Text: "FST01EGLLEDDHN52879E0046590370  34  18     26223      46  20261951"}); r.Pos != nil {
		t.Errorf("a ground speed cut short was read")
	}
}

func TestSystemReportHeaders(t *testing.T) {
	// N76269, which flew Denver to Los Cabos on 19 November; N37253 is the other aircraft that sends them
	for _, c := range []struct{ text, summary, tail string }{
		{"PNMN76269191118501718118504520KDENMMSDCLMB3WB09888636888284CLMB101\r\n100001100151", "PNMN system report KDEN→MMSD, climb", "N76269"},
		{"PNMN76269191119 31916197804520KDENMMSDCRS 3WB09888636888284SCRS221", "PNMN system report KDEN→MMSD, cruise", "N76269"},
		{"PNMN7626917111242 269 87503070KMSPKORDDESC3WB0988863688", "PNMN system report KMSP→KORD, descent", "N76269"},
		{"HYDN37253191126KPITKLAX19291200100000000000004G94100 -16.5 37.22 3\r\n7.59", "HYDN system report KPIT→KLAX", "N37253"},
		{"TKON76269KORDKMSP17110343 376 1225  85  1071025814536012141TOFF3W0", "TKON system report KORD→KMSP, takeoff at 03:43Z on 17/11", "N76269"},
		{"CAB4G941N3725311200121 707145122120KSANKLAXCLMB7000CLMB-----------\r\n-0811-4143001100  1764  3328--.", "CAB system report KSAN→KLAX, climb at 01:21Z on 20/11", "N37253"},
		{"PNM4G941N37253111915254055105223740KSFOKPHXTOFF888807890591LBTL251", "PNM system report KSFO→KPHX, takeoff at 15:25Z on 19/11", "N37253"},
		{"PNM4G941N37253111905303105195811950KLAXKSFOCRS 888807890591LBTL171", "PNM system report KLAX→KSFO, cruise at 05:30Z on 19/11", "N37253"},
		{"CAB3WB09N76269111712 73843 83503070KMSPCLMB7000CLMB-------:::::::5", "CAB system report at KMSP, climb at 12:07Z on 17/11", "N76269"},
		{"CRZN76269KORDKMSP17110413 829-2250-475 32002074614120012141SCR23W0", "CRZN system report KORD→KMSP, cruise at 04:13Z on 17/11", "N76269"},
	} {
		r, err := Decode(Message{Label: "H1", Text: c.text})
		if err != nil || r.Kind != KindOps || r.Summary != c.summary || r.Identity.Tail != c.tail {
			t.Errorf("%q: %v %q %+v %v", c.summary, r.Kind, r.Summary, r.Identity, err)
		}
	}
	// a header with no route is left as it was
	if r, _ := Decode(Message{Label: "H1", Text: "HYDN76269191126  0452 1100"}); r.Kind == KindOps {
		t.Errorf("no route: %q", r.Summary)
	}
}

// 9V-SFQ's SQ7293 from Auckland to Melbourne, and on to Singapore: the reports carry the route and the date and time they were made.
func TestSingaporeSystemReports(t *testing.T) {
	for _, c := range []struct{ text, summary, origin, dest, at string }{
		{"/SKYSWSQ.\r\n\r\n\r\n A RPT14 PG1  L-ECS AIR SUP SYS AUTO\r\n B 9V-SFQ 21NOV26 1926 SIA7293 NZAA/YMML 685-2270-012 PW-508 CL\r\n\r\n 1    OPEN CLOSED   OPEN   OPEN",
			"SQ7293 RPT14 NZAA→YMML: L-ECS AIR SUP SYS AUTO", "NZAA", "YMML", "2026-11-21T19:26:00Z"},
		{"/SKYSWSQ.\r\n\r\n\r\n\r\n A RPT18 PG1  L-HYDRAULIC REAL\r\n B 9V-SFQ 22NOV26 0131 SIA7293 YMML/WSSS 685-2270-012 PW-508 PF\r\n\r\n 1  NORM NORM NORM NORM",
			"SQ7293 RPT18 YMML→WSSS: L-HYDRAULIC REAL", "YMML", "WSSS", "2026-11-22T01:31:00Z"},
	} {
		r, err := Decode(Message{Label: "H1", Text: c.text})
		o, _ := r.Fields["ops"].(OpsReport)
		if err != nil || r.Kind != KindOps || r.Summary != c.summary || o.Origin != c.origin || o.Dest != c.dest || o.At != c.at || r.Identity.Tail != "9V-SFQ" {
			t.Errorf("%q: %v %q %+v %+v %v", c.summary, r.Kind, r.Summary, o, r.Identity, err)
		}
	}
	// one airport is not a route
	r, _ := Decode(Message{Label: "H1", Text: "/SKYSWSQ.\r\n A RPT14 PG1  X\r\n B 9V-SFQ 21NOV26 1926 SIA7293 NZAA 685"})
	if o, _ := r.Fields["ops"].(OpsReport); o.Dest != "" || o.Origin != "" {
		t.Errorf("one airport: %+v", o)
	}
}
