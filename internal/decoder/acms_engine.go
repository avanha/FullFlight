package decoder

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ACMSEngineReport is the decoded telemetry of an Airbus A320-family FOMAX/AID ACMS report
// (such as REP001 cruise, REP003 climb, REP004 take-off, and REP026 multi-phase engine reports).
// Fields that are sent as dashes ("---", "----") or X's on the ground are left nil rather than
// failing; unmapped blocks are kept verbatim in RawBlocks.
type ACMSEngineReport struct {
	Aircraft    string              `json:"aircraft"`
	SeqID       string              `json:"seq_id,omitempty"`
	Part        int                 `json:"part,omitempty"`
	TotalParts  int                 `json:"total_parts,omitempty"`
	Trigger     string              `json:"trigger,omitempty"`
	Report      string              `json:"report"`
	ReportName  string              `json:"report_name,omitempty"`
	Revision    string              `json:"revision,omitempty"`
	Subformat   string              `json:"subformat,omitempty"`
	FormatCode  string              `json:"format_code,omitempty"`
	Tail        string              `json:"tail,omitempty"`
	Date        string              `json:"date,omitempty"`
	TimeUTC     string              `json:"time_utc,omitempty"`
	Origin      string              `json:"origin,omitempty"`
	Dest        string              `json:"dest,omitempty"`
	FlightNum   string              `json:"flight_num,omitempty"`
	FlightPhase string              `json:"flight_phase,omitempty"`
	PhaseName   string              `json:"phase_name,omitempty"`
	Env         *ACMSEnv            `json:"env,omitempty"`
	Engines     []ACMSEngineID      `json:"engines,omitempty"`
	Phases      []ACMSPhaseSnapshot `json:"phases,omitempty"`
	Truncated   bool                `json:"truncated,omitempty"`
	RawBlocks   map[string]string   `json:"raw_blocks,omitempty"`
}

// ACMSEnv is the Airbus ACMS /CE environmental block (confirmed against printed column headers:
// TAT ALT CAS MN GW CG DMU/SW).
type ACMSEnv struct {
	TAT_C *float64 `json:"tat_c,omitempty"`  // Total Air Temperature, °C (col 0 / 10)
	AltFt *int     `json:"alt_ft,omitempty"` // Pressure altitude, ft (col 1; may be negative near sea level)
	CASKt *int     `json:"cas_kt,omitempty"` // Computed Airspeed, kt (col 2)
	Mach  *float64 `json:"mach,omitempty"`   // Mach number (col 3 / 1000)
	GWRaw *int     `json:"gw_raw,omitempty"` // Gross weight as sent (×100 lb for US carriers, ×10 kg for metric)
	CGPct *float64 `json:"cg_pct,omitempty"` // Center of Gravity, % MAC (col 5 / 10)
	DMUSW string   `json:"dmu_sw,omitempty"` // DMU / engine software tag (col 6, e.g. "W22T2A")
}

// ACMSEngineID holds an engine's serial number, cumulative operating hours and cycles.
type ACMSEngineID struct {
	Engine int    `json:"engine"`
	Serial string `json:"serial,omitempty"`
	Hours  *int   `json:"hours,omitempty"`
	Cycles *int   `json:"cycles,omitempty"`
}

// ACMSPhaseSnapshot is one chronological flight-phase snapshot (REP026 carries up to five:
// pre-start, engine start, ground idle, takeoff, climb; REP001/003/004 carry one).
type ACMSPhaseSnapshot struct {
	Group     string          `json:"group"`
	Label     string          `json:"label,omitempty"`
	PhaseCode string          `json:"phase_code,omitempty"`
	TimeUTC   string          `json:"time_utc,omitempty"`
	TAT_C     *float64        `json:"tat_c,omitempty"`
	AltFt     *int            `json:"alt_ft,omitempty"`
	Mach      *float64        `json:"mach,omitempty"`
	Hours     *int            `json:"hours,omitempty"`
	Cycles    *int            `json:"cycles,omitempty"`
	Eng1      *ACMSEngineData `json:"eng1,omitempty"`
	Eng2      *ACMSEngineData `json:"eng2,omitempty"`
}

// ACMSEngineData holds the verified engine parameters for one engine in a snapshot.
type ACMSEngineData struct {
	N1Pct    *float64 `json:"n1_pct,omitempty"`     // Actual N1, %
	N2Pct    *float64 `json:"n2_pct,omitempty"`     // Actual N2, %
	N1CmdPct *float64 `json:"n1_cmd_pct,omitempty"` // Commanded N1, %
	N1SelPct *float64 `json:"n1_sel_pct,omitempty"` // Selected / rating N1, %
	N1MaxPct *float64 `json:"n1_max_pct,omitempty"` // Max / corrected N1, %
	EGT_C    *int     `json:"egt_c,omitempty"`      // Exhaust Gas Temperature, °C
	FuelFlow *int     `json:"fuel_flow,omitempty"`  // Fuel flow (lb/h) where verified
	OilPress *int     `json:"oil_press,omitempty"`  // Oil pressure (psi) where verified
}

