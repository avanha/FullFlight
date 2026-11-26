package decoder

import (
	"strings"
	"testing"
)

// Real messages from WestJet's C-FZWS and United's and Alaska's aircraft that were read as nothing.
func TestMessagesBehindASublabelHeaderOrFromAFourLetterStation(t *testing.T) {
	for _, c := range []struct {
		label, text string
		kind        Kind
		summary     string
	}{
		// the ground station's address is four letters, not seven: an AFN logon
		{"H1", "CZYZ.AFN/FMHWJA383,.C-FZWS,,143524/FPON44055W080240,1/FCOATC,01/FCOADS,01865A", KindAFN, "AFN, WJA383"},
		{"H1", "KUSA.AFN/FMHASA358,.N956AK,,142957/FPON45353W122359,1/FCOATC,01/FCOADS,0126CC", KindAFN, "AFN, ASA358"},
		// "#M1B" in front of an FMS position report, and "#DFB" in front of an ABS one
		{"H1", "#M1BPOSN34573W106068,MIERA,210934,340,BECON,213442,SIKMA,M53,346018,21929E6", KindFMS, "FMS position report 34.955N 106.113W FL340, next BECON"},
		{"H1", "#DFBABS001DA_C       CYWGMMPR819\r\n 35910-1057892102033999-55-009045XA0/9W0190240000--\r\n", KindOps, "Airline position report CYWG→MMPR 35.910N 105.789W, FL340"},
		// the flight first in a progress report
		{"H1", "PRG/FNWJA383/DTCYWG,18O,101,163444,29513E", KindProgress, "Progress report WJA383 to CYWG runway 18O, ETA 16:34:44Z"},
		{"H1", "PRG/FNDAL946/DTKLAX,24R,76,002900,29B4DA", KindProgress, "Progress report DAL946 to KLAX runway 24R, ETA 00:29:00Z"},
	} {
		r, err := Decode(Message{Label: c.label, Text: c.text})
		if err != nil || r.Kind != c.kind || r.Summary != c.summary {
			t.Errorf("%.50q: %v %q, want %v %q", c.text, r.Kind, r.Summary, c.kind, c.summary)
		}
	}
	// the sublabel header is only taken off a message that was not read with it
	if r, _ := Decode(Message{Label: "H1", Text: "#DFBEB0001AA_ 5,333,N12345,UAL1,..."}); r.Kind == KindOps {
		t.Errorf("a made-up report was read: %q", r.Summary)
	}
}

// The ABS reports of ACMF (WestJet's and United's 737s) have another header than the 787's, and a temperature with a plus sign; a position
// with the first was left unread, and the header gave no route.
func TestACMFReportsWithAnABSHeaderAndWarmAir(t *testing.T) {
	ws := "ABS026BA_C      ,B7378MAX ,261126,WS383 ,CYYZ,CYWG,0679,BCG27-S200-0011\r\nN4350.6,W07942.6,261429,08112,+03.3,125,030,CL,00000,0,\r\nN4352.1,W07949.7,261430,10454,+01.5,107,036,CL,00000,0,\r\n"
	r, _ := Decode(Message{Label: "H1", Text: ws})
	pts, _ := r.Fields["points"].([]ACMFPoint)
	if r.Kind != KindACMF || len(pts) != 2 || pts[0].TempC != 3.3 || r.Fields["origin"] != "CYYZ" || r.Fields["dest"] != "CYWG" || r.Identity.Flight != "WS383" || r.Identity.Tail != "" {
		t.Errorf("WestJet: %v %+v %v %+v", r.Kind, pts, r.Fields["origin"], r.Identity)
	}
	if !strings.HasPrefix(r.Summary, "ACMF report CYYZ→CYWG 43.868N") {
		t.Errorf("%q", r.Summary)
	}
	ua := "ABS026AA_N17362,B737N17-6261030,UA    ,KIAH,KOKC,1949,BCG2E-S200-0009\r\nN3012.2,W09524.7,300148,10485,+06.5,161,009,CL,00000,0,\r\nN3013.8,W09525.9,300148,11047,+06.5,165,013,CL,00000,0,\r\n"
	r, _ = Decode(Message{Label: "H1", Text: ua})
	if r.Kind != KindACMF || r.Fields["origin"] != "KIAH" || r.Fields["dest"] != "KOKC" || r.Identity.Tail != "N17362" || r.Identity.Flight != "" {
		t.Errorf("United: %v %v>%v %+v", r.Kind, r.Fields["origin"], r.Fields["dest"], r.Identity)
	}
	// a block of lines alone, with no header, still reads
	if r, _ = Decode(Message{Label: "H1", Text: "ABS026AA_N17362,B737N17-6261031,UA    ,KORD,MMMX,1955,BCG2E-S200-0009\r\nN4158.1,W08753.1,311429,00711,+12.5,353,004,IC,00000,0,\r\n"}); r.Kind != KindACMF || r.Pos == nil {
		t.Errorf("%v", r.Kind)
	}
}

// An ABS position report of several lines (Alaska's, United's) whose last line was cut where its ACARS block ended is read up to it.
func TestABSReportCutOffInItsLastLine(t *testing.T) {
	text := "ABS011DA_N956AK  KSEAKMCO3\r\n 28447 -814192113006096+11- 94018XA8NXW0200290000--\r\n 28383 -814192114004424+135 49023XI89B,0370550000--\r\n 28287 -81379211600"
	r, o := alaska(t, "H1", text)
	if r.Kind != KindOps || r.Pos == nil || r.Pos.Lat != 28.383 || o.Origin != "KSEA" || !strings.Contains(r.Summary, "newest of 2") {
		t.Errorf("%v %+v %q", r.Kind, r.Pos, r.Summary)
	}
	// a line that is wrong in the middle is still a message that is not read
	if r, _ := alaska(t, "H1", "ABS011DA_N956AK  KSEAKMCO3\r\n 28447 -814192113006096+11- 94018XA8NXW0200290000--\r\n garbage here --\r\n 28383 -814192114004424+135 49023XI89B,0370550000--\r\n"); r.Kind == KindOps {
		t.Errorf("read: %q", r.Summary)
	}
}
