package decoder

import (
	"math"
	"strings"
	"testing"
)

const (
	// Fixture 1: truncated single-block /REP004 take-off report (N676FR, FFT3220, KSLC->KDEN, 18:56:45Z).
	fxREP004Trunc = `A321,036756,1,1,TB000000/REP004,84,01,4/CCN676FR,DEC14,185645,KSLC,KDEN,3220/C0TWP040FT2A"'"'/C105,97551,4000,10,0010,0,0100,10,X/CE0028,05163,166,278,1556,187,W22T2A/C21020420-3-123  /C33PXAU01405     /C45`

	// Fixture 2: /REP026 part 1 of 2 (N676FR, FFT3220, KSLC->KDEN, 5 phase snapshots, truncated at /I9).
	fxREP026Part1 = `A321,036757,1,2,TB000000/REP026,84,01,4/CCN676FR,DEC14,175840,KSLC,KDEN,3220/C0TWP040FT2A"'"'/C101,99955,4000, 5,0X00,1,00X0,05,1/CE0050,03858,---,---,----,---,W22T2A/C2-              /C3-              /C4-              /C5-              /C6-              /C7-              /C8-              /C9-              /A1802445,02017,00974,0751,01,-003,0001/A2802460,02017,00974,0749/A3175835,0050,03857,---,---,----,---/A400000,00000,162,128,0118,02426,000/A500000,00000,166,128,0112,02315,000/A600000,00000,-----,-----,00000,----/A700000,00000,-----,-----,00000,----/A800000,00000,00000,00000,00000,02000/A900000,00000,00000,00000,00000,02000/0A00000,00000,00000,0000/1A00000,00000,0000,0000/B102017,00974,180043,11,-003,0003/B202017,00974/B30076,0265,000,000,0003,0001,0001/B40074,0000,000,000,0010,0000,0000/B50001,0000,0000,0001,0000,0000,0010/B60000,0000,0000,0001,0000,0000,0004/B70000,000,001,-084,-200,0091,-075/B80000,000,000,0000,0000,0087,-131/B901980,06080,01980,01980,02025,0000/B000000,00678,-----,-----,00000,0000/1B00000,00000,00000,00000,00000,0000/2B00000,00000,00000,00000,00000,0000/3B22080,0000,02426,000,0014/4B02010,0000,02315,000,0007/D10044,03859,---/D2100,0731,128,0465,01950,000,06083/D3207,0030,128,0117,00000,000,00710/D4001,0221,0068,0000,046,0029,0763/D5630,----,0001,0000,003,0005,0680/D609647,0032,024/D700205,0031,000/E102017,00974,180201,02,-003,0003,---/E202017,00974/E30000,0001,0001,0000,0000,0001,0008/E40000,0001,0001,0000,0000,0001,0013/E50003,0013,00000,00000,000,001,000/E60010,0014,00000,00000,000,002,000/E7000,01890,06070,01890,01889,01943/E8000,01922,06075,01921,01922,01960/E900000,00000,00000,00000,00000,00000/E000000,00000,00000,00000,00000,00000/1E00000,02426,0000,000/2E00000,02315,0000,000/F10040,03859,---/F2100,0724,128,0451,01919,000,06095/F3104,0726,128,0452,01914,000,06075/F4001,0218,0067,0000,046,0026,0809/F5631,0217,0087,0000,059,0037,0767/F609337,0032,026/F709437,0031,018/G102017,00974,185608,04,0002,0003/G202017,00974/G30001,0001,0002,0002,0001,0003,0034/G40004,0001,0001,0001,0006,0005,0033/G50003,0026,00000,00000,002,001,000/G60010,0037,00000,00000,001,002,000/G7000,08228,08921,08213,08214,08380/G8000,08227,08918,08209,08208,08374/G900000,00000,00000,00000,00000,00000/G000000,00000,00000,00000,00000,00000/1G00000,02427,0000,000/2G00000,02316,0000,000/H10038,03897,261/H2092,0558,127,0822,08227,259,08920/H3099,0550,127,0779,08228,259,08919/H4027,1092,0207,0000,109,0035,0794/H5017,1091,0190,0000,119,0047,0803/H617958,0033,023/H717524,0033,015/I102017,00975,190207,51,0054,0001/I202017,00975/I30005,0000,0000,0001,0001,0004,0029/I40008,0000,0001,0000,0001,0008,0028/I50003,0033,00000,00000,001,004,000/I60010,0041,00000,00000,001,005,000/I7005,08818,09084,08823,08823,09045/I8004,08814,09084,08810,08811,09029/I900000,00000,00000,0000`

	// Fixture 3: /REP026 part 2 of 2 matching seq 036757 (N676FR climb J1..J7).
	fxREP026Part2 = `A321,036757,2,2,TB000000/0,00000/I000000,00000,00000,00000,00000,00000/1I00000,02427,0000,000/2I00000,02316,0000,000/J10013,17888,581/J2100,0589,074,0768,08812,579,09080/J3101,0588,074,0734,08813,579,09082/J4020,0843,0399,0000,110,0030,0837/J5013,0843,0376,0000,122,0044,0838/J617361,0019,026/J717349,0019,018/:`

	// Fixture 4: full /REP004 from N662FR (KMCO->KIAH, Dec 12) with embedded #DFB sublabel markers mid-block.
	fxREP004FullDFB = `#DFBA321,030263,1,1,TB000000/REP004,84,01,4/CCN662FR,DEC12,163746,KMCO,KIAH,1417/C0TWP040FT2A02"'/C105,93910,4000,12,0X10,0,01X0,12,X/CE0205,01079,171,263,1743,225,W52T2A/C21020420-3-121  /C33PXAU00179     /C45#DFB321231-23     /C55321160-07     /C61020420-3-121  /C73PXAU00327     /C85321231-23     /C95321160-07     /EC801531,02025,00938,08320,08303,08325/EE801537,02025,00938,08322,08303,08320/F109119,22080,044C0,091#DFB62,09071,08310/G109118,22080,044C0,09149,09022,08303/H100000,00000,00000,00000,0220,08225/I100000,00000,00000,00000,0220,08228/J1200,0193/K1200,0193/L1-0172,128,202,0216/M108338,09099/N108341,09093/O1046,08#DFB417/P100148,174,263,0232,0770,0162,0162/Q108374,08358,09194,08362,08256,1327/R100005,34222,07337,0524,07978,0162/S1469186,0025,09222,0039,5444,0886/T10236,5791,00495,1076,146,2502,1200/U117616,0872,263,0030#DFB,15593,024,0000/V100000,00000,-071,0208,000,002,0005/W10005,0003,0005,0349,-080,07232/X10071,0273,09135,00825,0002,06984/Y100000,00000,00000,00000,0004,0001/Z10001,0001,0003,0002,112,08373,0275/1O16781,0775#DFB,002,003,0969,0183/1P0153,0131,000,003,0000,0192,07223/1Q0004,0030,0037,0274,0088,0825,034/1R110,043,00000,00000,00000,5998/1S22080,182A2,044C0,00000,00040,00000/1T00000,0000C,04000,100A9,2A800,10000/1U0004#DFB0,00000,XXXXX,00000,08000,00000/1V42000,XXXXX,XXXXX,00000,00000,XXXXX/1W00041,40080,00000,00000,XXXXX,XXXXX/1X00A00,38000,00008,00000,01594,08B00/1Y58064,XXXXX,XXXXX,XXXXX,XXXXX/O2047,08420/P200548,175,267,#DFB0223,0738,0162,0162/Q208395,08375,09184,08380,08292,1179/R200006,33785,07227,0534,07957,0158/S2470834,0029,09174,0037,5366,0820/T20228,5820,00488,1079,144,2483,1191/U218122,0894,264,0030,15363,015,0000/V200#DFB000,00000,-080,0199,001,005,0003/W20007,0010,0003,0350,-088,07210/X20075,0263,09146,00814,0002,06688/Y200000,00000,00000,00000,0007,0001/Z20002,0000,0003,0001,119,08399,0270/2O16582,0785,001,006,0961,0180/2#DFBP0154,0079,000,006,0000,0182,07194/2Q0006,0000,0044,0265,0024,0814,033/2R174,048,00000,00000,00000,5752/2S22080,18322,044C0,00000,00040,00000/2T00000,0000C,04000,100A9,29140,10000/2U00000,00000,XXXXX,00000,#DFB08000,00000/2V40000,XXXXX,XXXXX,00000,00000,XXXXX/2W00041,40080,00000,00000,XXXXX,XXXXX/2X00A00,30004,00008,00000,01594,08B00/2Y57A64,XXXXX,XXXXX,XXXXX,XXXXX/:`

	// Fixture 5: full PW1100G /REP001 cruise report from N662FR (KMCO->KPHL, FL350).
	fxREP001PW = `A321,030335,1,1,TB000000/REP001,84,02,4/CCN662FR,DEC13,043133,KMCO,KPHL,2508/C0TWP040FT2A02"'/C106,70502,5000,11,0010,0,0100,11,X/CE-298,34986,268,790,1651,250,W52T2A/C21020420-3-121  /C33PXAU00179     /C45321231-23     /C55321160-07     /C61020420-3-121  /C73PXAU00327     /C85321231-23     /C95321160-07     /EC801531,02030,00941,027,788,07547/EE801537,02030,00941,019,788,07572/F102,-298,34983,790,268/G108371,09102,08371,08369,09182,08640/H108370,09104,08371,08369,09181,08627/I107930,1062,0033,0006,02636,06990/J107923,0905,0035,0003,02623,06694/K1014,00798,3803,0248,0038,02561,0647/L1-03,00794,3814,0249,0040,02561,0654/:`

	// Fixture 6: full PW1100G /REP003 climb report from N662FR (KPHL->KMCO, 18,011 ft).
	fxREP003PW = `A321,030361,1,1,TB000000/REP003,84,01,4/CCN662FR,DEC13,123138,KPHL,KMCO,1807/C0TWP040FT2A02"'/C151,94004,4000,13,0010,0,0100,13,X/CE0038,18011,307,641,1656,217,W52T2A/EE801531,02031,00942,17969,307,641,625/EC801537,02031,00942/H108867,08843,09045,08844,09090,07882/I108870,08843,09048,08844,09077,07872/N10013,08866,-172,0026,103,0670,019/O10014,08868,-172,0024,164,0655,020/P15770,352275,114,17335,0862,05357,029/Q15803,352088,118,18158,0845,05324,019/T10078,0822,0729,1924,0187,0056,5733/U10081,0817,0740,1877,0208,6312,5937/:`
)

