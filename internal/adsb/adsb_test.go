package adsb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func sample(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/adsblol_point_sample.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFallbackAndParse(t *testing.T) {
	var paths []string
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, "bad"+r.URL.Path)
		w.WriteHeader(403)
	}))
	defer bad.Close()
	body := sample(t)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, "good"+r.URL.Path)
		w.Write(body)
	}))
	defer good.Close()

	c := NewClient(
		Source{Name: "bad", BaseURL: bad.URL, RegPath: "reg"},
		Source{Name: "good", BaseURL: good.URL, RegPath: "registration"},
	)
	c.MinSpacing = time.Millisecond
	ac, err := c.Reg(context.Background(), "n8538v")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(paths, ",") != "bad/reg/N8538V,good/registration/N8538V" {
		t.Errorf("paths = %v", paths)
	}
	if len(ac) != 1 || ac[0].Hex != "ABB601" || ac[0].Callsign() != "SWA1674" || ac[0].Source != "good" {
		t.Fatalf("got %+v", ac)
	}
	if !ac[0].HasPosition(time.Minute) || ac[0].AltBaro.Feet == nil || *ac[0].AltBaro.Feet != 35025 {
		t.Errorf("position/alt wrong: %+v", ac[0])
	}
}

func TestEmptyIsNotAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ac":[],"msg":"No error","total":0}`))
	}))
	defer srv.Close()
	c := NewClient(Source{Name: "s", BaseURL: srv.URL})
	c.MinSpacing = time.Millisecond
	ac, err := c.Hex(context.Background(), "780AB8")
	if err != nil || len(ac) != 0 {
		t.Fatalf("got %v, %v", ac, err)
	}
}

func TestAllSourcesFail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	c := NewClient(Source{Name: "a", BaseURL: srv.URL}, Source{Name: "b", BaseURL: srv.URL})
	c.MinSpacing = time.Millisecond
	if _, err := c.Callsign(context.Background(), "UAL869"); err == nil || !strings.Contains(err.Error(), "a: HTTP 500") || !strings.Contains(err.Error(), "b: HTTP 500") {
		t.Fatalf("err = %v", err)
	}
}

func TestAltGround(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ac":[{"hex":"abc123","flight":"UAL869  ","alt_baro":"ground","lat":1,"lon":2,"seen_pos":120}]}`))
	}))
	defer srv.Close()
	c := NewClient(Source{Name: "s", BaseURL: srv.URL})
	c.MinSpacing = time.Millisecond
	ac, err := c.Hex(context.Background(), "abc123")
	if err != nil || len(ac) != 1 {
		t.Fatal(err)
	}
	if !ac[0].AltBaro.OnGround || ac[0].HasPosition(time.Minute) {
		t.Errorf("got %+v", ac[0])
	}
}

func TestRateSpacing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ac":[]}`)) }))
	defer srv.Close()
	c := NewClient(Source{Name: "s", BaseURL: srv.URL})
	c.MinSpacing = 100 * time.Millisecond
	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, err := c.Hex(context.Background(), "abc123"); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 190*time.Millisecond {
		t.Errorf("3 requests took %v, want >= 200ms", d)
	}
}

// twoSources serves a fixed JSON answer per source and counts the requests each receives.
func twoSources(t *testing.T, first, second string) (*Client, *[2]int) {
	t.Helper()
	var n [2]int
	mk := func(i int, body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n[i]++
			if body == "ERR" {
				w.WriteHeader(500)
				return
			}
			w.Write([]byte(body))
		}))
	}
	a, b := mk(0, first), mk(1, second)
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)
	c := NewClient(Source{Name: "one", BaseURL: a.URL, RegPath: "reg"}, Source{Name: "two", BaseURL: b.URL, RegPath: "reg"})
	c.MinSpacing = time.Millisecond
	return c, &n
}

