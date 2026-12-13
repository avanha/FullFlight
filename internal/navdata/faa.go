package navdata

import (
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The FAA publishes every US fix (and a few hundred Canadian, Mexican and Pacific ones) free in its 28-day NASR subscription. We
// read one file of it, FIX_BASE.csv, from the zip of the fixes (FIX_CSV.zip) the FAA posts for each cycle, and keep it here as
// FAAFile. It brings the fixes made since the 2013 data, and its places win over the old data's for the same name in its area.
const (
	// FAABase is where the FAA keeps the zips of the individual CSV groups, named like 26_Nov_2026_FIX_CSV.zip.
	FAABase = "https://nfdc.faa.gov/webContent/28DaySub/extra"
	// FAAFile is the FAA's fix list as Load finds it in the directory (it also reads it unzipped).
	FAAFile = "faa_fix.csv.gz"
)

// faaCycle is a day a cycle began on; they come every 28 days.
var faaCycle = time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)

// FAACycleOn is the effective date of the cycle in force on a day, the last one that began on or before it.
func FAACycleOn(day time.Time) time.Time {
	days := int(day.UTC().Truncate(24*time.Hour).Sub(faaCycle).Hours() / 24)
	n := days / 28
	if days%28 < 0 { // before the first one we know: round down, not toward zero
		n--
	}
	return faaCycle.AddDate(0, 0, 28*n)
}

// inFAAArea is where the FAA's list is the authority: the United States and its territories, Alaska's Aleutians across the
// date line included. A fix of the old data in it that the FAA names is replaced, not kept beside the new one.
func inFAAArea(p Point) bool {
	return p.Lat >= 13 && p.Lat <= 72 && (p.Lon <= -60 || p.Lon >= 140)
}

// replaceFixes removes the fixes of a name that lie in the FAA's area, and says how many it removed.
func (d *DB) replaceFixes(name string) int {
	old := d.byName[name]
	if len(old) == 0 {
		return 0
	}
	removed := 0
	var keep []Point
	for _, p := range old {
		if p.Kind == "fix" && inFAAArea(p) {
			c := cell(p.Lat, p.Lon)
			var rest []named
			for _, n := range d.grid[c] {
				if n.name != name || n.p != p {
					rest = append(rest, n)
				}
			}
			d.grid[c] = rest
			removed++
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		delete(d.byName, name)
	} else {
		d.byName[name] = keep
	}
	return removed
}

// parseFAAFix reads FIX_BASE.csv: a header row, then one row a fix. Columns are found by name; a row without a usable name and
// position is skipped.
func parseFAAFix(d *DB, r io.Reader) error {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return err
	}
	col := map[string]int{}
	for i, h := range head {
		col[h] = i
	}
	id, lat, lon, eff := col["FIX_ID"], col["LAT_DECIMAL"], col["LONG_DECIMAL"], col["EFF_DATE"]
	if _, ok := col["FIX_ID"]; !ok {
		return fmt.Errorf("no FIX_ID column: not the FAA's fix list")
	}
	if _, ok := col["LAT_DECIMAL"]; !ok {
		return fmt.Errorf("no LAT_DECIMAL column")
	}
	if _, ok := col["LONG_DECIMAL"]; !ok {
		return fmt.Errorf("no LONG_DECIMAL column")
	}
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			continue // a bad line is skipped
		}
		if len(rec) <= id || len(rec) <= lat || len(rec) <= lon || rec[id] == "" {
			continue
		}
		la, lo, ok := latLon(rec[lat], rec[lon])
		if !ok {
			continue
		}
		if d.FAACycle == "" && eff < len(rec) && len(rec[eff]) == 10 {
			d.FAACycle = rec[eff][:4] + "-" + rec[eff][5:7] + "-" + rec[eff][8:]
		}
		if n := d.replaceFixes(rec[id]); n > 0 {
			d.FAAReplaced += n
		} else {
			d.FAANew++
		}
		d.Add(rec[id], Point{la, lo, "fix"})
		d.FAAFixes++
	}
}

// FetchFAA downloads the FAA's fix list for the cycle in force on a day into dir as FAAFile. If that cycle's file is not posted yet
// it takes the one before. The zip is read in memory-bounded steps, and nothing replaces a good file unless FIX_BASE.csv in it reads.
func FetchFAA(ctx context.Context, client *http.Client, base, userAgent, dir string, day time.Time, progress io.Writer) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var err error
	for _, cycle := range []time.Time{FAACycleOn(day), FAACycleOn(day).AddDate(0, 0, -28)} {
		name := fmt.Sprintf("%02d_%s_%d_FIX_CSV.zip", cycle.Day(), cycle.Month().String()[:3], cycle.Year())
		if progress != nil {
			fmt.Fprintf(progress, "fetching %s\n", name)
		}
		if err = fetchFAAZip(ctx, client, base+"/"+name, userAgent, filepath.Join(dir, FAAFile)); err == nil {
			return nil
		}
	}
	return err
}

