package airframes

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// the shape of airframes.io's /v1/stations answer, trimmed from a real one: EB-LZIB's own entry, and one with no position
const stationsJSON = `[
 {"id":237331075,"uuid":"144bc517","ident":"EB-LZIB","type":"airframes","ipAddress":"147.xxx.xxx.210","sourceApplication":"dumpvdl2","sourceType":"vdl",
  "latitude":48.1486,"longitude":17.10775,"useFuzzedLocation":true,"nearestAirportIcao":"LZIB","countryCode":"SK","countryName":"Slovakia","status":"active",
  "flagged":true,"flaggedReason":"Rate anomaly detected","lastReportAt":"2026-11-01T21:21:46.006Z","messagesCount":235660243,"equipmentSdr":null},
 {"id":1,"ident":"NOWHERE-1","sourceApplication":"acarsdec","sourceType":null,"latitude":null,"longitude":null,"useFuzzedLocation":false,"flagged":false,
  "flaggedReason":null,"lastReportAt":null,"messagesCount":0,"countryCode":null}
]`

func TestStations(t *testing.T) {
	var gotUA string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		if r.URL.Path != "/v1/stations" {
			t.Errorf("asked for %s", r.URL.Path)
		}
		w.Write([]byte(stationsJSON))
	}))
	defer ts.Close()
	c := NewClient()
	c.BaseURL = ts.URL + "/v1"
	c.UserAgent = "FullFlight/test"
	got, err := c.Stations(context.Background())
	if err != nil || len(got) != 2 || gotUA != "FullFlight/test" {
		t.Fatalf("%+v %v %q", got, err, gotUA)
	}
	e := got[0]
	if e.Ident != "EB-LZIB" || e.Latitude == nil || *e.Latitude != 48.1486 || !e.Fuzzed || e.CountryName != "Slovakia" || e.Application != "dumpvdl2" || e.SourceType != "vdl" ||
		!e.Flagged || e.FlaggedReason != "Rate anomaly detected" || e.MessagesCount != 235660243 || e.NearestAirport != "LZIB" ||
		!e.LastReportAt.Equal(time.Date(2026, 11, 1, 21, 21, 46, 6000000, time.UTC)) {
		t.Errorf("%+v", e)
	}
	if n := got[1]; n.Latitude != nil || n.Flagged || !n.LastReportAt.IsZero() || n.SourceType != "" || n.FlaggedReason != "" {
		t.Errorf("nulls: %+v", n)
	}
}

func TestStationsProblems(t *testing.T) {
	for name, c := range map[string]struct {
		code int
		body string
		want string
	}{
		"rate limited": {429, "", "rate limit"},
		"server error": {503, "", "HTTP 503"},
		"not a list":   {200, `{"message":"changed"}`, "layout may have changed"},
		"empty":        {200, `[]`, "empty"},
	} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c.code == 429 {
				w.Header().Set("Retry-After", "30")
			}
			w.WriteHeader(c.code)
			w.Write([]byte(c.body))
		}))
		cl := NewClient()
		cl.BaseURL = ts.URL
		_, err := cl.Stations(context.Background())
		ts.Close()
		var rl *RateLimitError
		if err == nil || !strings.Contains(err.Error(), c.want) || (c.code == 429) != errors.As(err, &rl) || (rl != nil && rl.RetryAfter != 30*time.Second) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The messages one station delivered are asked for with station_ids (the numeric id): station, stationId, station_id, stationIdent and ident are
// ignored by airframes.io and answer with every station's messages. A full page is paged back with before_id.
func TestStationMessagesAreAskedForByNumber(t *testing.T) {
	var got url.Values
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Write([]byte(`[{"id":8236970817,"timestamp":"2026-11-26T15:59:48.534Z","label":"H1","fromHex":"A81A4C","toHex":"1150AA","level":-34,
		  "station":{"id":237407385,"ident":"OV-KEIK-VDL"},"text":"hello"}]`))
	}))
	defer ts.Close()
	c := NewClient()
	c.BaseURL = ts.URL
	since := time.Date(2026, 11, 26, 15, 30, 0, 0, time.UTC)
	ms, err := c.StationMessages(context.Background(), 237407385, since, 8236970000)
	if err != nil || len(ms) != 1 {
		t.Fatalf("%v %+v", err, ms)
	}
	if got.Get("station_ids") != "237407385" || got.Get("limit") != "100" || got.Get("before_id") != "8236970000" || got.Get("since") != "2026-11-26T15:30:00Z" {
		t.Errorf("query %v", got)
	}
	for _, wrong := range []string{"station", "stationId", "station_id", "stationIdent", "ident"} {
		if got.Has(wrong) {
			t.Errorf("sent %s, which airframes.io ignores", wrong)
		}
	}
	if m := ms[0]; m.Station.ID != 237407385 || m.Station.Ident != "OV-KEIK-VDL" || m.Level == nil || *m.Level != -34 {
		t.Errorf("message %+v", m)
	}
	c.StationMessages(context.Background(), 1, since, 0)
	if got.Has("before_id") {
		t.Errorf("before_id with none: %v", got)
	}
}

func TestStationByIdent(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stations/ident/OV-KEIK-VDL":
			w.Write([]byte(`{"id":237407385,"ident":"OV-KEIK-VDL","latitude":39.9685,"longitude":-105.0929,"status":"active","nearestAirportIcao":"KEIK"}`))
		case "/stations/237407385":
			w.Write([]byte(`{"id":237407385,"ident":"OV-KEIK-VDL","latitude":39.9685,"longitude":-105.0929}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	c := NewClient()
	c.BaseURL = ts.URL
	st, err := c.StationByIdent(context.Background(), "OV-KEIK-VDL")
	if err != nil || st.ID != 237407385 || st.Latitude == nil || *st.Latitude != 39.9685 || st.NearestAirport != "KEIK" {
		t.Fatalf("%+v %v", st, err)
	}
	if st, err = c.StationByID(context.Background(), 237407385); err != nil || st.Ident != "OV-KEIK-VDL" {
		t.Errorf("by number: %+v %v", st, err)
	}
	if _, err := c.StationByIdent(context.Background(), "NO-SUCH"); err == nil || !strings.Contains(err.Error(), "does not know") {
		t.Errorf("unknown: %v", err)
	}
}
