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

// replaceFixes removes the fixes of a name that lie in the FAA's area.
func (d *DB) replaceFixes(name string) {
	old := d.byName[name]
	if len(old) == 0 {
		return
	}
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
			continue
		}
		keep = append(keep, p)
	}
	if len(keep) == 0 {
		delete(d.byName, name)
	} else {
		d.byName[name] = keep
	}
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
		d.replaceFixes(rec[id])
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

