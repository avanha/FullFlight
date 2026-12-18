package server

import (
	"strings"
	"testing"
	"time"

	"github.com/avanha/fullflight/internal/store"
)

// The three blocks of a United performance report (the third is the end), as a station heard them and with no joined copy.
const (
	apmBlock1 = "APM    1 N24993         UAL182  KDENEDDF211026232013,\r\n,70000021,.843,,,274.5,,,-13.07,,,37001,,,485547,,,6483,6485,,,\r\n 92.26, 92.25,,,  1.069,545.7,,,\r\n 61.5, 60.9, 81.5, 80.9,,,0,0,1,,,,,, 43.7566,,,\r\n -"
	apmBlock2 = "92.7391,,,  71.0,,,  4.7,,,  75.4,,,  -0.001, 0.006,    0,,,\r\n 6.673,  15, 55543,36600,36900,,,,,,10553,10584,,,  4.3,\r\n 44, 41, 37, 42,505800,,, 0.0),,,355800,,, 76300,36700,37000,\r\n,,,,,958959,958974,,,,2"
	apmBlock3 = "3.30,,,,,,105.8,106.0,,,\r\n,,,,803.1,811.2,,,,,,,-45.3,,, -2.2,,, -0.1,,,  2.7,\r\n,,  4.5, 6.4,,-11.2,-11.5,,, -0.7,,  7.6,  7.6,,, 0.0, 0.0,,,\r\n 0.00,,, 0.00,,, 0.00,,,,,  0.1\r\n"
)

func block(id int64, n int, at time.Time, text string) store.Message {
	return store.Message{ID: id, Hex: "A12797", T: at, Label: "H1", BlockID: string(rune('0' + n)), MsgNum: "D95", Station: "76-EDDF1-VDLM", Direction: "down", Text: text, Kind: "unknown"}
}

func TestBlocksWithNoJoinedCopyAreJoined(t *testing.T) {
	t0 := time.Date(2026, 10, 23, 21, 24, 15, 0, time.UTC)
	ms := []store.Message{block(11, 1, t0, apmBlock1), block(12, 2, t0.Add(time.Second), apmBlock2), block(13, 3, t0.Add(3*time.Second), apmBlock3)}
	got := assembleBlocks(ms)
	if len(got) != 1 {
		t.Fatalf("assembled %d messages, want 1", len(got))
	}
	v := got[0]
	if v.ID != -11 || v.Text != apmBlock1+apmBlock2+apmBlock3 || v.Kind != "ops_report" || !strings.Contains(v.Summary, "performance report KDEN→EDDF") || !strings.Contains(v.Summary, "43.757N 92.739W") {
		t.Errorf("assembled = %+v", v)
	}
	// the blocks then fold under it
	if partOf, parts := foldParts(append(ms, v)); partOf[11] != -11 || partOf[13] != -11 || len(parts[-11]) != 3 {
		t.Errorf("partOf %v parts %v", partOf, parts)
	}

	// a block we never heard: the run stops there, and one block alone is not a message
	ms = []store.Message{block(11, 1, t0, apmBlock1), block(12, 2, t0.Add(time.Second), apmBlock2), block(14, 4, t0.Add(4*time.Second), apmBlock3)}
	if got := assembleBlocks(ms); len(got) != 1 || got[0].Text != apmBlock1+apmBlock2 {
		t.Errorf("with block 3 missing: %+v", got)
	}

	// a joined copy that is already there is all there is to say
	whole := block(13, 3, t0.Add(3*time.Second), apmBlock1+apmBlock2+apmBlock3)
	if got := assembleBlocks([]store.Message{block(11, 1, t0, apmBlock1), block(12, 2, t0.Add(time.Second), apmBlock2), whole}); len(got) != 0 {
		t.Errorf("joined again: %+v", got)
	}
}

func TestTwoPartACMSReportIsJoined(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 19, 2, 39, 0, time.UTC)
	p1 := store.Message{
		ID: 101, Hex: "A8F300", T: t0, Label: "H1", BlockID: "4", MsgNum: "D26N", Direction: "down", Kind: "ops_report",
		Text: `A321,036757,1,2,TB000000/REP026,84,01,4/CCN676FR,DEC14,175840,KSLC,KDEN,3220/C0TWP040FT2A"'"'/C101,99955,4000, 5,0X00,1,00X0,05,1/CE0050,03858,---,---,----,---,W22T2A/A1802445,02017,00974,0751,01,-003,0001/A2802460,02017,00974,0749/A3175835,0050,03857,---,---,----,---/G102017,00974,185608,04,0002,0003/G7000,08228,08921,08213,08214,08380/G8000,08227,08918,08209,08208,08374/H10038,03897,261/H2092,0558,127,0822,08227,259,08920/H3099,0550,127,0779,08228,259,08919/I102017,00975,190207,51,0054,0001/I7005,08818,09084,08823,08823,09045/I8004,08814,09084,08810,08811,09029/I900000,00000,00000,0000`,
	}
	p2 := store.Message{
		ID: 102, Hex: "A8F300", T: t0.Add(2 * time.Second), Label: "H1", BlockID: "6", MsgNum: "D27B", Direction: "down", Kind: "ops_report",
		Text: `A321,036757,2,2,TB000000/0,00000/I000000,00000,00000,00000,00000,00000/J10013,17888,581/J2100,0589,074,0768,08812,579,09080/J3101,0588,074,0734,08813,579,09082/J4020,0843,0399,0000,110,0030,0837/J5013,0843,0376,0000,122,0044,0838/:`,
	}
	ms := []store.Message{p1, p2}
	partOf, parts := foldParts(ms)
	joined := assembleACMSParts(ms, partOf, parts)
	if len(joined) != 1 {
		t.Fatalf("joined %d messages, want 1", len(joined))
	}
	v := joined[0]
	if v.ID != -101 || partOf[101] != -101 || partOf[102] != -101 || len(parts[-101]) != 2 {
		t.Errorf("folding wrong: id=%d partOf=%v parts=%v", v.ID, partOf, parts)
	}
	eng := engineOf(v)
	if eng == nil || eng.Truncated || len(eng.Phases) != 3 {
		t.Fatalf("engine = %+v", eng)
	}
	climb := eng.Phases[2]
	if climb.AltFt == nil || *climb.AltFt != 17888 || climb.Eng1 == nil || climb.Eng1.EGT_C == nil || *climb.Eng1.EGT_C != 768 {
		t.Errorf("climb phase missing part 2 data: %+v", climb)
	}
}

