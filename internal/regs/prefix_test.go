package regs

import "testing"

// 9V-SFQ was given 762AD6 by airframes.io: Pakistan's block, not Singapore's. It is 76CCD1 (its neighbours 9V-SGC and 9V-SHY are
// 76CCE3 and 76CD19).
func TestAnAddressInAnotherStatesBlockIsNotTheRegistrations(t *testing.T) {
	if m := HexMismatch("762AD6", "9V-SFQ"); m == "" || !contains(m, "Pakistan") || !contains(m, "9V-SFQ") {
		t.Errorf("9V-SFQ at 762AD6: %q", m)
	}
	for _, c := range []struct{ hex, tail string }{
		{"76CCD1", "9V-SFQ"}, {"76CCE3", "9V-SGC"}, {"76CD19", "9V-SHY"}, // Singapore
		{"AD4AFB", "N956AK"}, {"A762CC", "N575UP"}, // the United States, which has no hyphen
		{"780AB8", "B-LRM"},                        // Hong Kong sits in China's block: a mark we do not check
		{"4CA7B1", "EI-DEF"},                       // Ireland
		{"840000", "JA01AA"}, {"71BA00", "HL7600"}, // no hyphen: Japan, South Korea
		{"4B1805", "HB-JNA"}, {"3C6444", "D-AIXA"}, {"400000", "G-EUUU"},
		{"762AD6", ""}, {"762AD6", "ZZ-ABC"}, {"762AD6", "9V"}, // nothing to compare, or a mark we do not list
		{"NOTHEX", "9V-SFQ"}, // no address to place
	} {
		if m := HexMismatch(c.hex, c.tail); m != "" {
			t.Errorf("%s %s: %q", c.hex, c.tail, m)
		}
	}
	if m := HexMismatch("a762cc", "9v-sfq"); m == "" { // case does not matter
		t.Error("lower case")
	}
}

// Every state a mark names has a block of addresses: a code that is in no block would make every aircraft of that state a mismatch.
func TestEveryNationalityMarkNamesAStateWithAddresses(t *testing.T) {
	codes := map[string]bool{}
	for _, b := range countryBlocks {
		codes[b.code] = true
	}
	for p, c := range prefixCountry {
		if !codes[c] {
			t.Errorf("%s: %s is in no block", p, c)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
