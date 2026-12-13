package navdata

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// the columns the FAA's FIX_BASE.csv has, cut to a few real rows (2026-11-26 cycle)
const faaSample = `"EFF_DATE","FIX_ID","ICAO_REGION_CODE","STATE_CODE","COUNTRY_CODE","LAT_DEG","LAT_MIN","LAT_SEC","LAT_HEMIS","LAT_DECIMAL","LONG_DEG","LONG_MIN","LONG_SEC","LONG_HEMIS","LONG_DECIMAL"
"2026/11/26","MUKPE","K2","CO","US",39,55,17.66,"N",39.92157222,106,31,34.22,"W",-106.52617222
"2026/11/26","LPINE","K2","CO","US",39,40,14.32,"N",39.67064444,104,27,57.76,"W",-104.46584444
"2026/11/26","JOULE","K2","CO","US",39,56,35.89,"N",39.94330277,104,39,33.01,"W",-104.65916944
"2026/11/26","BADROW","K2","CO","US",,,,"N",,,,,"W",
`

func TestFAAFixesAddAndReplace(t *testing.T) {
	d := New()
	d.Add("MUKPE", Point{44.22, -121.08, "fix"}) // the 2013 file's MUKPE, in Oregon: in the FAA's area, so replaced
	d.Add("JOULE", Point{39.2, -104.1, "vor"})   // a navaid of that name is not a fix, and stays
	d.Add("LPINE", Point{51.0, 1.0, "fix"})      // a fix of that name in Europe stays
	if err := parseFAAFix(d, strings.NewReader(faaSample)); err != nil {
		t.Fatal(err)
	}
	if d.FAAFixes != 3 || d.FAACycle != "2026-11-26" {
		t.Errorf("%d fixes, cycle %q", d.FAAFixes, d.FAACycle)
	}
	if d.FAAReplaced != 1 || d.FAANew != 2 {
		t.Errorf("replaced %d, new %d: MUKPE replaced an older fix; LPINE (its older one is in Europe) and JOULE (its older one is a navaid) are new", d.FAAReplaced, d.FAANew)
	}
	if p := d.Lookup("MUKPE"); len(p) != 1 || p[0].Lat < 39.9 || p[0].Lon > -106.5 {
		t.Errorf("MUKPE %+v", p)
	}
	if n, ok := d.Near(44.22, -121.08, 5); ok {
		t.Errorf("the old MUKPE is still on the map grid as %q", n)
	}
	if n, ok := d.Near(39.9216, -106.5262, 1); !ok || n != "MUKPE" {
		t.Errorf("near the new one: %q %v", n, ok)
	}
	if p := d.Lookup("JOULE"); len(p) != 2 {
		t.Errorf("JOULE %+v", p)
	}
	if p := d.Lookup("LPINE"); len(p) != 2 {
		t.Errorf("LPINE %+v", p)
	}
	if err := parseFAAFix(New(), strings.NewReader("a,b\n1,2\n")); err == nil {
		t.Error("something that is not the FAA's list was read")
	}
}

func TestFAACycleOn(t *testing.T) {
	day := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	for in, want := range map[string]string{"2026-11-26": "2026-11-26", "2026-12-13": "2026-11-26", "2026-12-23": "2026-11-26", "2026-12-24": "2026-12-24", "2026-11-25": "2026-10-29", "2026-10-29": "2026-10-29"} {
		if got := FAACycleOn(day(in)).Format("2006-01-02"); got != want {
			t.Errorf("%s: cycle %s, want %s", in, got, want)
		}
	}
}

func fixZip(t *testing.T, csv string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create("FIX_BASE.csv")
	w.Write([]byte(csv))
	zw.Close()
	return b.Bytes()
}

func TestFetchFAA(t *testing.T) {
	var agent string
	// the cycle of 24 December is not posted yet on 20 December: the one before is taken
	srv := serve(t, map[string][]byte{"26_Nov_2026_FIX_CSV.zip": fixZip(t, faaSample)}, &agent)
	defer srv.Close()
	dir := filepath.Join(t.TempDir(), "navdata")
	day := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC) // in the cycle that began 24 December
	if err := FetchFAA(context.Background(), srv.Client(), srv.URL, "FullFlight/test", dir, day, nil); err != nil {
		t.Fatal(err)
	}
	if agent != "FullFlight/test" {
		t.Errorf("agent %q", agent)
	}
	db, err := Load(dir)
	if err != nil || db.FAAFixes != 3 || len(db.Lookup("MUKPE")) != 1 {
		t.Fatalf("%v %+v", err, db)
	}
	// a bad download does not replace the good file
	srv2 := serve(t, map[string][]byte{"26_Nov_2026_FIX_CSV.zip": []byte("<html>not found</html>")}, nil)
	defer srv2.Close()
	before, _ := os.ReadFile(filepath.Join(dir, FAAFile))
	if err := FetchFAA(context.Background(), srv2.Client(), srv2.URL, "x", dir, day, nil); err == nil {
		t.Error("a page that is not a zip was accepted")
	}
	if after, _ := os.ReadFile(filepath.Join(dir, FAAFile)); !bytes.Equal(before, after) {
		t.Error("the good file was replaced")
	}
	if es, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(es) > 0 {
		t.Errorf("left %v", es)
	}
}

func TestStatusAndUpdate(t *testing.T) {
	day := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	var nilDB *DB
	if s := nilDB.Status(day("2026-12-13")); !s.Stale || s.Why == "" {
		t.Errorf("no database: %+v", s)
	}
	d := New()
	d.FAACycle = "2026-11-26"
	for in, stale := range map[string]bool{"2026-12-13": false, "2026-12-24": false, "2027-01-20": false, "2027-01-21": true} {
		if s := d.Status(day(in)); s.Stale != stale {
			t.Errorf("%s: %+v", in, s)
		}
	}
	// the 2013 files are fetched only when they are not there
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		switch {
		case strings.HasSuffix(r.URL.Path, "fix.dat.gz"):
			w.Write(gz(t, fixSample))
		case strings.HasSuffix(r.URL.Path, "nav.dat.gz"):
			w.Write(gz(t, navSample))
		case strings.HasSuffix(r.URL.Path, "_FIX_CSV.zip"):
			w.Write(fixZip(t, faaSample))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	db, err := Update(context.Background(), srv.Client(), srv.URL, srv.URL, "x", dir, day("2026-12-13"), nil)
	if err != nil || db.FAAFixes != 3 || db.Fixes == 0 || len(asked) != 3 {
		t.Fatalf("%v %v %+v", err, asked, db)
	}
	asked = nil
	if _, err = Update(context.Background(), srv.Client(), srv.URL, srv.URL, "x", dir, day("2026-12-13"), nil); err != nil || len(asked) != 1 || !strings.HasSuffix(asked[0], "_FIX_CSV.zip") {
		t.Errorf("the second time: %v %v", err, asked)
	}
}