func assertFloatPtr(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %v", name, want)
		return
	}
	if math.Abs(*got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", name, *got, want)
	}
}

func assertIntPtr(t *testing.T, name string, got *int, want int) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %d", name, want)
		return
	}
	if *got != want {
		t.Errorf("%s = %d, want %d", name, *got, want)
	}
}

func TestACMSEngineReports(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		check func(t *testing.T, r Result, eng *ACMSEngineReport)
	}{
		{
			name: "REP004 truncated single block (N676FR KSLC->KDEN)",
			text: fxREP004Trunc,
			check: func(t *testing.T, r Result, eng *ACMSEngineReport) {
				if r.Kind != KindOps || r.Identity.Tail != "N676FR" {
					t.Fatalf("kind=%v tail=%q", r.Kind, r.Identity.Tail)
				}
				if eng.Aircraft != "A321" || eng.SeqID != "036756" || eng.Report != "REP004" || eng.ReportName != "Engine Take-Off" {
					t.Errorf("header: %+v", eng)
				}
				if eng.Tail != "N676FR" || eng.Date != "DEC14" || eng.TimeUTC != "18:56:45Z" || eng.Origin != "KSLC" || eng.Dest != "KDEN" || eng.FlightNum != "3220" {
					t.Errorf("context: %+v", eng)
				}
				if eng.FlightPhase != "05" || eng.PhaseName != "Takeoff" || !eng.Truncated {
					t.Errorf("phase=%q/%q truncated=%v", eng.FlightPhase, eng.PhaseName, eng.Truncated)
				}
				if eng.Env == nil {
					t.Fatal("Env is nil")
				}
				assertFloatPtr(t, "TAT", eng.Env.TAT_C, 2.8)
				assertIntPtr(t, "AltFt", eng.Env.AltFt, 5163)
				assertIntPtr(t, "CASKt", eng.Env.CASKt, 166)
				assertFloatPtr(t, "Mach", eng.Env.Mach, 0.278)
				assertIntPtr(t, "GWRaw", eng.Env.GWRaw, 1556)
				assertFloatPtr(t, "CGPct", eng.Env.CGPct, 18.7)
				if eng.Env.DMUSW != "W22T2A" {
					t.Errorf("DMUSW = %q", eng.Env.DMUSW)
				}
				// Unmapped / truncated blocks preserved without error
				if eng.RawBlocks["C4"] != "5" || eng.RawBlocks["C0"] == "" {
					t.Errorf("RawBlocks = %+v", eng.RawBlocks)
				}
				if !strings.Contains(r.Summary, "A321 report 004 (Engine Take-Off) KSLC→KDEN") {
					t.Errorf("summary = %q", r.Summary)
				}
			},
		},
		{
			name: "REP026 part 1 of 2 multi-phase (N676FR KSLC->KDEN)",
			text: fxREP026Part1,
			check: func(t *testing.T, r Result, eng *ACMSEngineReport) {
				if eng.Report != "REP026" || eng.Part != 1 || eng.TotalParts != 2 || !eng.Truncated {
					t.Fatalf("header: %+v", eng)
				}
				if eng.Env == nil {
					t.Fatal("Env is nil")
				}
				assertFloatPtr(t, "Env.TAT", eng.Env.TAT_C, 5.0)
				assertIntPtr(t, "Env.AltFt", eng.Env.AltFt, 3858)
				if eng.Env.CASKt != nil || eng.Env.Mach != nil || eng.Env.GWRaw != nil || eng.Env.CGPct != nil {
					t.Errorf("ground dashes should parse as nil: %+v", eng.Env)
				}
				if len(eng.Engines) != 2 || eng.Engines[0].Serial != "802445" || eng.Engines[1].Serial != "802460" {
					t.Fatalf("engines: %+v", eng.Engines)
				}
				assertIntPtr(t, "Eng1.Hours", eng.Engines[0].Hours, 2017)
				assertIntPtr(t, "Eng1.Cycles", eng.Engines[0].Cycles, 974)

				if len(eng.Phases) != 5 {
					t.Fatalf("got %d phases, want 5", len(eng.Phases))
				}
				// Phase 0 (A): Pre-start
				p0 := eng.Phases[0]
				if p0.Group != "A" || p0.TimeUTC != "17:58:35Z" {
					t.Errorf("phase 0: %+v", p0)
				}
				assertFloatPtr(t, "A.TAT", p0.TAT_C, 5.0)
				assertIntPtr(t, "A.AltFt", p0.AltFt, 3857)

				// Phase 1 (B/D): Eng 1 started, Eng 2 cranking
				p1 := eng.Phases[1]
				if p1.Group != "B/D" || p1.TimeUTC != "18:00:43Z" {
					t.Errorf("phase 1: %+v", p1)
				}
				assertFloatPtr(t, "BD.Eng1.N1", p1.Eng1.N1Pct, 19.80)
				assertFloatPtr(t, "BD.Eng1.N2", p1.Eng1.N2Pct, 60.80)
				assertIntPtr(t, "BD.Eng1.EGT", p1.Eng1.EGT_C, 465)
				assertIntPtr(t, "BD.Eng1.Oil", p1.Eng1.OilPress, 46)
				assertFloatPtr(t, "BD.Eng2.N1", p1.Eng2.N1Pct, 0.0)
				assertFloatPtr(t, "BD.Eng2.N2", p1.Eng2.N2Pct, 6.78)
				assertIntPtr(t, "BD.Eng2.EGT", p1.Eng2.EGT_C, 117)
				if p1.Eng2.N1CmdPct != nil {
					t.Errorf("BD.Eng2.N1CmdPct should be nil for dashes, got %v", *p1.Eng2.N1CmdPct)
				}

				// Phase 2 (E/F): Ground Idle
				p2 := eng.Phases[2]
				if p2.TimeUTC != "18:02:01Z" {
					t.Errorf("phase 2 time: %q", p2.TimeUTC)
				}
				assertFloatPtr(t, "EF.Eng1.N1", p2.Eng1.N1Pct, 18.90)
				assertFloatPtr(t, "EF.Eng1.N2", p2.Eng1.N2Pct, 60.70)
				assertFloatPtr(t, "EF.Eng1.N1Max", p2.Eng1.N1MaxPct, 19.43)
				assertIntPtr(t, "EF.Eng1.EGT", p2.Eng1.EGT_C, 451)
				assertFloatPtr(t, "EF.Eng2.N1", p2.Eng2.N1Pct, 19.22)
				assertIntPtr(t, "EF.Eng2.EGT", p2.Eng2.EGT_C, 452)

				// Phase 3 (G/H): Takeoff
				p3 := eng.Phases[3]
				if p3.TimeUTC != "18:56:08Z" {
					t.Errorf("phase 3 time: %q", p3.TimeUTC)
				}
				assertFloatPtr(t, "GH.Mach", p3.Mach, 0.261)
				assertFloatPtr(t, "GH.Eng1.N1", p3.Eng1.N1Pct, 82.28)
				assertFloatPtr(t, "GH.Eng1.N2", p3.Eng1.N2Pct, 89.21)
				assertIntPtr(t, "GH.Eng1.EGT", p3.Eng1.EGT_C, 822)
				assertIntPtr(t, "GH.Eng1.Oil", p3.Eng1.OilPress, 109)
				assertIntPtr(t, "GH.Eng2.EGT", p3.Eng2.EGT_C, 779)

				// Phase 4 (I/J): Climb (cycles incremented to 975, J1..J5 absent in part 1)
				p4 := eng.Phases[4]
				if p4.TimeUTC != "19:02:07Z" {
					t.Errorf("phase 4 time: %q", p4.TimeUTC)
				}
				assertIntPtr(t, "IJ.Cycles", p4.Cycles, 975)
				assertFloatPtr(t, "IJ.Eng1.N1", p4.Eng1.N1Pct, 88.18)
				assertFloatPtr(t, "IJ.Eng2.N1", p4.Eng2.N1Pct, 88.14)
				if p4.Eng1.EGT_C != nil {
					t.Errorf("part 1 should have nil climb EGT, got %d", *p4.Eng1.EGT_C)
				}
				if _, ok := eng.RawBlocks["I9"]; !ok {
					t.Errorf("truncated /I9 should be preserved in RawBlocks")
				}
				if !strings.Contains(r.Text, "18:56:08Z Takeoff") || !strings.Contains(r.Text, "EGT 822°C") {
					t.Errorf("detail text missing expected takeoff telemetry:\n%s", r.Text)
				}
			},
		},
		{
			name: "REP026 parts 1+2 joined (complete 5 phases including climb J1..J5)",
			text: fxREP026Part1 + strings.TrimPrefix(fxREP026Part2, "A321,036757,2,2,TB000000/"),
			check: func(t *testing.T, r Result, eng *ACMSEngineReport) {
				if eng.Truncated {
					t.Errorf("joined part 1+2 should not be truncated")
				}
				if len(eng.Phases) != 5 {
					t.Fatalf("got %d phases, want 5", len(eng.Phases))
				}
				p4 := eng.Phases[4]
				assertFloatPtr(t, "IJ.TAT", p4.TAT_C, 1.3)
				assertIntPtr(t, "IJ.AltFt", p4.AltFt, 17888)
				assertFloatPtr(t, "IJ.Mach", p4.Mach, 0.581)
				assertIntPtr(t, "IJ.Eng1.EGT", p4.Eng1.EGT_C, 768)
				assertIntPtr(t, "IJ.Eng2.EGT", p4.Eng2.EGT_C, 734)
				assertIntPtr(t, "IJ.Eng1.Oil", p4.Eng1.OilPress, 110)
				assertIntPtr(t, "IJ.Eng2.Oil", p4.Eng2.OilPress, 122)
			},
		},
		{
			name: "REP026 standalone part 2 of 2 continuation",
			text: fxREP026Part2,
			check: func(t *testing.T, r Result, eng *ACMSEngineReport) {
				if r.Kind != KindOps || eng.Part != 2 || eng.TotalParts != 2 || eng.SeqID != "036757" {
					t.Fatalf("cont: kind=%v eng=%+v", r.Kind, eng)
				}
				if len(eng.Phases) != 1 {
					t.Fatalf("got %d phases, want 1", len(eng.Phases))
				}
				assertIntPtr(t, "J.AltFt", eng.Phases[0].AltFt, 17888)
				assertIntPtr(t, "J.Eng1.EGT", eng.Phases[0].Eng1.EGT_C, 768)
				assertFloatPtr(t, "J.Eng1.N1", eng.Phases[0].Eng1.N1Pct, 88.12)
				assertFloatPtr(t, "J.Eng2.N2", eng.Phases[0].Eng2.N2Pct, 90.82)
			},
		},
		{
			name: "REP004 full N662FR with embedded #DFB markers",
			text: fxREP004FullDFB,
			check: func(t *testing.T, r Result, eng *ACMSEngineReport) {
				if r.Kind != KindOps || r.Identity.Tail != "N662FR" || eng.Truncated {
					t.Fatalf("kind=%v tail=%q truncated=%v", r.Kind, r.Identity.Tail, eng.Truncated)
				}
				assertFloatPtr(t, "TAT", eng.Env.TAT_C, 20.5)
				assertIntPtr(t, "AltFt", eng.Env.AltFt, 1079)
				assertIntPtr(t, "CASKt", eng.Env.CASKt, 171)
				assertFloatPtr(t, "Mach", eng.Env.Mach, 0.263)
				if len(eng.Engines) != 2 || eng.Engines[0].Serial != "801531" || eng.Engines[1].Serial != "801537" {
					t.Fatalf("engines: %+v", eng.Engines)
				}
				if len(eng.Phases) != 1 {
					t.Fatalf("phases: %d", len(eng.Phases))
				}
				p := eng.Phases[0]
				assertFloatPtr(t, "Eng1.N1", p.Eng1.N1Pct, 83.20)
				assertFloatPtr(t, "Eng1.N2", p.Eng1.N2Pct, 91.19)
				assertIntPtr(t, "Eng1.EGT", p.Eng1.EGT_C, 886)
				assertIntPtr(t, "Eng1.FF", p.Eng1.FuelFlow, 7337)
				assertFloatPtr(t, "Eng2.N1", p.Eng2.N1Pct, 83.22)
				assertFloatPtr(t, "Eng2.N2", p.Eng2.N2Pct, 91.18)
				assertIntPtr(t, "Eng2.EGT", p.Eng2.EGT_C, 820)
				assertIntPtr(t, "Eng2.FF", p.Eng2.FuelFlow, 7227)
				// Verify embedded #DFB was stripped from raw blocks like C4 too
				if strings.Contains(eng.RawBlocks["C4"], "#DFB") || !strings.HasPrefix(eng.RawBlocks["C4"], "5321231-23") {
					t.Errorf("C4 still corrupted by #DFB: %q", eng.RawBlocks["C4"])
				}
			},
		},
		{
			name: "REP001 PW1100G cruise (N662FR KMCO->KPHL)",
			text: fxREP001PW,
			check: func(t *testing.T, r Result, eng *ACMSEngineReport) {
				if len(eng.Phases) != 1 {
					t.Fatalf("phases: %d", len(eng.Phases))
				}
				assertFloatPtr(t, "TAT", eng.Env.TAT_C, -29.8)
				assertIntPtr(t, "AltFt", eng.Env.AltFt, 34986)
				assertFloatPtr(t, "Mach", eng.Env.Mach, 0.790)
				p := eng.Phases[0]
				assertFloatPtr(t, "Eng1.N1", p.Eng1.N1Pct, 83.71)
				assertFloatPtr(t, "Eng1.N2", p.Eng1.N2Pct, 91.02)
				assertIntPtr(t, "Eng1.FF", p.Eng1.FuelFlow, 2561)
				assertIntPtr(t, "Eng1.EGT", p.Eng1.EGT_C, 647)
				assertIntPtr(t, "Eng2.EGT", p.Eng2.EGT_C, 654)
			},
		},
		{
			name: "REP003 PW1100G climb (N662FR KPHL->KMCO)",
			text: fxREP003PW,
			check: func(t *testing.T, r Result, eng *ACMSEngineReport) {
				if len(eng.Phases) != 1 {
					t.Fatalf("phases: %d", len(eng.Phases))
				}
				if len(eng.Engines) != 2 || eng.Engines[0].Serial != "801531" || eng.Engines[1].Serial != "801537" {
					t.Fatalf("engines: %+v", eng.Engines)
				}
				p := eng.Phases[0]
				assertFloatPtr(t, "Eng1.N1", p.Eng1.N1Pct, 88.67)
				assertFloatPtr(t, "Eng1.N2", p.Eng1.N2Pct, 90.90)
				assertIntPtr(t, "Eng1.FF", p.Eng1.FuelFlow, 5770)
				assertIntPtr(t, "Eng1.EGT", p.Eng1.EGT_C, 729)
				assertIntPtr(t, "Eng1.Oil", p.Eng1.OilPress, 103)
				assertIntPtr(t, "Eng2.EGT", p.Eng2.EGT_C, 740)
				assertIntPtr(t, "Eng2.Oil", p.Eng2.OilPress, 164)
			},
		},
		{
			name: "Negative sea-level pressure altitude in /CE",
			text: `A321,030392,1,2,TB000000/REP026,84,01,4/CCN662FR,DEC13,180051,KMCO,MGGT,0187/C0TWP040FT2A02"'/C111,97152,4000, 6,0000,1,00X0,06,1/CE0268,-0071,---,---,----,---,W52T2A`,
			check: func(t *testing.T, r Result, eng *ACMSEngineReport) {
				assertFloatPtr(t, "TAT", eng.Env.TAT_C, 26.8)
				assertIntPtr(t, "AltFt", eng.Env.AltFt, -71)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Decode(Message{Label: "H1", Text: tc.text})
			if err != nil {
				t.Fatalf("Decode error: %v", err)
			}
			eng, ok := r.Fields["acms_engine"].(*ACMSEngineReport)
			if !ok || eng == nil {
				t.Fatalf("missing acms_engine field; kind=%v summary=%q fields=%+v", r.Kind, r.Summary, r.Fields)
			}
			tc.check(t, r, eng)
		})
	}
}
