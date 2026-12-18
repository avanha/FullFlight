# FullFlight

Self-hosted tracker that follows specific aircraft by combining live ADS-B positions ([adsb.lol](https://www.adsb.lol/), [adsb.fi](https://adsb.fi/)) with
ACARS/ADS-C/CPDLC datalink messages ([airframes.io](https://app.airframes.io/)), decoded with [golibacars](https://github.com/avanha/golibacars), a Go
port of [libacars](https://github.com/szpajder/libacars). Airplanes are shown individually with as much data as can be gleaned
from the feeds, and there is a lot of data in datalink messages! It makes me wish for more feeders for better coverarge.

Thanks to *thebaldgeek* of TBG-LBAND-APAC and all you datalink and ADS-B feeders!

**Note:** This app is 99% built with Claude (Sonnet 5.5 @ Medium), and that includes this README file. It gets the point across, but it reads
like AI slop, because it is.  My plan is to edit and rewrite it, to improve its readability, especially if this project gets any attention.

### Terms and Licenses

* adsb.lol provides data under the [Open Data Commons Open Database License](https://opendatacommons.org/licenses/odbl/1-0/)
* adsb.fi provides data for personal, non-commercial use only.  Check their full [terms](https://github.com/adsbfi/opendata/blob/main/README.md#terms).
* airframes.io provides a free, limited API tier. See https://app.airframes.io/pricing
* RainViewer provides its radar API free for personal and educational use, on condition that it is credited. See its [terms](https://www.rainviewer.com/api.html).
* NASA GIBS provides the satellite infrared imagery (from JMA's Himawari and NOAA's GOES) under NASA's policy of full and open sharing of data. See [NASA's data and information guidance](https://www.earthdata.nasa.gov/engage/open-data-services-software/data-information-policy).
* FullFlight is free open source released under the MIT license.

[![FullFlight tracking an A359 over the Andaman Sea](docs/screenshot.png)](https://avanha.github.io/FullFlight/)

**[Home page](https://avanha.github.io/FullFlight/)** · **[Details of every feature](docs/details.md)** ·
[Design notes](HANDOFF.md) · [airframes.io API findings](docs/airframes-api.md)


## Build and run

FullFlight is now a pure Go program: SQLite through `modernc.org/sqlite`, no C compiler or system libraries, and it
cross-compiles (`GOOS=linux GOARCH=arm64 go build ./cmd/...`).

- **Go** 1.27.3 or newer (see `go.mod`) from <https://go.dev/dl/>. Optional: `git` (names the release in the User-Agent),
  `nodejs` for the page script tests, `sqlite3` to look inside the database.

Then:

    go test ./...
    go build -o bin/ ./cmd/...           # -> bin/fullflight
    cp config.example.yaml config.yaml   # edit; then:
    bin/fullflight -config config.yaml

## Features

### Watching aircraft

- **Watchlist.** Add a flight (`UA869 2026-10-31`, `CPA113`), a registration (`B-LRM`, `N575UP`) or a hex code; the page says
  how it read each entry. US, Canadian and Australian registrations convert to a hex with no lookup.
  [Details](docs/details.md#watchlist)
- **Destination and landing.** With a destination the watch ends when the aircraft lands there; without one it ends after a
  long stop or a new callsign. A shorter stop is a stopover. [Details](docs/details.md#watchlist)
- **Why is there no track?** Each card says when ADS-B was last asked and what came back.
  [Details](docs/details.md#what-the-last-ads-b-ask-found)
- **Pausing.** A paused watch is not polled at all but keeps its data, and can be resumed.
  [Details](docs/details.md#pausing)
- **Flights ADS-B cannot see.** With an AeroDataBox key, or by searching airframes.io for the callsign, a flight watch can
  find its aircraft anyway. [Details](docs/details.md#finding-a-flight-ads-b-cannot-see)
- **ADS-B sources** take turns, are merged, and are polled gently; every request names FullFlight in its User-Agent.
  [Details](docs/details.md#ads-b-sources)

### Datalink messages

- **Fetched and decoded by us** from the raw text, never from airframes.io's own fields; a message heard by several stations
  is stored once. Positions from ADS-C, CPDLC, REP081 and FMS reports are placed in time and drawn in their own colours.
  [Details](docs/details.md#datalink-messages)
- **Airline satellite headers** (UPS, Delta) are taken off so the message inside reads as usual.
  [Details](docs/details.md#satellite-headers-ups-delta)
- **Messages delivered days late** are dated from the time inside them where there is one, so they do not move the aircraft.
  [Details](docs/details.md#messages-delivered-days-late)
- **Route and destination** come from the aircraft's own reports (787 ACMF, A350 REP081, airline position reports,
  departure reports); the sidebar shows what they said most often and how old it is.
  [Details](docs/details.md#destination-from-the-aircraft)
- **Current flight** is the newest flight worked out for a tail or hex watch, including the next one announced at the gate.
  [Details](docs/details.md#current-flight)
- **Airline operations messages** (Qantas, Air Canada, United, Alaska, Delta, China Cargo, Avianca and others) are decoded and feed the route and
  departure time; United's dispatch messages (take-off data, howgozit, release, weights, gate, turbulence) are read, with the aircraft's own requests (howgozit, landing time, runway data, gate), and blocks of a long
  message with no joined copy are put together for reading. Airbus A320-family ACMS engine reports (`REP001`, `REP003`, `REP004`, multi-phase `REP026`) decode flight conditions and side-by-side Eng 1 / Eng 2 telemetry into the message row and an Airbus ECAM-style cockpit display in the details panel. Airbus A350 and A380 maintenance reports show what raised them, and Air France and KLM's condition monitoring reports give the route and time. [Details](docs/details.md#airline-operations-messages)
- **A321neo and OOOI messages.** Frontier's position reports (labels 21 and 22), out, off, on and in times (`QP` to `QS`, also Fiji Airways'), takeoff and landing data and landing data requests are read; the fuel units were checked against the aircraft. [Details](docs/details.md#airline-operations-messages)
- **FMS plans and weather observations.** A Boeing FMS's plan with the ETA of each waypoint, and the climb, descent and cruise weather
  reports, are read for the route, the positions and the wind. [Plans](docs/details.md#fms-plan-reports) · [Observations](docs/details.md#airline-operations-messages)
- **Clearances.** Oceanic clearances and Qantas pre-departure clearances are decoded and drawn as their own layer.
  [Oceanic](docs/details.md#oceanic-clearances) · [Pre-departure](docs/details.md#pre-departure-clearances)
- **Flight plans and predicted winds** are decoded; the plan is drawn and the projection follows it, and a message that carries a route (a plan, a clearance, a request for winds, a route sent to the aircraft, a Southwest predicted route with its times) is marked and draws it when selected.
  [Plans](docs/details.md#flight-plans) · [Winds](docs/details.md#predicted-winds) · [Routes in messages](docs/details.md#the-route-a-message-carries)
- **Re-decoding.** After a decoder change, `fullflight -redecode` rebuilds stored messages from their raw text.

### Flights

- **Flights are divided by flight number.** A run of sightings of one number is a flight; a gap of six hours, or a long
  stop on the ground, splits it. [Details](docs/details.md#how-an-aircrafts-history-is-divided)
- **Route and departure** are worked out afresh each time from what the reports said and what ADS-B saw.
  [Details](docs/details.md#a-flights-route-and-departure)
- **Entering a route by hand** covers what no message gave; anything a message says wins.
  [Details](docs/details.md#entering-a-route-by-hand)
- **Flights selector.** Show the most recent flight, all of them, or any one of the last 30 days.
  [Details](docs/details.md#the-flights-selector)
- **Broken flights** are joined across a long silence when the speeds fit, and you can join or split by hand.
  [Details](docs/details.md#a-flight-that-broke-in-two)
- **Stops ADS-B never saw** are found from a climb-out near an airport (the origin it gives is marked `~`), or from route reports that change route with a long wait between (out and back, or on to a third airport, under one number).
  [Stop never seen](docs/details.md#a-stop-ads-b-never-saw) · [Seen taking off](docs/details.md#seen-taking-off)
- **Next-flight chatter** (messages about the following flight sent mid-flight) is set aside.
  [Details](docs/details.md#next-flight-chatter)
- **Explain.** A link under the Flights selector (and `GET /api/flights/{hex}/explain`) says why each flight looks the way it does.
  [Details](docs/details.md#why-a-flight-looks-the-way-it-does)
- **The time a message counts as** is worked out once, when it is stored, and every flight rule reads that one time.
  [Details](docs/details.md#the-time-a-message-counts-as)
- **Late reports** count for the flight they happened during, not the one they arrived in.
  [Late reports](docs/details.md#reports-delivered-late) · [Why late](docs/details.md#why-late)
- **Messages tagged with another flight** (late VHF uploads) are greyed and left out of the chosen flight.
  [Details](docs/details.md#messages-tagged-with-another-flight)
- **A stale callsign at power-up** is not mistaken for the end of the last flight.
  [Details](docs/details.md#a-stale-callsign-at-power-up)
- **History loaded.** The page loads four days; older flights are fetched when chosen.
  [Details](docs/details.md#how-much-history-the-page-loads)

### The map

- **Unified track.** One line runs through every plausible position from every source, each in its own colour; the legend
  switches to a line per source. [Details](docs/details.md#web-page)
- **Labels** sit beside what they name and can be dragged; D-ATIS, METAR and TAF requests are marked and show their airports.
  [Labels](docs/details.md#labels-are-held-away-from-what-they-name) · [D-ATIS](docs/details.md#d-atis-requests)
- **Predictions.** A selected report draws the route it expects. [Details](docs/details.md#predictions)
- **Waypoints** named in CPDLC reports get coordinates from the aircraft's own ADS-C, then the navigation database, then an
  estimate. [Details](docs/details.md#waypoints-named-in-cpdlc-reports) · [Wind barbs](docs/details.md#wind-barbs)
- **Estimated path and ghost positions** bridge silences and place messages that carry no position.
  [Path](docs/details.md#estimated-path-and-ads-b-points) · [Ghost](docs/details.md#ghost-position-for-a-message-with-no-position)
- **Projection and landing.** The plane shows how old its fix is, a look-ahead is drawn along the plan, and a landing is
  inferred when an aircraft drops out of coverage near an airport.
  [Projection](docs/details.md#projection) · [Staleness](docs/details.md#how-the-plane-shows-how-stale-its-fix-is) ·
  [Landing](docs/details.md#landing)
- **Weather.** RainViewer radar and NASA GIBS infrared satellite overlays, live or for the time of the selected message (infrared from GIBS's
  90-day archive). [Radar](docs/details.md#weather-radar) · [Infrared at a time](docs/details.md#satellite-ir-at-the-selected-time)
- **Search.** Fixes and airports by name or code. [Fixes](docs/details.md#fix-search) · [Airports](docs/details.md#airport-search)
- **Map tiles** can be kept on the server (off by default), so several browsers cost OpenStreetMap one request per tile.
  [Details](docs/details.md#map-tiles)
- **The page** folds Targets and Messages like an accordion and remembers your choices.
  [Details](docs/details.md#web-page)

### Other screens and tools

- **Airframes and notes.** Every aircraft we know of, sortable, with its country of registration, operator and type (which you can enter by hand where no feed gave one), and notes that never expire. An address that cannot be a registration's (another state's block) is flagged and not used. [Details](docs/details.md#airframes-and-notes)
- **Stations.** Which receivers delivered our messages, and how late (overall and by kind of message); the ⓘ on a message opens a side panel with how it was received (station and where it is, link, frequency). [Details](docs/details.md#stations)
- **My station.** Set `airframes: station:` in the config and the Heard page shows the aircraft your own receiving station heard in the last 5, 10, 15 or 30 minutes, laid out like the map page: the aircraft in a list at the left with the messages of the one chosen under it (ⓘ opens how each was received), and on the map each message drawn as the map page draws it (its colour, wind barb, ATIS diamond), the track through them, and where each aircraft is now. Any other station can be looked at the same way from a **live** link on the Stations page (`/heard.html?station=NAME`). [Details](docs/details.md#heard-by-your-own-station)
- **Stats.** What we hold, how many requests we have made to each service, and how big things are. [Details](docs/details.md#stats)
- **Links to a flight tracker.** A call sign is a link that opens the flight on FlightAware or Flightradar24, as chosen on the Settings page (hamburger menu). [Details](docs/details.md#settings-and-links-to-a-flight-tracker)
- **Backfill.** Read adsb.lol's daily archives to fill the track from before an aircraft was followed.
  [Details](docs/details.md#backfilling-a-track-from-adsblols-archive) · [When it fails](docs/details.md#when-it-does-not-work)
- **Recording the radar.** Off by default: keeps the RainViewer radar tiles around followed aircraft, which RainViewer itself drops after two hours;
  a map layer draws the recorded radar for the time of the selected message, and can dim or lighten the places it covers (and hatch where RainViewer has no radar).
  [Details](docs/details.md#recording-the-radar) · [Plan](docs/weather-recording-plan.md)
- **Storage and purging.** Everything is kept by default (tens of MB a month); `-stats` and `-purge-older-than` manage it.
  [Details](docs/details.md#storage-and-purging)

## Status

Done: the watchlist, the ADS-B poller with source fallback, the SQLite track log, the message fetcher and decoder, the web
page, waypoints learned from messages, the division of an aircraft's history into flights, flight plans, predictions and the
projection, estimated paths, weather overlays, wind barbs, the unified track, airframe notes, and fix and airport search.

Not yet:

- The contents of the A350 and A380 engine, fuel and parameter reports (only their headers and the names of their parameters
  are read; the XML maintenance report is read in full), the compressed engine files (`EXW…`), and the other numbers of the performance reports.
- Comparing an ADS-C report's predicted ETA with the actual passage of the waypoint, and showing the error.
- Live updates pushed to the page (it polls; SSE would replace that).
- Deployment docs: a systemd unit and a reverse proxy example. (HTTP basic auth is built in; see `config.example.yaml`.)