const (
	none     = `{"ac":[]}`
	full     = `{"ac":[{"hex":"a1b2c3","flight":"UAL143  ","r":"N24993","t":"B789","lat":40,"lon":-100,"seen_pos":2}]}`
	noCall   = `{"ac":[{"hex":"a1b2c3","lat":40.1,"lon":-100.1,"seen_pos":0.5}]}` // fresher, but no callsign
	staleBut = `{"ac":[{"hex":"a1b2c3","flight":"UAL143  ","r":"N24993","t":"B789","lat":39,"lon":-99,"seen_pos":30}]}`
)

// The N24993 case: the first source has never heard the aircraft, the second has it.
// A position that is only just usable is worth a second opinion; a fresh complete one is not.
func TestStalePositionAsksTheOtherSource(t *testing.T) {
	c, n := twoSources(t, staleBut, noCall) // 30 s old against 0.5 s old
	ac, _ := c.Hex(context.Background(), "a1b2c3")
	if *n != [2]int{1, 1} || *ac[0].Lat != 40.1 {
		t.Errorf("requests %v, lat %v", *n, *ac[0].Lat)
	}
	c, n = twoSources(t, full, noCall) // 2 s old and complete: no second request
	c.Hex(context.Background(), "a1b2c3")
	if *n != [2]int{1, 0} {
		t.Errorf("requests %v", *n)
	}
}

func TestEmptyFirstSourceFallsThrough(t *testing.T) {
	c, n := twoSources(t, none, full)
	ac, err := c.Reg(context.Background(), "N24993")
	if err != nil || len(ac) != 1 || ac[0].Callsign() != "UAL143" || ac[0].Source != "two" {
		t.Fatalf("got %+v, %v", ac, err)
	}
	if *n != [2]int{1, 1} {
		t.Errorf("requests = %v", *n)
	}
}

func TestCompleteAnswerStopsAtTheFirstSource(t *testing.T) {
	c, n := twoSources(t, full, full)
	ac, _ := c.Reg(context.Background(), "N24993")
	if len(ac) != 1 || ac[0].Source != "one" || *n != [2]int{1, 0} {
		t.Errorf("got %+v, requests %v: a complete answer should not cost a second request", ac, *n)
	}
}

func TestMissingCallsignIsFilledFromAnotherSource(t *testing.T) {
	// The first source has the freshest position but no callsign; the second has the callsign.
	c, n := twoSources(t, noCall, staleBut)
	ac, _ := c.Hex(context.Background(), "a1b2c3")
	if len(ac) != 1 {
		t.Fatalf("got %+v", ac)
	}
	a := ac[0]
	if a.Callsign() != "UAL143" || a.Reg != "N24993" || a.Type != "B789" {
		t.Errorf("identity not filled in: %+v", a)
	}
	if *a.Lat != 40.1 || a.Source != "one" {
		t.Errorf("the fresher position should win: lat %v from %s", *a.Lat, a.Source)
	}
	if *n != [2]int{1, 1} {
		t.Errorf("requests = %v", *n)
	}
	// ... and the other way round: the second source has the fresher position.
	c, _ = twoSources(t, staleBut, noCall)
	ac, _ = c.Hex(context.Background(), "a1b2c3")
	if *ac[0].Lat != 40.1 || ac[0].Source != "two" || ac[0].Callsign() != "UAL143" {
		t.Errorf("reverse: %+v", ac[0])
	}
}

func TestOneSourceErroringIsTolerated(t *testing.T) {
	c, _ := twoSources(t, "ERR", full)
	if ac, err := c.Reg(context.Background(), "N24993"); err != nil || len(ac) != 1 {
		t.Errorf("got %+v, %v", ac, err)
	}
	c, _ = twoSources(t, none, "ERR") // an empty answer plus an error is still an answer
	if ac, err := c.Reg(context.Background(), "N24993"); err != nil || len(ac) != 0 {
		t.Errorf("empty + error: %+v, %v", ac, err)
	}
	c, _ = twoSources(t, "ERR", "ERR")
	if _, err := c.Reg(context.Background(), "N24993"); err == nil {
		t.Error("both failing should be an error")
	}
}