// maxFAAZip bounds the zip (3.8 MB in 2026) and maxFAAFix the list inside it (10 MB).
const (
	maxFAAZip = 64 << 20
	maxFAAFix = 128 << 20
)

func fetchFAAZip(ctx context.Context, client *http.Client, url, userAgent, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	zf, err := os.CreateTemp(filepath.Dir(dest), "faa.*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(zf.Name())
	n, err := io.Copy(zf, io.LimitReader(resp.Body, maxFAAZip+1))
	if cerr := zf.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxFAAZip {
		return fmt.Errorf("more than %d bytes", maxFAAZip)
	}
	zr, err := zip.OpenReader(zf.Name())
	if err != nil {
		return fmt.Errorf("not a zip file: %w", err)
	}
	defer zr.Close()
	var entry *zip.File
	for _, f := range zr.File {
		if f.Name == "FIX_BASE.csv" {
			entry = f
		}
	}
	if entry == nil {
		return fmt.Errorf("no FIX_BASE.csv in it")
	}
	out, err := os.CreateTemp(filepath.Dir(dest), filepath.Base(dest)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	in, err := entry.Open()
	if err != nil {
		out.Close()
		return err
	}
	gz := gzip.NewWriter(out)
	n, err = io.Copy(gz, io.LimitReader(in, maxFAAFix+1))
	in.Close()
	if cerr := gz.Close(); err == nil {
		err = cerr
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxFAAFix {
		return fmt.Errorf("FIX_BASE.csv is more than %d bytes", maxFAAFix)
	}
	// it must read, and hold fixes, before it replaces what is there
	check := New()
	f, err := os.Open(out.Name())
	if err != nil {
		return err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	if err := parseFAAFix(check, gr); err != nil {
		return err
	}
	if check.FAAFixes == 0 {
		return fmt.Errorf("FIX_BASE.csv holds no fixes")
	}
	if err := os.Chmod(out.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(out.Name(), dest)
}

// FAAStaleAfter is how old the FAA's list may be before it is called out of date: one missed cycle is no matter (fixes change slowly), two are.
const FAAStaleAfter = 56 * 24 * time.Hour

// Status is what the app shows of the database: what it holds, and whether it is worth updating.
type Status struct {
	Names    int    `json:"names"`               // distinct names
	Cycle    string `json:"cycle,omitempty"`     // of the 2013 data
	FAACycle string `json:"faa_cycle,omitempty"` // the day the FAA's list took effect, "2026-11-26", if there is one
	FAAFixes int    `json:"faa_fixes,omitempty"`
	Current  string `json:"current_cycle"` // the FAA's cycle in force today
	Stale    bool   `json:"stale"`
	Why      string `json:"why,omitempty"` // when it is
}

// Status says what the database holds and whether it is out of date on a day: without the FAA's list, or with one two cycles old.
func (d *DB) Status(now time.Time) Status {
	cur := FAACycleOn(now)
	s := Status{Current: cur.Format("2006-01-02")}
	if d == nil {
		s.Stale, s.Why = true, "There is no navigation database."
		return s
	}
	s.Names, s.Cycle, s.FAACycle, s.FAAFixes = d.Len(), d.Cycle, d.FAACycle, d.FAAFixes
	switch eff, err := time.Parse("2006-01-02", d.FAACycle); {
	case d.FAACycle == "":
		s.Stale, s.Why = true, "It has no list of US fixes from the FAA, so newer fixes are missing."
	case err != nil || cur.Sub(eff) >= FAAStaleAfter:
		s.Stale, s.Why = true, fmt.Sprintf("The FAA's list is from %s; the cycle of %s is in force.", d.FAACycle, s.Current)
	}
	return s
}

// Update brings the database up to date in dir: the 2013 files if they are not there (they do not change), the FAA's list of the cycle in
// force, and then it loads the lot.
func Update(ctx context.Context, client *http.Client, xplaneBase, faaBase, userAgent, dir string, now time.Time, progress io.Writer) (*DB, error) {
	have := true
	for _, f := range Files {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			if _, err := os.Stat(filepath.Join(dir, strings.TrimSuffix(f, ".gz"))); err != nil {
				have = false
			}
		}
	}
	if !have {
		if err := Fetch(ctx, client, xplaneBase, userAgent, dir, progress); err != nil {
			return nil, err
		}
	}
	if err := FetchFAA(ctx, client, faaBase, userAgent, dir, now, progress); err != nil {
		return nil, err
	}
	return Load(dir)
}
