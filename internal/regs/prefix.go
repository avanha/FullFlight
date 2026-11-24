package regs

import (
	"strings"
)

// The state each nationality mark (the start of a registration, before the hyphen) belongs to, by ISO 3166 code. It is here to catch an
// address that cannot be the aircraft's: airframes.io once gave 9V-SFQ (Singapore) the address 762AD6, which is Pakistan's block, and
// for a week we asked the ADS-B sources about an aircraft that is not that one. Only marks that name one state are listed, so a
// registration with another mark is simply not checked: the territories that register their own aircraft (Hong Kong and Macao's
// B-, the UK's overseas territories, the Netherlands' Caribbean islands) and the marks shared by two states are left out, as is
// any mark we are not sure of. Codes are those of countryBlocks.
var prefixCountry = map[string]string{
	"A2": "BW", "A3": "TO", "A4O": "OM", "A5": "BT", "A6": "AE", "A7": "QA", "A9C": "BH",
	"C2": "NR", "C3": "AD", "C5": "GM", "C6": "BS", "C9": "MZ", "CC": "CL", "CP": "BO", "CS": "PT", "CU": "CU", "CX": "UY",
	"D": "DE", "D2": "AO", "D4": "CV", "D6": "KM", "DQ": "FJ",
	"E3": "ER", "E7": "BA", "EC": "ES", "EI": "IE", "EK": "AM", "EP": "IR", "ER": "MD", "ES": "EE", "ET": "ET", "EW": "BY", "EX": "KG", "EY": "TJ", "EZ": "TM",
	"F": "FR", "G": "GB",
	"H4": "SB", "HA": "HU", "HB": "CH", "HC": "EC", "HH": "HT", "HI": "DO", "HK": "CO", "HL": "KR", "HP": "PA", "HR": "HN", "HS": "TH", "HZ": "SA",
	"I": "IT", "J2": "DJ", "J3": "GD", "J5": "GW", "J6": "LC", "J7": "DM", "J8": "VC", "JA": "JP", "JU": "MN", "JY": "JO",
	"LN": "NO", "LV": "AR", "LX": "LU", "LY": "LT", "LZ": "BG",
	"OB": "PE", "OD": "LB", "OE": "AT", "OH": "FI", "OK": "CZ", "OM": "SK", "OO": "BE", "OY": "DK",
	"P2": "PG", "PH": "NL", "PK": "ID", "PP": "BR", "PR": "BR", "PT": "BR", "PU": "BR", "PZ": "SR",
	"RA": "RU", "RP": "PH",
	"S2": "BD", "S5": "SI", "S7": "SC", "S9": "ST", "SE": "SE", "SP": "PL", "ST": "SD", "SU": "EG", "SX": "GR",
	"T7": "SM", "T8": "PW", "TC": "TR", "TF": "IS", "TG": "GT", "TI": "CR", "TJ": "CM", "TN": "CG", "TR": "GA", "TS": "TN", "TT": "TD", "TU": "CI", "TY": "BJ", "TZ": "ML",
	"UK": "UZ", "UN": "KZ", "UR": "UA",
	"V2": "AG", "V3": "BZ", "V4": "KN", "V5": "NA", "V8": "BN", "VH": "AU", "VN": "VN", "VT": "IN",
	"XA": "MX", "XB": "MX", "XC": "MX", "XT": "BF", "XU": "KH", "XY": "MM", "XZ": "MM",
	"YA": "AF", "YI": "IQ", "YJ": "VU", "YK": "SY", "YL": "LV", "YN": "NI", "YR": "RO", "YS": "SV", "YU": "RS", "YV": "VE",
	"Z": "ZW", "ZK": "NZ", "ZP": "PY", "ZS": "ZA",
	"3B": "MU", "3C": "GQ", "3D": "SZ", "4K": "AZ", "4L": "GE", "4O": "ME", "4R": "LK", "4X": "IL",
	"5A": "LY", "5B": "CY", "5H": "TZ", "5N": "NG", "5R": "MG", "5T": "MR", "5U": "NE", "5V": "TG", "5W": "WS", "5X": "UG", "5Y": "KE",
	"6O": "SO", "6V": "SN", "6W": "SN", "7O": "YE", "7P": "LS", "7Q": "MW", "7T": "DZ", "8Q": "MV", "8R": "GY",
	"9A": "HR", "9G": "GH", "9H": "MT", "9J": "ZM", "9K": "KW", "9L": "SL", "9M": "MY", "9N": "NP", "9Q": "CD", "9U": "BI", "9V": "SG", "9XR": "RW", "9Y": "TT",
}

// countryOfTail is the state a registration's nationality mark names: the part before the hyphen ("9V" of 9V-SFQ), or for the
// registrations written without one, "N" and a digit (the United States) and JA or HL and a digit (Japan, South Korea). A
// registration it cannot place is ok=false.
func countryOfTail(tail string) (code string, ok bool) {
	tail = strings.ToUpper(strings.TrimSpace(tail))
	if i := strings.IndexByte(tail, '-'); i > 0 {
		code, ok = prefixCountry[tail[:i]]
		return code, ok
	}
	switch {
	case len(tail) > 1 && tail[0] == 'N' && tail[1] >= '0' && tail[1] <= '9':
		return "US", true
	case len(tail) > 2 && (tail[:2] == "JA" || tail[:2] == "HL") && tail[2] >= '0' && tail[2] <= '9':
		return prefixCountry[tail[:2]], true
	}
	return "", false
}

// HexMismatch says why an address cannot be the aircraft with this registration: the registration's nationality mark names one state
// and the address lies in the block of another ("9V-SFQ is Singapore's, but 762AD6 is in Pakistan's block"). It is "" when they agree,
// when either cannot be placed, or for a registration whose mark we do not list. The address is the more reliable of the two where
// they differ, as it is what the aircraft transmits, but only the pair can be wrong: neither is chosen here.
func HexMismatch(hexAddr, tail string) string {
	want, ok := countryOfTail(tail)
	if !ok {
		return ""
	}
	name, code, ok := CountryFor(hexAddr, tail)
	if !ok || code == want {
		return ""
	}
	return strings.ToUpper(strings.TrimSpace(tail)) + " is a " + want + " registration, but " + strings.ToUpper(hexAddr) + " is in the block allocated to " + name + " (" + code + ")"
}