func TestBothEmptyIsEmptyNotError(t *testing.T) {
	c, n := twoSources(t, none, none)
	if ac, err := c.Reg(context.Background(), "N24993"); err != nil || len(ac) != 0 || *n != [2]int{1, 1} {
		t.Errorf("got %+v, %v, requests %v", ac, err, *n)
	}
}

func TestMergeKeepsDistinctAircraft(t *testing.T) {
	c, _ := twoSources(t,
		`{"ac":[{"hex":"aaaaaa","lat":1,"lon":1,"seen_pos":1}]}`, // no callsign yet, so the second source is asked too
		`{"ac":[{"hex":"bbbbbb","flight":"DAL2","lat":2,"lon":2,"seen_pos":1},{"hex":"AAAAAA","flight":"AAL1","lat":1,"lon":1,"seen_pos":3}]}`)
	ac, _ := c.Callsign(context.Background(), "x")
	if len(ac) != 2 || ac[0].Hex != "AAAAAA" || ac[1].Hex != "BBBBBB" {
		t.Fatalf("got %+v", ac)
	}
}

// A source that refuses us (HTTP 403, as airplanes.live does until its operators grant access) is asked once,
// then left alone for an hour; one that says slow down (429) for a while, longer if it says so.
func TestRefusedSourceIsPaused(t *testing.T) {
	for _, tc := range []struct {
		code       int
		retryAfter string
		pause      time.Duration
	}{
		{403, "", time.Hour}, {401, "", time.Hour}, {429, "", 30 * time.Second}, {429, "1200", 20 * time.Minute},
		{429, "99999", 99999 * time.Second},   // a day-long window: the whole wait, not an hour of it
		{429, "99999999", 7 * 24 * time.Hour}, // but not for ever
	} {
		var refused, answered int
		bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			refused++
			if tc.retryAfter != "" {
				w.Header().Set("Retry-After", tc.retryAfter)
			}
			w.WriteHeader(tc.code)
		}))
		good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			answered++
			w.Write([]byte(`{"ac":[{"hex":"86d646","flight":"TZP1","lat":35,"lon":140,"seen_pos":1}],"msg":"No error"}`))
		}))
		clock := time.Date(2026, 10, 31, 4, 0, 0, 0, time.UTC)
		c := NewClient(Source{Name: "refuses", BaseURL: bad.URL, RegPath: "reg"}, Source{Name: "answers", BaseURL: good.URL, RegPath: "reg"})
		c.MinSpacing = time.Millisecond
		c.Now = func() time.Time { return clock }
		var told []int
		c.OnPause = func(source string, status int, until time.Time) { told = append(told, status) }
		for i := 0; i < 3; i++ {
			if ac, err := c.Reg(context.Background(), "JA826J"); err != nil || len(ac) != 1 {
				t.Fatalf("%d: %v %v", tc.code, ac, err)
			}
		}
		if len(told) != 1 || told[0] != tc.code {
			t.Errorf("HTTP %d: told of the pause %v, want once with the status", tc.code, told)
		}
		if refused != 1 || answered != 3 {
			t.Errorf("HTTP %d (Retry-After %q): refused source asked %d times, other %d; want 1 and 3", tc.code, tc.retryAfter, refused, answered)
		}
		clock = clock.Add(tc.pause - time.Second)
		c.Reg(context.Background(), "JA826J")
		if refused != 1 {
			t.Errorf("HTTP %d: asked again before the pause (%v) was over", tc.code, tc.pause)
		}
		clock = clock.Add(2 * time.Second)
		c.Reg(context.Background(), "JA826J")
		if refused != 2 {
			t.Errorf("HTTP %d: not asked again after the pause", tc.code)
		}
		bad.Close()
		good.Close()
	}
}

func TestAirplanesLiveSource(t *testing.T) {
	if AirplanesLive.BaseURL != "https://api.airplanes.live/v2" || AirplanesLive.RegPath != "reg" {
		t.Errorf("%+v", AirplanesLive) // GET https://api.airplanes.live/v2/reg/{reg}, per its API reference
	}
}

