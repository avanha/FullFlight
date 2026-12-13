package airports

import (
	"math/rand"
	"sort"
	"testing"

	"github.com/avanha/fullflight/internal/geo"
)

func TestLookup(t *testing.T) {
	for _, code := range []string{"SFO", "sfo", "KSFO", " ksfo "} {
		a, ok := Lookup(code)
		if !ok || a.ICAO != "KSFO" || a.IATA != "SFO" || a.Lat < 37.6 || a.Lat > 37.7 || a.Lon > -122.3 {
			t.Errorf("%q: %+v %v", code, a, ok)
		}
	}
	if a, ok := Lookup("HKG"); !ok || a.ICAO != "VHHH" {
		t.Errorf("HKG: %+v %v", a, ok)
	}
	for _, code := range []string{"", "ZZ", "QQQ", "XXXX", "UA869"} {
		if a, ok := Lookup(code); ok {
			t.Errorf("%q should be unknown, got %+v", code, a)
		}
	}
}

func TestElevation(t *testing.T) {
	a, ok := Lookup("KDEN")
	if !ok || !a.HasElev || a.ElevFt != 5431 {
		t.Errorf("Denver = %+v", a)
	}
	if a, _ = Lookup("NRT"); !a.HasElev || a.ElevFt != 141 {
		t.Errorf("Narita = %+v", a)
	}
}

func TestSearch(t *testing.T) {
	first := func(q string) string {
		got, _ := Search(q, 10)
		if len(got) == 0 {
			return ""
		}
		return got[0].ICAO
	}
	for q, want := range map[string]string{"nrt": "RJAA", "RJAA": "RJAA", "narita": "RJAA", "ksfo": "KSFO", "sfo": "KSFO", "hong kong": "VHHH"} {
		if got := first(q); got != want {
			t.Errorf("Search(%q) first = %q, want %q", q, got, want)
		}
	}
	// An exact code comes first (KDE is Koroba's IATA code), then codes that start with the text.
	got, _ := Search("kde", 10)
	if len(got) < 3 || got[0].ICAO != "AYOW" || got[1].ICAO[:3] != "KDE" {
		t.Errorf("kde: %+v", got)
	}
	if got, more := Search("international", 5); len(got) != 5 || !more {
		t.Errorf("limit: %d more %v", len(got), more)
	}
	if got, _ := Search("zzzzqq", 5); got != nil {
		t.Errorf("no match = %+v", got)
	}
	if got, _ := Search("  ", 5); got != nil {
		t.Errorf("blank = %+v", got)
	}
}

// Johannesburg is found by its IATA code (typed for a flight's route), by ICAO code and by name.
func TestJohannesburg(t *testing.T) {
	if a, ok := Lookup("jnb"); !ok || a.ICAO != "FAOR" {
		t.Errorf("Lookup(jnb) = %+v, %v", a, ok)
	}
	if a, ok := Lookup("FAOR"); !ok || a.IATA != "JNB" {
		t.Errorf("Lookup(FAOR) = %+v, %v", a, ok)
	}
	for _, q := range []string{"JNB", "FAOR", "tambo"} {
		got, _ := Search(q, 12)
		found := false
		for _, a := range got {
			found = found || a.ICAO == "FAOR"
		}
		if !found {
			t.Errorf("Search(%q) does not find O.R. Tambo: %+v", q, got)
		}
	}
}

// Near looks only at the cells a circle can touch; it must find exactly what walking the whole list finds, in the same order, including
// across the antimeridian and in the far north.
func TestNearAgreesWithTheWholeList(t *testing.T) {
	once.Do(load)
	rnd := rand.New(rand.NewSource(7))
	points := [][2]float64{{-17.7, 177.4}, {-17.7, -179.9}, {64.8, -147.8}, {78.2, 15.5}, {35.5, 140.4}, {39.9, -104.7}, {0.1, 0.1}, {-45, 170}, {60, 179.99}, {-33.9, 151.2}}
	for i := 0; i < 300; i++ {
		points = append(points, [2]float64{rnd.Float64()*160 - 80, rnd.Float64()*360 - 180})
	}
	for _, p := range points {
		for _, r := range []float64{1, 5, 12, 40, 150, 600, 1500} {
			var want []Hit
			for _, a := range all {
				if d := geo.DistNM(p[0], p[1], a.Lat, a.Lon); d <= r {
					want = append(want, Hit{a, d})
				}
			}
			sort.SliceStable(want, func(i, j int) bool { return want[i].DistNM < want[j].DistNM })
			got := Near(p[0], p[1], r)
			if len(got) != len(want) {
				t.Fatalf("%v within %v NM: %d airports, the whole list gives %d", p, r, len(got), len(want))
			}
			for i := range got {
				if got[i].ICAO != want[i].ICAO {
					t.Fatalf("%v within %v NM: %d is %s, want %s", p, r, i, got[i].ICAO, want[i].ICAO)
				}
			}
		}
	}
}
