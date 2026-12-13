// Package airports looks up airports by IATA or ICAO code. The data is the
// OurAirports dataset (public domain, https://ourairports.com/data/),
// filtered to large and medium airports plus anything with an IATA code.
package airports

import (
	_ "embed"
	"encoding/csv"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/avanha/fullflight/internal/geo"
)

//go:embed airports.csv
var data string

type Airport struct {
	ICAO, IATA, Name, City string
	Lat, Lon               float64
	ElevFt                 float64 // field elevation above mean sea level
	HasElev                bool    // false if the data has none
}

var (
	once   sync.Once
	byICAO map[string]Airport
	byIATA map[string]Airport
	all    []Airport
	grid   map[[2]int][]int // one-degree cells (floor of latitude, of longitude) -> indexes into all, in order
)

func load() {
	byICAO, byIATA = map[string]Airport{}, map[string]Airport{}
	grid = map[[2]int][]int{}
	rows, err := csv.NewReader(strings.NewReader(data)).ReadAll()
	if err != nil {
		panic("airports: bad embedded csv: " + err.Error())
	}
	for _, r := range rows[1:] { // header: icao,iata,name,city,lat,lon,elevation_ft
		lat, _ := strconv.ParseFloat(r[4], 64)
		lon, _ := strconv.ParseFloat(r[5], 64)
		a := Airport{ICAO: r[0], IATA: r[1], Name: r[2], City: r[3], Lat: lat, Lon: lon}
		if len(r) > 6 && r[6] != "" {
			if e, err := strconv.ParseFloat(r[6], 64); err == nil {
				a.ElevFt, a.HasElev = e, true
			}
		}
		all = append(all, a)
		c := [2]int{int(math.Floor(lat)), int(math.Floor(geo.NormLon(lon)))}
		grid[c] = append(grid[c], len(all)-1)
		byICAO[a.ICAO] = a
		if a.IATA != "" {
			if _, dup := byIATA[a.IATA]; !dup {
				byIATA[a.IATA] = a
			}
		}
	}
}

// Lookup finds an airport by a 3-letter IATA or 4-character ICAO code.
func Lookup(code string) (Airport, bool) {
	once.Do(load)
	code = strings.ToUpper(strings.TrimSpace(code))
	var a Airport
	var ok bool
	switch len(code) {
	case 3:
		a, ok = byIATA[code]
	case 4:
		a, ok = byICAO[code]
	}
	return a, ok
}

// Hit is an airport and how far it is from a point.
type Hit struct {
	Airport
	DistNM float64
}

// Near returns the airports within maxNM of a position, nearest first. Only the one-degree cells the circle can touch are looked at
// (the flight logic asks for every fix of every flight, and the whole list for each made it the heavier part of working out a month of flights);
// near a pole, or with a radius that wide, the whole list is walked as it always was.
func Near(lat, lon, maxNM float64) []Hit {
	once.Do(load)
	var out []Hit
	add := func(i int) {
		a := all[i]
		if d := geo.DistNM(lat, lon, a.Lat, a.Lon); d <= maxNM {
			out = append(out, Hit{a, d})
		}
	}
	dLat := maxNM/60 + 0.01 // a degree of latitude is 60.04 NM
	cosMax := math.Cos((math.Abs(lat) + dLat) * math.Pi / 180)
	if math.Abs(lat)+dLat >= 80 || cosMax < 0.2 || dLat >= 20 {
		for i := range all {
			add(i)
		}
	} else {
		dLon := dLat * 1.05 / cosMax
		var idx []int
		for la := int(math.Floor(lat - dLat)); la <= int(math.Floor(lat+dLat)); la++ {
			for lo := int(math.Floor(lon - dLon)); lo <= int(math.Floor(lon+dLon)); lo++ {
				idx = append(idx, grid[[2]int{la, int(geo.NormLon(float64(lo)))}]...) // (cells are named by a longitude in [-180, 180))
			}
		}
		sort.Ints(idx) // the order of the list, so that equal distances come out as they did
		for _, i := range idx {
			add(i)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DistNM < out[j].DistNM })
	return out
}

// Search finds airports whose ICAO or IATA code, name or city matches q (case-insensitive), best match
// first: an exact code, then a code that starts with q, then a name or city that starts with it or has a word
// that does, then any containing it. At most limit are returned; more says whether there were others.
func Search(q string, limit int) (out []Airport, more bool) {
	once.Do(load)
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil, false
	}
	type scored struct {
		Airport
		score int
	}
	var hits []scored
	for _, a := range all {
		s := 99
		icao, iata := strings.ToLower(a.ICAO), strings.ToLower(a.IATA)
		switch {
		case icao == q || iata == q:
			s = 0
		case strings.HasPrefix(icao, q) || (iata != "" && strings.HasPrefix(iata, q)):
			s = 1
		default:
			for _, f := range []string{strings.ToLower(a.Name), strings.ToLower(a.City)} {
				if strings.HasPrefix(f, q) || strings.Contains(f, " "+q) {
					s = min(s, 2)
				} else if strings.Contains(f, q) {
					s = min(s, 3)
				}
			}
		}
		if s < 99 {
			hits = append(hits, scored{a, s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score < hits[j].score
		}
		return hits[i].ICAO < hits[j].ICAO
	})
	for i, h := range hits {
		if i == limit {
			return out, true
		}
		out = append(out, h.Airport)
	}
	return out, false
}

// Count is how many airports the data holds.
func Count() int {
	once.Do(load)
	return len(all)
}