// With Spread the sources take turns at being asked first, so each carries a share of the load; a source that
// is FallbackOnly (airplanes.live) is only asked when the others could not give a complete answer.
func TestSpreadRotatesTheFirstSource(t *testing.T) {
	complete := `{"ac":[{"hex":"86d646","flight":"TZP1","lat":35,"lon":140,"seen_pos":1}],"msg":"No error"}`
	empty := `{"ac":[],"msg":"No error"}`
	hits := map[string]int{}
	srv := func(name, body string) Source {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits[name]++
			w.Write([]byte(body))
		}))
		t.Cleanup(s.Close)
		return Source{Name: name, BaseURL: s.URL, RegPath: "reg"}
	}
	a, b, fb := srv("a", complete), srv("b", complete), srv("fallback", complete)
	fb.FallbackOnly = true
	c := NewClient(fb, a, b) // the fallback is listed first, and still goes last
	c.MinSpacing = time.Millisecond
	c.Spread = true
	for i := 0; i < 10; i++ {
		if ac, err := c.Hex(context.Background(), "86d646"); err != nil || len(ac) != 1 {
			t.Fatalf("%v %v", ac, err)
		}
	}
	if hits["a"] != 5 || hits["b"] != 5 || hits["fallback"] != 0 {
		t.Errorf("hits = %v, want 5 and 5 and none for the fallback", hits)
	}

	// When neither can give a complete answer the fallback is asked too, and the answers are merged.
	hits = map[string]int{}
	a2, b2 := srv("a2", empty), srv("b2", empty)
	c = NewClient(a2, b2, fb)
	c.MinSpacing = time.Millisecond
	c.Spread = true
	ac, err := c.Hex(context.Background(), "86d646")
	if err != nil || len(ac) != 1 || ac[0].Source != "fallback" || hits["a2"] != 1 || hits["b2"] != 1 || hits["fallback"] != 1 {
		t.Errorf("%v %v hits %v", ac, err, hits)
	}

	// Without Spread the list is followed in order, as before.
	hits = map[string]int{}
	c = NewClient(a, b)
	c.MinSpacing = time.Millisecond
	for i := 0; i < 4; i++ {
		c.Hex(context.Background(), "86d646")
	}
	if hits["a"] != 4 || hits["b"] != 0 {
		t.Errorf("no spread: %v", hits)
	}
}

// Every request says who is asking, with the version.
// A source's API key goes in X-API-Key on its own requests and no one else's, and not after a redirect to another host.
func TestAPIKeyIsSentToItsSourceOnly(t *testing.T) {
	var keyed, plain, elsewhere string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere = r.Header.Get(APIKeyHeader)
		w.Write([]byte(`{"ac":[]}`))
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hex/abc123" {
			keyed = r.Header.Get(APIKeyHeader)
		}
		if r.URL.Path == "/reg/B-LRM" {
			http.Redirect(w, r, other.URL+"/moved", http.StatusFound)
			return
		}
		w.Write([]byte(`{"ac":[]}`))
	}))
	defer srv.Close()
	nokey := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plain = r.Header.Get(APIKeyHeader)
		w.Write([]byte(`{"ac":[]}`))
	}))
	defer nokey.Close()
	c := NewClient(Source{Name: "keyed", BaseURL: srv.URL, RegPath: "reg", APIKey: "s3cret"}, Source{Name: "plain", BaseURL: nokey.URL, RegPath: "reg"})
	c.MinSpacing = time.Millisecond
	if _, err := c.Hex(context.Background(), "ABC123"); err != nil {
		t.Fatal(err)
	}
	if keyed != "s3cret" || plain != "" {
		t.Errorf("key sent to its source %q, to the other %q", keyed, plain)
	}
	keyed, plain = "", ""
	if _, err := c.Reg(context.Background(), "B-LRM"); err != nil {
		t.Fatal(err)
	}
	if elsewhere != "" {
		t.Errorf("the key followed a redirect to another host: %q", elsewhere)
	}
}