var (
	// Full ACMS header: A321,036756,1,1,TB000000/REP004,84,01,4/...
	acmsHeaderFullRe = regexp.MustCompile(`^(A3\d\d),(\d+),(\d+),(\d+),(TB\w+)/REP(\d+),([^,]*),([^,]*),([^/]*)/`)
	// Continuation part (e.g. part 2 of 2 of REP026): A321,036757,2,2,TB000000/...
	acmsContHeadRe = regexp.MustCompile(`^(A3\d\d),(\d+),(\d+),(\d+),(TB\w+)/`)
	acmsBlockTagRe = regexp.MustCompile(`^[A-Z0-9]{2}`)
)

var acmsReportNames = map[string]string{
	"001": "Engine Cruise",
	"002": "Cruise Performance",
	"003": "Engine Climb",
	"004": "Engine Take-Off",
	"005": "Engine On-Request",
	"006": "Gas Path Advisory",
	"007": "Engine Mechanical Advisory",
	"009": "Engine Divergence",
	"010": "Engine Start",
	"019": "Maintenance Report",
	"020": "Engine Event",
	"026": "Multi-Phase Engine",
}

var acmsPhaseNames = map[string]string{
	"01": "Preflight",
	"02": "Taxi / Idle",
	"03": "Takeoff Init",
	"04": "Takeoff Roll",
	"05": "Takeoff",
	"06": "Cruise",
	"07": "Descent",
	"08": "Approach",
	"09": "Rollout",
	"10": "Shutdown",
	"11": "Engine Start",
	"51": "Climb",
}

// cleanACMS strips carriage returns and any repeated #DFB sublabel markers that VDL2
// multi-block reassembly inserts at 206-character block boundaries.
func cleanACMS(text string) string {
	t := strings.TrimSpace(strings.ReplaceAll(text, "\r", ""))
	if strings.Contains(t, "#DFB") {
		stripped := strings.ReplaceAll(t, "#DFB", "")
		if acmsContHeadRe.MatchString(stripped) {
			t = stripped
		}
	}
	return t
}

// parseOptInt parses a signed decimal integer field, returning nil for dashes ("---"),
// placeholders ("XXXXX", "EEEEE"), or empty strings.
func parseOptInt(s string) *int {
	s = strings.TrimSpace(s)
	if s == "" || isBlankPlaceholder(s) {
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	return &v
}

// parseScaled parses an integer field divided by scale (e.g. 10 for tenths, 100 for hundredths,
// 1000 for Mach thousandths), returning nil for dashes or invalid values.
func parseScaled(s string, scale float64) *float64 {
	n := parseOptInt(s)
	if n == nil {
		return nil
	}
	v := math.Round(float64(*n)/scale*scale) / scale
	return &v
}

// parsePct2 parses a 5-digit percentage in hundredths (e.g. "01890" -> 18.90, "08228" -> 82.28),
// rejecting values outside [0, 150] or truncated fields shorter than 4 digits.
func parsePct2(s string) *float64 {
	s = strings.TrimSpace(s)
	if len(s) < 4 || isBlankPlaceholder(s) {
		return nil
	}
	n := parseOptInt(s)
	if n == nil || *n < 0 || *n > 15000 {
		return nil
	}
	v := float64(*n) / 100.0
	return &v
}

func isBlankPlaceholder(s string) bool {
	if s == "" {
		return true
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '-', 'X', 'E', ' ':
		default:
			return false
		}
	}
	return true
}

func formatHMS(s string) string {
	s = strings.TrimSpace(s)
	if len(s) != 6 {
		return ""
	}
	hh, e1 := strconv.Atoi(s[:2])
	mm, e2 := strconv.Atoi(s[2:4])
	ss, e3 := strconv.Atoi(s[4:])
	if e1 != nil || e2 != nil || e3 != nil || hh > 23 || mm > 59 || ss > 59 {
		return ""
	}
	return s[:2] + ":" + s[2:4] + ":" + s[4:] + "Z"
}