func TestVDL2SequenceBlocksFoldAndAssembleAcrossStations(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 13, 32, 23, 0, time.UTC)
	bA := `A321,030703,1,1,TB000000/REP003,84,01,4/CCN662FR,DEC16,132154,KIAH,KLAS,1489/C0TWP040FT2A02"'/C151,95004,4000,13,0X10,0,01X0,13,X/CE0060,18031,285,597,1745,199,W52T2A/C21020420-3-121  /C33PXAU00179     /C45`
	bB := `321231-23     /C55321160-07     /C61020420-3-121  /C73PXAU00327     /C85321231-23     /C95321160-07     /EE801531,02052,00952,17984,285,596,613/EC801537,02052,00952/F10020,0074,0038,0060/G10019,0074,0038/H1`
	bC := `08913,08890,09056,08894,09153,07877/I108916,08890,09059,08894,09143,07871/P15893,341227,123,17329,0911,05314,028/Q15949,341158,129,18127,0894,05281,018/T10077,0812,0726,1906,0173,0057,6399/U10081,0808,0736/:`

	// 1. When airframes.io delivers a joined copy under D16C, shorter D16A/D16B blocks and #DFB copies fold under it.
	ms := []store.Message{
		{ID: 1, Hex: "A8BC34", T: t0, Label: "H1", BlockID: "0", MsgNum: "D16A", Station: "KG-KAUS2-VDL", Text: "#DFB" + bA},
		{ID: 2, Hex: "A8BC34", T: t0, Label: "H1", BlockID: "0", MsgNum: "D16A", Station: "BS-KAUS-VDL2", Text: bA},
		{ID: 3, Hex: "A8BC34", T: t0.Add(time.Second), Label: "H1", BlockID: "1", MsgNum: "D16B", Station: "Sc-KEDC-VDL", Text: bB},
		{ID: 4, Hex: "A8BC34", T: t0.Add(3 * time.Second), Label: "H1", BlockID: "2", MsgNum: "D16C", Station: "Sc-KEDC-VDL", Text: bA + bB + bC},
	}
	joined, partOf, parts := assembleAndFold(ms)
	if len(joined) != 4 || partOf[1] != 4 || partOf[2] != 4 || partOf[3] != 4 || len(parts[4]) != 3 {
		t.Fatalf("fold D16A..C under joined copy: len=%d partOf=%v parts=%v", len(joined), partOf, parts)
	}

	// 2. With no joined copy, contiguous blocks across different stations (and duplicate #DFB copies) assemble into one full decoded report.
	unjoined := []store.Message{
		{ID: 10, Hex: "A8BC34", T: t0, Label: "H1", BlockID: "0", MsgNum: "D49A", Station: "WP-KMCO-VDL2", Direction: "down", Text: "#DFB" + bA},
		{ID: 11, Hex: "A8BC34", T: t0.Add(time.Second), Label: "H1", BlockID: "1", MsgNum: "D49B", Station: "CLIPPERMIKE1-VDL2", Direction: "down", Text: bB},
		{ID: 12, Hex: "A8BC34", T: t0.Add(time.Second), Label: "H1", BlockID: "1", MsgNum: "D49B", Station: "WP-KMCO-VDL2", Direction: "down", Text: "#DFB" + bB},
		{ID: 13, Hex: "A8BC34", T: t0.Add(2 * time.Second), Label: "H1", BlockID: "2", MsgNum: "D49C", Station: "CLIPPERMIKE1-VDL2", Direction: "down", Text: bC},
	}
	res, pOf, pts := assembleAndFold(unjoined)
	var whole *store.Message
	for i := range res {
		if res[i].ID < 0 {
			whole = &res[i]
		}
	}
	if whole == nil || pOf[10] != whole.ID || pOf[11] != whole.ID || pOf[12] != whole.ID || pOf[13] != whole.ID || len(pts[whole.ID]) != 4 {
		t.Fatalf("assemble D49A..C across stations: whole=%v partOf=%v parts=%v", whole != nil, pOf, pts)
	}
	eng := engineOf(*whole)
	if eng == nil || len(eng.Phases) != 1 || eng.Phases[0].Eng1 == nil || eng.Phases[0].Eng1.EGT_C == nil || *eng.Phases[0].Eng1.EGT_C != 726 {
		t.Fatalf("assembled REP003 engine data missing: %+v", eng)
	}

	// 3. A missing middle block (D49A, D49C without D49B) is never stitched across the gap.
	gapped := []store.Message{unjoined[0], unjoined[3]}
	if got := assembleBlocks(gapped); len(got) != 0 {
		t.Errorf("should not stitch across missing block B: %+v", got)
	}
}