func TestUserAgent(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		w.Write([]byte(`{"ac":[]}`))
	}))
	defer srv.Close()
	c := NewClient(Source{Name: "x", BaseURL: srv.URL, RegPath: "reg"})
	c.MinSpacing = time.Millisecond
	if _, err := c.Reg(context.Background(), "B-LRM"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "FullFlight/") || !strings.Contains(got, "github.com/avanha/FullFlight") {
		t.Errorf("User-Agent = %q", got)
	}
}

func TestRepeated429sBackOffLongerAndADailyLimitWaitsAnHour(t *testing.T) {
	var asked int
	status, body := 429, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	clock := time.Date(2026, 11, 4, 8, 0, 0, 0, time.UTC)
	c := NewClient(Source{Name: "limited", BaseURL: srv.URL, RegPath: "reg"})
	c.MinSpacing = time.Millisecond
	c.Now = func() time.Time { return clock }
	ask := func() { c.Reg(context.Background(), "JA826J") }

	// each 429 in a row doubles the pause: 30 s, 1 min, 2 min, 4 min ... up to an hour
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute, time.Hour, time.Hour}
	for i, pause := range want {
		before := asked
		ask()
		if asked != before+1 {
			t.Fatalf("429 %d: not asked", i+1)
		}
		clock = clock.Add(pause - time.Second)
		ask()
		if asked != before+1 {
			t.Fatalf("429 %d: asked again before %v was over", i+1, pause)
		}
		clock = clock.Add(2 * time.Second)
	}

	// an answer ends the run: the next 429 starts at 30 s again
	status = 200
	body = `{"ac":[],"msg":"No error"}`
	ask()
	status, body = 429, ""
	before := asked
	ask()
	clock = clock.Add(31 * time.Second)
	ask()
	if asked != before+2 {
		t.Errorf("after an answer the 429 pause did not start over: %d requests", asked-before)
	}

	// a limit over a whole day is not tried again for an hour, at the first 429
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.WriteHeader(429)
		w.Write([]byte("rate limit exceeded: 1d requests window\n"))
	}))
	defer srv2.Close()
	d := NewClient(Source{Name: "daily", BaseURL: srv2.URL, RegPath: "reg"})
	d.MinSpacing = time.Millisecond
	d.Now = func() time.Time { return clock }
	before = asked
	d.Reg(context.Background(), "JA826J")
	clock = clock.Add(59 * time.Minute)
	d.Reg(context.Background(), "JA826J")
	if asked != before+1 {
		t.Errorf("a daily limit was asked about again inside the hour: %d requests", asked-before)
	}
	clock = clock.Add(2 * time.Minute)
	d.Reg(context.Background(), "JA826J")
	if asked != before+2 {
		t.Errorf("not asked again after the hour: %d", asked-before)
	}
}

// Several aircraft go in one request, as a comma separated list in the path; bad addresses are dropped and the list is capped.
func TestHexesAskForSeveralAtOnce(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		w.Write([]byte(`{"ac":[{"hex":"a81a4c","lat":40.1,"lon":-104.9,"flight":"DAL2915 ","alt_baro":12000,"seen_pos":2}]}`))
	}))
	defer srv.Close()
	c := NewClient(Source{Name: "s", BaseURL: srv.URL, RegPath: "reg"})
	c.MinSpacing = time.Millisecond
	ac, err := c.Hexes(context.Background(), []string{"A81A4C", "ad1927", "not hex", "", "12345"})
	if err != nil || len(ac) != 1 || ac[0].Hex != "A81A4C" {
		t.Fatalf("%v %+v", err, ac)
	}
	if len(paths) == 0 || paths[0] != "/hex/a81a4c,ad1927" {
		t.Errorf("path %v", paths)
	}
	if ac, err := c.Hexes(context.Background(), []string{"bad"}); err != nil || ac != nil {
		t.Errorf("nothing to ask for: %v %v", ac, err)
	}
	many := make([]string, 40)
	for i := range many {
		many[i] = "A00000"[:5] + string(rune('0'+i%10))
	}
	paths = nil
	c.Hexes(context.Background(), many)
	if got := strings.Count(paths[0], ",") + 1; got != MaxHexes {
		t.Errorf("asked for %d, want %d", got, MaxHexes)
	}
}