func splitACMSBlocks(body string) (blocks map[string]string, order []string, terminated bool) {
	blocks = map[string]string{}
	parts := strings.Split(body, "/")
	for i, raw := range parts {
		if raw == "" {
			continue
		}
		if raw == ":" {
			terminated = true
			continue
		}
		// Strip trailing ":" if attached to the last segment without a slash.
		if i == len(parts)-1 && strings.HasSuffix(raw, ":") {
			terminated = true
			raw = strings.TrimSuffix(raw, ":")
		}
		if len(raw) < 2 || !acmsBlockTagRe.MatchString(raw[:2]) {
			continue
		}
		tag, val := raw[:2], raw[2:]
		if _, exists := blocks[tag]; !exists {
			order = append(order, tag)
		}
		blocks[tag] = val
	}
	return blocks, order, terminated
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func col(cols []string, i int) string {
	if i < 0 || i >= len(cols) {
		return ""
	}
	return cols[i]
}

func parseACMSEnvCols(cols []string) *ACMSEnv {
	if len(cols) < 2 {
		return nil
	}
	env := &ACMSEnv{
		TAT_C: parseScaled(col(cols, 0), 10),
		AltFt: parseOptInt(col(cols, 1)),
		CASKt: parseOptInt(col(cols, 2)),
		Mach:  parseScaled(col(cols, 3), 1000),
		GWRaw: parseOptInt(col(cols, 4)),
		CGPct: parseScaled(col(cols, 5), 10),
	}
	if sw := col(cols, 6); sw != "" && !isBlankPlaceholder(sw) {
		env.DMUSW = sw
	}
	if env.TAT_C == nil && env.AltFt == nil && env.CASKt == nil && env.Mach == nil && env.GWRaw == nil && env.CGPct == nil && env.DMUSW == "" {
		return nil
	}
	return env
}

// ParseACMSEngine decodes an Airbus A320-family FOMAX/AID ACMS telemetry message
// (REP001, REP003, REP004, REP026, and any /REPnnn report carrying /CE environmental data).
func ParseACMSEngine(text string) (*ACMSEngineReport, bool) {
	t := cleanACMS(text)
	h := acmsHeaderFullRe.FindStringSubmatch(t)
	if h == nil {
		return parseACMSContinuation(t)
	}
	part, _ := strconv.Atoi(h[3])
	total, _ := strconv.Atoi(h[4])
	repNum := h[6]
	body := t[len(h[0]):]
	blocks, order, terminated := splitACMSBlocks(body)
	if len(blocks) == 0 {
		return nil, false
	}

	r := &ACMSEngineReport{
		Aircraft:   h[1],
		SeqID:      h[2],
		Part:       part,
		TotalParts: total,
		Trigger:    h[5],
		Report:     "REP" + repNum,
		ReportName: acmsReportNames[repNum],
		Revision:   h[7],
		Subformat:  h[8],
		FormatCode: h[9],
	}
	mapped := map[string]bool{}

	// /CC context block: tail,MMMDD,HHMMSS,origin,dest,flight_num
	if cc, ok := blocks["CC"]; ok {
		mapped["CC"] = true
		c := splitCSV(cc)
		r.Tail = col(c, 0)
		r.Date = col(c, 1)
		r.TimeUTC = formatHMS(col(c, 2))
		if o := col(c, 3); o != "" && o != "XXXX" {
			r.Origin = icaoOf(o)
		}
		if d := col(c, 4); d != "" && d != "XXXX" {
			r.Dest = d
		}
		r.FlightNum = col(c, 5)
	}

	// /C1 flight phase & status block
	if c1, ok := blocks["C1"]; ok {
		c := splitCSV(c1)
		if ph := col(c, 0); ph != "" {
			r.FlightPhase = ph
			r.PhaseName = acmsPhaseNames[ph]
		}
	}

	// /CE environmental block
	if ce, ok := blocks["CE"]; ok {
		mapped["CE"] = true
		r.Env = parseACMSEnvCols(splitCSV(ce))
	}

	// Detect Pratt & Whitney PW1100G-JM FOMAX/AID format (C0 starts with TWP or DMU/SW starts with W).
	isPW := strings.HasPrefix(blocks["C0"], "TWP") || (r.Env != nil && strings.HasPrefix(r.Env.DMUSW, "W"))

	switch repNum {
	case "026":
		parseREP026(r, blocks, mapped)
	case "004":
		if isPW {
			parsePWREP004(r, blocks, mapped)
		}
	case "001":
		if isPW {
			parsePWREP001(r, blocks, mapped)
		}
	case "003":
		if isPW {
			parsePWREP003(r, blocks, mapped)
		}
	}

	// Mark truncated if multi-part incomplete or missing closing "/:" terminator.
	if (r.TotalParts > 1 && r.Part < r.TotalParts) || !terminated {
		// If part 2 of REP026 was stitched on, terminated is true and J1..J3 are present.
		if !terminated {
			r.Truncated = true
		}
	}

	// Preserve all unmapped blocks verbatim.
	raw := map[string]string{}
	for _, tag := range order {
		if !mapped[tag] {
			raw[tag] = blocks[tag]
		}
	}
	if len(raw) > 0 {
		r.RawBlocks = raw
	}

	// Only treat as an ACMS telemetry report if we got at least /CE or engine phases/IDs.
	if r.Env == nil && len(r.Engines) == 0 && len(r.Phases) == 0 {
		return nil, false
	}
	return r, true
}

// parseACMSContinuation handles a standalone part 2/2 of a multi-part REP026
// (e.g. A321,036757,2,2,TB000000/0,00000/I0.../J1.../J2.../J3.../:).
func parseACMSContinuation(t string) (*ACMSEngineReport, bool) {
	h := acmsContHeadRe.FindStringSubmatch(t)
	if h == nil {
		return nil, false
	}
	part, _ := strconv.Atoi(h[3])
	total, _ := strconv.Atoi(h[4])
	if part < 2 || total < 2 {
		return nil, false
	}
	body := t[len(h[0]):]
	blocks, order, terminated := splitACMSBlocks(body)
	// Only decode as a REP026 climb continuation if it carries the J1/J2/J3 climb snapshot.
	if blocks["J1"] == "" || blocks["J2"] == "" || blocks["J3"] == "" {
		return nil, false
	}
	r := &ACMSEngineReport{
		Aircraft:   h[1],
		SeqID:      h[2],
		Part:       part,
		TotalParts: total,
		Trigger:    h[5],
		Report:     "REP026",
		ReportName: "Multi-Phase Engine (part " + h[3] + "/" + h[4] + ")",
		Truncated:  !terminated,
	}
	mapped := map[string]bool{}
	ph := ACMSPhaseSnapshot{Group: "I/J", Label: "Climb"}
	fillPairDFHJ(&ph, "J1", "J2", "J3", "J4", "J5", blocks, mapped)
	r.Phases = append(r.Phases, ph)
	raw := map[string]string{}
	for _, tag := range order {
		if !mapped[tag] {
			raw[tag] = blocks[tag]
		}
	}
	if len(raw) > 0 {
		r.RawBlocks = raw
	}
	return r, true
}

// parseREP026 extracts the five chronological phase snapshots from a PW1100G /REP026:
//   - A: pre-start at gate (A1/A2 serials/hours/cycles, A3 time/TAT/ALT)
//   - B/D: engine 1 start / engine 2 crank (B1 time, B9/B0 fan/core, D1 env, D2/D3 EGT/N1/N2, D4/D5 oil pressure)
//   - E/F: both engines at ground idle (E1 time, E7/E8 fan/core, F1 env, F2/F3 EGT, F4/F5 oil pressure)
//   - G/H: takeoff roll (G1 time, G7/G8 fan/core, H1 env+Mach, H2/H3 EGT, H4/H5 oil pressure)
//   - I/J: climb (I1 time+cycles, I7/I8 fan/core; J1..J5 when part 2/2 is present)
func parseREP026(r *ACMSEngineReport, blocks map[string]string, mapped map[string]bool) {
	// Engine serials, hours and cycles from A1 (Eng 1) and A2 (Eng 2).
	if a1, ok := blocks["A1"]; ok {
		mapped["A1"] = true
		c := splitCSV(a1)
		if len(c) >= 3 {
			r.Engines = append(r.Engines, ACMSEngineID{
				Engine: 1,
				Serial: col(c, 0),
				Hours:  parseOptInt(col(c, 1)),
				Cycles: parseOptInt(col(c, 2)),
			})
		}
	}
	if a2, ok := blocks["A2"]; ok {
		mapped["A2"] = true
		c := splitCSV(a2)
		if len(c) >= 3 {
			r.Engines = append(r.Engines, ACMSEngineID{
				Engine: 2,
				Serial: col(c, 0),
				Hours:  parseOptInt(col(c, 1)),
				Cycles: parseOptInt(col(c, 2)),
			})
		}
	}

	// Phase A: Pre-start
	if a3, ok := blocks["A3"]; ok {
		mapped["A3"] = true
		c := splitCSV(a3)
		ph := ACMSPhaseSnapshot{
			Group:   "A",
			Label:   "Pre-start",
			TimeUTC: formatHMS(col(c, 0)),
			TAT_C:   parseScaled(col(c, 1), 10),
			AltFt:   parseOptInt(col(c, 2)),
		}
		if a1, ok := blocks["A1"]; ok {
			a1c := splitCSV(a1)
			ph.Hours = parseOptInt(col(a1c, 1))
			ph.Cycles = parseOptInt(col(a1c, 2))
			ph.PhaseCode = col(a1c, 4)
		}
		if a4, ok := blocks["A4"]; ok {
			mapped["A4"] = true
			ac := splitCSV(a4)
			ph.Eng1 = &ACMSEngineData{N1Pct: parsePct2(col(ac, 0)), N2Pct: parsePct2(col(ac, 1))}
		}
		if a5, ok := blocks["A5"]; ok {
			mapped["A5"] = true
			ac := splitCSV(a5)
			ph.Eng2 = &ACMSEngineData{N1Pct: parsePct2(col(ac, 0)), N2Pct: parsePct2(col(ac, 1))}
		}
		r.Phases = append(r.Phases, ph)
	}

	// Phase B/D: Engine Start
	if b1, ok := blocks["B1"]; ok {
		mapped["B1"] = true
		c := splitCSV(b1)
		ph := ACMSPhaseSnapshot{
			Group:     "B/D",
			Label:     "Engine Start",
			Hours:     parseOptInt(col(c, 0)),
			Cycles:    parseOptInt(col(c, 1)),
			TimeUTC:   formatHMS(col(c, 2)),
			PhaseCode: col(c, 3),
		}
		if b9, ok := blocks["B9"]; ok {
			mapped["B9"] = true
			ph.Eng1 = parseFanCore(splitCSV(b9), 0)
		}
		if b0, ok := blocks["B0"]; ok {
			mapped["B0"] = true
			ph.Eng2 = parseFanCore(splitCSV(b0), 0)
		}
		fillPairDFHJ(&ph, "D1", "D2", "D3", "D4", "D5", blocks, mapped)
		r.Phases = append(r.Phases, ph)
	}

	// Phases E/F (Ground Idle), G/H (Takeoff), I/J (Climb)
	type groupDef struct {
		group, label                   string
		t1, e7, e8, p1, p2, p3, p4, p5 string
	}
	defs := []groupDef{
		{"E/F", "Ground Idle", "E1", "E7", "E8", "F1", "F2", "F3", "F4", "F5"},
		{"G/H", "Takeoff", "G1", "G7", "G8", "H1", "H2", "H3", "H4", "H5"},
		{"I/J", "Climb", "I1", "I7", "I8", "J1", "J2", "J3", "J4", "J5"},
	}
	for _, g := range defs {
		b, ok := blocks[g.t1]
		if !ok {
			continue
		}
		mapped[g.t1] = true
		c := splitCSV(b)
		ph := ACMSPhaseSnapshot{
			Group:     g.group,
			Label:     g.label,
			Hours:     parseOptInt(col(c, 0)),
			Cycles:    parseOptInt(col(c, 1)),
			TimeUTC:   formatHMS(col(c, 2)),
			PhaseCode: col(c, 3),
		}
		if s, ok := blocks[g.e7]; ok {
			mapped[g.e7] = true
			ph.Eng1 = parseFanCore(splitCSV(s), 1)
		}
		if s, ok := blocks[g.e8]; ok {
			mapped[g.e8] = true
			ph.Eng2 = parseFanCore(splitCSV(s), 1)
		}
		fillPairDFHJ(&ph, g.p1, g.p2, g.p3, g.p4, g.p5, blocks, mapped)
		r.Phases = append(r.Phases, ph)
	}
}

// parseFanCore reads N1, N2, N1_cmd, N1_sel, N1_max starting at offset (0 for B9/B0, 1 for E7/E8, G7/G8, I7/I8).
func parseFanCore(cols []string, off int) *ACMSEngineData {
	e := &ACMSEngineData{
		N1Pct:    parsePct2(col(cols, off)),
		N2Pct:    parsePct2(col(cols, off+1)),
		N1CmdPct: parsePct2(col(cols, off+2)),
		N1SelPct: parsePct2(col(cols, off+3)),
		N1MaxPct: parsePct2(col(cols, off+4)),
	}
	if e.N1Pct == nil && e.N2Pct == nil && e.N1CmdPct == nil && e.N1SelPct == nil && e.N1MaxPct == nil {
		return nil
	}
	return e
}

func fillPairDFHJ(ph *ACMSPhaseSnapshot, envTag, e1Tag, e2Tag, o1Tag, o2Tag string, blocks map[string]string, mapped map[string]bool) {
	if s, ok := blocks[envTag]; ok {
		mapped[envTag] = true
		c := splitCSV(s)
		ph.TAT_C = parseScaled(col(c, 0), 10)
		ph.AltFt = parseOptInt(col(c, 1))
		ph.Mach = parseScaled(col(c, 2), 1000)
	}
	fillEng := func(dst **ACMSEngineData, tag, oilTag string) {
		if s, ok := blocks[tag]; ok {
			mapped[tag] = true
			c := splitCSV(s)
			if *dst == nil {
				*dst = &ACMSEngineData{}
			}
			if egt := parseOptInt(col(c, 3)); egt != nil {
				(*dst).EGT_C = egt
			}
			if (*dst).N1Pct == nil {
				(*dst).N1Pct = parsePct2(col(c, 4))
			}
			if (*dst).N2Pct == nil {
				(*dst).N2Pct = parsePct2(col(c, 6))
			}
		}
		if s, ok := blocks[oilTag]; ok {
			mapped[oilTag] = true
			c := splitCSV(s)
			if p := parseOptInt(col(c, 4)); p != nil {
				if *dst == nil {
					*dst = &ACMSEngineData{}
				}
				(*dst).OilPress = p
			}
		}
	}
	fillEng(&ph.Eng1, e1Tag, o1Tag)
	fillEng(&ph.Eng2, e2Tag, o2Tag)
}

// parsePWREP004 extracts PW1100G Engine Take-Off Report (/REP004) engine IDs and parameters:
// EC/EE (serial, hours, cycles, N1, N1_cmd, N1_max), F1/G1 (N2), R1/R2 (fuel flow), S1/S2 (EGT).
func parsePWREP004(r *ACMSEngineReport, blocks map[string]string, mapped map[string]bool) {
	var e1, e2 *ACMSEngineData
	if s, ok := blocks["EC"]; ok {
		mapped["EC"] = true
		c := splitCSV(s)
		if len(c) >= 3 {
			r.Engines = append(r.Engines, ACMSEngineID{Engine: 1, Serial: col(c, 0), Hours: parseOptInt(col(c, 1)), Cycles: parseOptInt(col(c, 2))})
		}
		if len(c) >= 6 {
			e1 = &ACMSEngineData{N1Pct: parsePct2(col(c, 3)), N1CmdPct: parsePct2(col(c, 4)), N1MaxPct: parsePct2(col(c, 5))}
		}
	}
	if s, ok := blocks["EE"]; ok {
		mapped["EE"] = true
		c := splitCSV(s)
		if len(c) >= 3 {
			r.Engines = append(r.Engines, ACMSEngineID{Engine: 2, Serial: col(c, 0), Hours: parseOptInt(col(c, 1)), Cycles: parseOptInt(col(c, 2))})
		}
		if len(c) >= 6 {
			e2 = &ACMSEngineData{N1Pct: parsePct2(col(c, 3)), N1CmdPct: parsePct2(col(c, 4)), N1MaxPct: parsePct2(col(c, 5))}
		}
	}
	if s, ok := blocks["F1"]; ok {
		mapped["F1"] = true
		if n2 := parsePct2(col(splitCSV(s), 0)); n2 != nil {
			if e1 == nil {
				e1 = &ACMSEngineData{}
			}
			e1.N2Pct = n2
		}
	}
	if s, ok := blocks["G1"]; ok {
		mapped["G1"] = true
		if n2 := parsePct2(col(splitCSV(s), 0)); n2 != nil {
			if e2 == nil {
				e2 = &ACMSEngineData{}
			}
			e2.N2Pct = n2
		}
	}
	if s, ok := blocks["R1"]; ok {
		mapped["R1"] = true
		if ff := parseOptInt(col(splitCSV(s), 2)); ff != nil {
			if e1 == nil {
				e1 = &ACMSEngineData{}
			}
			e1.FuelFlow = ff
		}
	}
	if s, ok := blocks["R2"]; ok {
		mapped["R2"] = true
		if ff := parseOptInt(col(splitCSV(s), 2)); ff != nil {
			if e2 == nil {
				e2 = &ACMSEngineData{}
			}
			e2.FuelFlow = ff
		}
	}
	if s, ok := blocks["S1"]; ok {
		mapped["S1"] = true
		if egt := parseOptInt(col(splitCSV(s), 5)); egt != nil {
			if e1 == nil {
				e1 = &ACMSEngineData{}
			}
			e1.EGT_C = egt
		}
	}
	if s, ok := blocks["S2"]; ok {
		mapped["S2"] = true
		if egt := parseOptInt(col(splitCSV(s), 5)); egt != nil {
			if e2 == nil {
				e2 = &ACMSEngineData{}
			}
			e2.EGT_C = egt
		}
	}
	if e1 != nil || e2 != nil {
		ph := ACMSPhaseSnapshot{Group: "TO", Label: "Takeoff", PhaseCode: r.FlightPhase, TimeUTC: r.TimeUTC, Eng1: e1, Eng2: e2}
		if r.Env != nil {
			ph.TAT_C, ph.AltFt, ph.Mach = r.Env.TAT_C, r.Env.AltFt, r.Env.Mach
		}
		r.Phases = append(r.Phases, ph)
	}
}

// parsePWREP001 extracts PW1100G Engine Cruise Report (/REP001):
// EC/EE (serial, hours, cycles), G1/H1 (N1, N2, N1_cmd, N1_sel), K1/L1 (fuel flow col 5, EGT col 6).
func parsePWREP001(r *ACMSEngineReport, blocks map[string]string, mapped map[string]bool) {
	if s, ok := blocks["EC"]; ok {
		mapped["EC"] = true
		c := splitCSV(s)
		if len(c) >= 3 {
			r.Engines = append(r.Engines, ACMSEngineID{Engine: 1, Serial: col(c, 0), Hours: parseOptInt(col(c, 1)), Cycles: parseOptInt(col(c, 2))})
		}
	}
	if s, ok := blocks["EE"]; ok {
		mapped["EE"] = true
		c := splitCSV(s)
		if len(c) >= 3 {
			r.Engines = append(r.Engines, ACMSEngineID{Engine: 2, Serial: col(c, 0), Hours: parseOptInt(col(c, 1)), Cycles: parseOptInt(col(c, 2))})
		}
	}
	var e1, e2 *ACMSEngineData
	if s, ok := blocks["G1"]; ok {
		mapped["G1"] = true
		e1 = parseFanCore(splitCSV(s), 0)
	}
	if s, ok := blocks["H1"]; ok {
		mapped["H1"] = true
		e2 = parseFanCore(splitCSV(s), 0)
	}
	if s, ok := blocks["K1"]; ok {
		mapped["K1"] = true
		c := splitCSV(s)
		if e1 == nil {
			e1 = &ACMSEngineData{}
		}
		e1.FuelFlow = parseOptInt(col(c, 5))
		e1.EGT_C = parseOptInt(col(c, 6))
	}
	if s, ok := blocks["L1"]; ok {
		mapped["L1"] = true
		c := splitCSV(s)
		if e2 == nil {
			e2 = &ACMSEngineData{}
		}
		e2.FuelFlow = parseOptInt(col(c, 5))
		e2.EGT_C = parseOptInt(col(c, 6))
	}
	if e1 != nil || e2 != nil {
		ph := ACMSPhaseSnapshot{Group: "CRZ", Label: "Cruise", PhaseCode: r.FlightPhase, TimeUTC: r.TimeUTC, Eng1: e1, Eng2: e2}
		if r.Env != nil {
			ph.TAT_C, ph.AltFt, ph.Mach = r.Env.TAT_C, r.Env.AltFt, r.Env.Mach
		}
		r.Phases = append(r.Phases, ph)
	}
}

// parsePWREP003 extracts PW1100G Engine Climb Report (/REP003):
// EE/EC (Eng 1 / Eng 2 serial, hours, cycles), H1/I1 (N1 col 0, N1_cmd col 1, N2 col 4),
// P1/Q1 (fuel flow col 0), T1/U1 (EGT col 2), N1/O1 (oil pressure col 4).
func parsePWREP003(r *ACMSEngineReport, blocks map[string]string, mapped map[string]bool) {
	if s, ok := blocks["EE"]; ok {
		mapped["EE"] = true
		c := splitCSV(s)
		if len(c) >= 3 {
			r.Engines = append(r.Engines, ACMSEngineID{Engine: 1, Serial: col(c, 0), Hours: parseOptInt(col(c, 1)), Cycles: parseOptInt(col(c, 2))})
		}
	}
	if s, ok := blocks["EC"]; ok {
		mapped["EC"] = true
		c := splitCSV(s)
		if len(c) >= 3 {
			r.Engines = append(r.Engines, ACMSEngineID{Engine: 2, Serial: col(c, 0), Hours: parseOptInt(col(c, 1)), Cycles: parseOptInt(col(c, 2))})
		}
	}
	var e1, e2 *ACMSEngineData
	if s, ok := blocks["H1"]; ok {
		mapped["H1"] = true
		c := splitCSV(s)
		e1 = &ACMSEngineData{N1Pct: parsePct2(col(c, 0)), N1CmdPct: parsePct2(col(c, 1)), N2Pct: parsePct2(col(c, 4))}
	}
	if s, ok := blocks["I1"]; ok {
		mapped["I1"] = true
		c := splitCSV(s)
		e2 = &ACMSEngineData{N1Pct: parsePct2(col(c, 0)), N1CmdPct: parsePct2(col(c, 1)), N2Pct: parsePct2(col(c, 4))}
	}
	if s, ok := blocks["P1"]; ok {
		mapped["P1"] = true
		if ff := parseOptInt(col(splitCSV(s), 0)); ff != nil {
			if e1 == nil {
				e1 = &ACMSEngineData{}
			}
			e1.FuelFlow = ff
		}
	}
	if s, ok := blocks["Q1"]; ok {
		mapped["Q1"] = true
		if ff := parseOptInt(col(splitCSV(s), 0)); ff != nil {
			if e2 == nil {
				e2 = &ACMSEngineData{}
			}
			e2.FuelFlow = ff
		}
	}
	if s, ok := blocks["T1"]; ok {
		mapped["T1"] = true
		if egt := parseOptInt(col(splitCSV(s), 2)); egt != nil {
			if e1 == nil {
				e1 = &ACMSEngineData{}
			}
			e1.EGT_C = egt
		}
	}
	if s, ok := blocks["U1"]; ok {
		mapped["U1"] = true
		if egt := parseOptInt(col(splitCSV(s), 2)); egt != nil {
			if e2 == nil {
				e2 = &ACMSEngineData{}
			}
			e2.EGT_C = egt
		}
	}
	if s, ok := blocks["N1"]; ok {
		mapped["N1"] = true
		if op := parseOptInt(col(splitCSV(s), 4)); op != nil {
			if e1 == nil {
				e1 = &ACMSEngineData{}
			}
			e1.OilPress = op
		}
	}
	if s, ok := blocks["O1"]; ok {
		mapped["O1"] = true
		if op := parseOptInt(col(splitCSV(s), 4)); op != nil {
			if e2 == nil {
				e2 = &ACMSEngineData{}
			}
			e2.OilPress = op
		}
	}
	if e1 != nil || e2 != nil {
		ph := ACMSPhaseSnapshot{Group: "CLB", Label: "Climb", PhaseCode: r.FlightPhase, TimeUTC: r.TimeUTC, Eng1: e1, Eng2: e2}
		if r.Env != nil {
			ph.TAT_C, ph.AltFt, ph.Mach = r.Env.TAT_C, r.Env.AltFt, r.Env.Mach
		}
		r.Phases = append(r.Phases, ph)
	}
}

// detailLines formats the decoded engine telemetry as concise human-readable lines
// for the message detail view.
func (r *ACMSEngineReport) detailLines() []string {
	var lines []string
	if r.ReportName != "" {
		head := r.ReportName
		if r.PhaseName != "" {
			head += " (phase " + r.FlightPhase + ": " + r.PhaseName + ")"
		}
		if r.TotalParts > 1 {
			head += fmt.Sprintf(" [part %d/%d]", r.Part, r.TotalParts)
		}
		lines = append(lines, head)
	}
	if r.Env != nil {
		var env []string
		if r.Env.AltFt != nil {
			env = append(env, fmt.Sprintf("Alt %s ft", groupSignedThousands(*r.Env.AltFt)))
		}
		if r.Env.CASKt != nil {
			env = append(env, fmt.Sprintf("CAS %d kt", *r.Env.CASKt))
		}
		if r.Env.Mach != nil {
			env = append(env, fmt.Sprintf("M%.3f", *r.Env.Mach))
		}
		if r.Env.TAT_C != nil {
			env = append(env, fmt.Sprintf("TAT %+.1f°C", *r.Env.TAT_C))
		}
		if r.Env.GWRaw != nil {
			env = append(env, fmt.Sprintf("GW %d", *r.Env.GWRaw))
		}
		if r.Env.CGPct != nil {
			env = append(env, fmt.Sprintf("CG %.1f%%", *r.Env.CGPct))
		}
		if len(env) > 0 {
			lines = append(lines, "Conditions: "+strings.Join(env, ", "))
		}
	}
	if len(r.Engines) > 0 {
		var ids []string
		for _, e := range r.Engines {
			s := fmt.Sprintf("Eng %d #%s", e.Engine, e.Serial)
			var hc []string
			if e.Hours != nil {
				hc = append(hc, fmt.Sprintf("%s h", groupThousands(*e.Hours)))
			}
			if e.Cycles != nil {
				hc = append(hc, fmt.Sprintf("%s cyc", groupThousands(*e.Cycles)))
			}
			if len(hc) > 0 {
				s += " (" + strings.Join(hc, ", ") + ")"
			}
			ids = append(ids, s)
		}
		lines = append(lines, "Engines: "+strings.Join(ids, " · "))
	}
	for _, ph := range r.Phases {
		var head []string
		if ph.TimeUTC != "" {
			head = append(head, ph.TimeUTC)
		}
		if ph.Label != "" {
			head = append(head, ph.Label)
		}
		var cond []string
		if ph.AltFt != nil {
			cond = append(cond, fmt.Sprintf("%s ft", groupSignedThousands(*ph.AltFt)))
		}
		if ph.Mach != nil {
			cond = append(cond, fmt.Sprintf("M%.3f", *ph.Mach))
		}
		if ph.TAT_C != nil {
			cond = append(cond, fmt.Sprintf("%+.1f°C", *ph.TAT_C))
		}
		hdr := strings.Join(head, " ")
		if len(cond) > 0 {
			hdr += " (" + strings.Join(cond, ", ") + ")"
		}
		e1s, e2s := formatEngLine(1, ph.Eng1), formatEngLine(2, ph.Eng2)
		if e1s == "" && e2s == "" {
			if hdr != "" {
				lines = append(lines, hdr)
			}
			continue
		}
		if hdr != "" {
			lines = append(lines, hdr+":")
		}
		if e1s != "" {
			lines = append(lines, "  "+e1s)
		}
		if e2s != "" {
			lines = append(lines, "  "+e2s)
		}
	}
	if r.Truncated {
		lines = append(lines, "(truncated: remaining blocks not in this message)")
	}
	return lines
}

func formatEngLine(num int, e *ACMSEngineData) string {
	if e == nil {
		return ""
	}
	var p []string
	if e.N1Pct != nil {
		p = append(p, fmt.Sprintf("N1 %.2f%%", *e.N1Pct))
	}
	if e.N2Pct != nil {
		p = append(p, fmt.Sprintf("N2 %.2f%%", *e.N2Pct))
	}
	if e.EGT_C != nil {
		p = append(p, fmt.Sprintf("EGT %d°C", *e.EGT_C))
	}
	if e.FuelFlow != nil {
		p = append(p, fmt.Sprintf("FF %s lb/h", groupThousands(*e.FuelFlow)))
	}
	if e.OilPress != nil {
		p = append(p, fmt.Sprintf("Oil %d psi", *e.OilPress))
	}
	if len(p) == 0 {
		return ""
	}
	return fmt.Sprintf("Eng %d: %s", num, strings.Join(p, ", "))
}

func groupSignedThousands(n int) string {
	if n < 0 {
		return "-" + groupThousands(-n)
	}
	return groupThousands(n)
}

// sortedRawKeys returns RawBlocks keys in sorted order (useful for deterministic output/tests).
func (r *ACMSEngineReport) sortedRawKeys() []string {
	keys := make([]string, 0, len(r.RawBlocks))
	for k := range r.RawBlocks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
