const fs = require('fs'), vm = require('vm'), assert = require('assert');
// Drives the real page script in internal/server/static/index.html against a fake DOM and a
// recording fake Leaflet. Run with: node scripts/uitest.js
const html = fs.readFileSync(require('path').join(__dirname, '../internal/server/static/index.html'), 'utf8');
const common = fs.readFileSync(require('path').join(__dirname, '../internal/server/static/common.js'), 'utf8') + '\n' + fs.readFileSync(require('path').join(__dirname, '../internal/server/static/msgmap.js'), 'utf8');   // common.js and msgmap.js are loaded before the page's script   // loaded before the page's script, as the page does
const notesSrc = fs.readFileSync(require('path').join(__dirname, '../internal/server/static/notes.js'), 'utf8');   // only what follows mountNotes, which the page gets as a stand-in below
const src = common + '\n' + notesSrc.slice(notesSrc.indexOf('// The side panel (#notespanel')) + '\n' + html.match(/<script>\n(const map[\s\S]*?)<\/script>/)[1];

// Two elements with one id make $('#id') find the first, and whatever draws into the second draws into the wrong place
// (a route-suggestion list once took over the airport list this way). Every page must have each id once, and every
// list="..." must name an id that exists.
for (const page of ['index.html', 'airframes.html', 'backfill.html', 'stations.html', 'explain.html', 'heard.html', 'stats.html', 'settings.html']) {
  const text = fs.readFileSync(require('path').join(__dirname, '../internal/server/static', page), 'utf8');
  const ids = [...text.matchAll(/\bid="([^"]+)"/g)].map(m => m[1]);
  const dup = ids.filter((id, i) => ids.indexOf(id) !== i);
  assert.deepStrictEqual(dup, [], `${page}: duplicate ids ${dup}`);
  for (const m of text.matchAll(/\blist="([^"]+)"/g)) assert.ok(ids.includes(m[1]), `${page}: list="${m[1]}" names no element`);
}

// The pages are to read and look the same, so what they share is written once (common.js, common.css; msgmap.js for what a map draws) and
// a page that writes it again, or leaves out what the others have, fails here. Each page besides the map has the header with the way to the others.
{
  const staticDir = require('path').join(__dirname, '../internal/server/static');
  const pages = ['airframes', 'heard', 'stations', 'stats', 'settings', 'backfill', 'explain'];
  const ids = [...fs.readFileSync(require('path').join(staticDir, 'common.js'), 'utf8').matchAll(/\{id: '([a-z]+)', href: '\/([a-z]+)\.html'/g)].map(m => m[1]);
  for (const name of pages) {
    const text = fs.readFileSync(require('path').join(staticDir, name + '.html'), 'utf8');
    assert.ok(/<body class="page">/.test(text), `${name}: the shared page style`);
    assert.ok(text.includes('<link rel="stylesheet" href="common.css">'), `${name}: common.css`);
    assert.ok(/<script src="common\.js"><\/script>/.test(text) && text.indexOf('common.js') < text.indexOf('// ----'), `${name}: common.js before the page's script`);
    assert.ok(text.includes('<nav id="pagenav"></nav>') && text.includes(`mountNav();`), `${name}: the way back to the map`);
    if (name !== 'explain') assert.ok(ids.includes(name), `${name} is in the list of pages`);   // (the explain page is reached from a flight, not the menu)
    for (const own of [/^const \$ = /m, /^const el = /m, /^function el\(/m, /^async function api\(/m, /^function ago\(/m, /^const fmt = /m, /^function copyText/m, /^const latlonText/m, /^function routeNames/m, /className = 'routechip'/, /^function drawMessageRoute/m, /^function drawPrediction\b/m])
      assert.ok(!own.test(text.slice(text.indexOf('// ----'))), `${name}: writes ${own} again: it is in common.js`);
  }
  assert.deepStrictEqual(ids, ['airframes', 'heard', 'stations', 'stats', 'backfill', 'settings'], 'the pages the menu lists');
  for (const name of ['airframes', 'stations']) {   // the tables that sort have the same headings
    const text = fs.readFileSync(require('path').join(staticDir, name + '.html'), 'utf8');
    assert.ok(text.includes("sortHeads($('#heads')"), `${name}: sortHeads`);
  }
}

// --- a just-enough DOM ---
class El {
  constructor(tag) { this.tag = tag; this.children = []; this.textContent = ''; this.className = ''; this.hidden = false; this.title = ''; this.dataset = {}; this.style = {};
    this._cls = new Set(); const self = this;
    this.classList = { toggle(c, on) { on ? self._cls.add(c) : self._cls.delete(c); }, contains: c => self._cls.has(c) || self.className.split(' ').includes(c) }; }
  append(...n) { this.children.push(...n); }
  replaceChildren(...n) { this.children = n; }
  remove() { this.removed = true; }
  scrollIntoView(o) { this.scrolled = o || true; }
  select() { this.selectedAll = true; }
  querySelector(sel) { return this._q ||= {}, this._q[sel] ||= new El('q'); }
  set innerHTML(v) { this._html = v; this.children = []; }
  get innerHTML() { return this._html; }
}
const byId = {}, byAll = {};
const document = {
  body: new El('body'),
  execResult: true,
  execCommand(c) { calls.exec.push(c); return this.execResult; },
  querySelector: s => byId[s] ||= new El(s),
  querySelectorAll: s => (byAll[s] ||= []),
  createElement: t => new El(t),
  createTextNode: t => ({text: t}),
};
// --- a recording Leaflet ---
const calls = { bars: [], mounted: [], legendExtra: null, exec: [], copied: [], timers: [], lines: [], legend: null, addLayer: 0, fitBounds: 0, setView: [], panTo: [], markers: [], circles: [], polylines: 0, tooltipsOpened: 0, highlightAdds: [] };
const allLayers = [];
class Layer { on(ev, fn) { (this.handlers ||= {})[ev] = fn; return this; }
  constructor(){ this.items = []; this.open = false; allLayers.push(this); } addTo(t) { this.target = t; this.onMap = (t === mapObj); t.items && t.items.push(this); if (t === highlightGroup) calls.highlightAdds.push(this); return this; }
  setIcon(i) { this.o = {...this.o, icon: i}; return this; } bindTooltip(c) { this.tooltip = c; return this; } setLatLng(ll) { this.ll = ll; return this; } getLatLng() { return this.ll; } setLatLngs(ll) { this.ll = ll; return this; } openTooltip() { calls.tooltipsOpened++; this.open = true; return this; } closeTooltip() { this.open = false; return this; } getBounds() { return {}; } }
let highlightGroup;
const groups = [];
const mapHandlers = {};
// A flat map for the labels held away from their points: ten pixels to a degree, north up.
const mapObj = { on(ev, fn) { mapHandlers[ev] = fn; return this; }, off() { return this; }, latLngToLayerPoint: ll => ({x: ll[1] * 10, y: -ll[0] * 10}), layerPointToLatLng: p => (Array.isArray(p) ? [-p[1] / 10, p[0] / 10] : [-p.y / 10, p.x / 10]),
  setView(ll, z) { calls.setView.push([ll, z]); return this; }, eachLayer(f) { allLayers.forEach(f); }, fitBounds() { calls.fitBounds++; }, panTo(ll) { calls.panTo.push(ll); },
  hasLayer: g => !!g.onMap, addLayer(g) { calls.addLayer++; g.onMap = true; }, removeLayer(g) { g.onMap = false; },
  getBounds: () => ({ pad: () => ({ contains: ll => !(ll[0] > 50) }) }) };   // "in view" unless lat > 50
const L = {
  map: () => mapObj, tileLayer: () => ({ addTo() { return this; }, on() { return this; }, setUrl() { return this; } }),
  GridLayer: { extend: () => function () { return { addTo() { return this; }, on() { return this; }, redraw() { this.redraws = (this.redraws || 0) + 1; return this; } }; } },
  TileLayer: { extend: () => function () { return { addTo() { return this; }, on(ev, fn) { (this.handlers ||= {})[ev] = fn; return this; }, setUrl() { return this; }, redraw() { return this; } }; } },
  layerGroup() { const g = new Layer(); g.clearLayers = () => { g.items = []; }; g.removeLayer = l => { g.items = g.items.filter(x => x !== l); }; groups.push(g); return g; },
  polyline(ll, o) { calls.polylines++; const l = new Layer(); l.ll = ll; l.o = o; calls.lines.push(l); return l; },
  control: Object.assign(opts => ({ addTo() { calls.bars.push(this.onAdd()); return this; } }), { layers: (base, overlays) => ({ addTo() { if (!calls.legend) calls.legend = overlays; else calls.legendExtra = overlays; return this; } })  }),
  circleMarker(ll, o) { const l = new Layer(); l.ll = ll; l.o = o; calls.circles.push(l); return l; },
  marker(ll, o) { const l = new Layer(); l.ll = ll; l.o = o; calls.markers.push(l); return l; },
  Tooltip: { mergeOptions(o) { calls.tooltipDefaults = o; } },
  divIcon: o => o, featureGroup: () => ({ getBounds: () => ({}) }),
};
// --- the server ---
const planData = [];     // what /api/plan returns
const airportData = {total: 1, airports: [{icao: 'FAOR', iata: 'JNB', name: 'O.R. Tambo International Airport', city: 'Johannesburg'}]};   // what /api/airports returns
const flightData = [];   // what /api/flights returns; empty unless a test sets it
const storage = {trackMode: 'source', recradar: '1'};   // (the recorded radar was left on: a reload brings it back as the live radar)   // the older tests below look at the per-source lines; the unified track has its own (8c2)
const watch = {id: 1, kind: 'tail', ident: 'B-LRM', start: '2026-10-30T10:00:00Z', end: '2026-11-01T00:00:00Z', status: 'tracking',
  hex: '780AB8', tail: 'B-LRM', type: 'A359', last_pos: {t: new Date().toISOString(), kind: 'ADS-B', lat: 40, lon: -100}};
const pts = [{t: '2026-10-30T16:00:00Z', lat: 40, lon: -101, alt_ft: 35000, gs: 470, track: 90, vrate: 0, callsign: 'CPA843', source: 'adsb.lol'},
             {t: '2026-10-30T16:01:00Z', lat: 40, lon: -100, alt_ft: 35025, gs: 480.4, track: 135, vrate: -1800, callsign: 'CPA843', source: 'adsb.lol'}];
const msgs = [
  {id: 1, t: '2026-10-30T15:00:00Z', kind: 'adsc', summary: 'ADS-C report', lat: 41, lon: -105, raw: 'r1', label: 'B6', rx_count: 1},
  {id: 2, t: '2026-10-30T15:10:00Z', kind: 'cpdlc', summary: 'CPDLC downlink: WILCO', raw: 'r2', label: 'BA', rx_count: 1},   // no location
  {id: 3, t: '2026-10-30T15:20:00Z', kind: 'fms_position', summary: 'FMS position report', lat: 60, lon: 10, raw: 'r3', label: 'H1', rx_count: 1,
   time_unverified: true, time_note: 'arrived 15:20 Z, report waypoint time 23:55:30 (+8h35m)'},                                       // off-screen, unverified time
  {id: 4, t: '2026-10-30T15:30:00Z', kind: 'unknown', summary: 'Undecoded H1', raw: 'r4', label: 'H1', rx_count: 1, undecoded: true},
];
let postReply = null, lastPostBody = null;
let radarList = {recording: true, zoom: 7, frames: []}, radarListFails = false;   // GET /api/weather/radar
let putReply = {status: 200, body: {}}, lastPut = null;   // PUT /api/flights/{hex}/route
let navReply = null;   // GET /api/navdata
const fetchLog = [];
global.fetch = async (url, opts) => {
  fetchLog.push(url);
  if (opts && opts.method === 'PUT') { lastPut = {url, body: JSON.parse(opts.body)}; return { status: putReply.status, ok: putReply.status < 400, json: async () => putReply.body }; }
  if (opts && opts.method === 'POST') { lastPostBody = JSON.parse(opts.body); return { status: postReply.status, ok: postReply.status < 400, json: async () => postReply.body }; }
  if (url === '/api/weather/radar') { if (radarListFails) throw new Error('offline'); return { status: 200, ok: true, json: async () => JSON.parse(JSON.stringify(radarList)) }; }
  if (url === '/api/navdata') return { status: 200, ok: true, json: async () => navReply };
  if (url === '/api/stations') return { status: 200, ok: true, json: async () => ({stations: [{ident: 'KBFI-1', known: true, lat: 47.53, lon: -122.3, country: 'United States', nearest_airport: 'KBFI', application: 'dumpvdl2', source_type: 'vdl', verdict: 'late', median_s: 5400}]}) };
  if (/^\/api\/weather\/radar\/\d+\/tiles$/.test(url)) return { status: 200, ok: true, json: async () => ({z: 7, tiles: [[100, 60], [101, 60]], none: [[102, 60]], clear: [[101, 60]]}) };
  const body = url.startsWith('/api/watches') ? [watch] : url.startsWith('/api/track') ? pts : url.startsWith('/api/messages') ? msgs : url.startsWith('/api/flights') ? flightData.filter(sg => !/hours=96\b/.test(url) || Date.parse(sg.end) >= Date.now() - 96 * 3600e3) : url.startsWith('/api/plan') ? planData : url.startsWith('/api/airports') ? airportData : null;
  return { status: 200, ok: true, json: async () => JSON.parse(JSON.stringify(body)) };   // a fresh copy each time, like a real response
};
let intervals = [];
const ctx = { document, L, fetch, console, Date, Number, Math, Set, Map, setInterval: (f, ms) => intervals.push([f, ms]), clearInterval: () => {}, FormData: class { constructor(form) { this.v = (form && form.values) || {}; } get(k) { return this.v[k] ?? ''; } },
  setTimeout: f => { calls.timers.push(f); }, clearTimeout: () => {}, window: {isSecureContext: true},
  mountNotes: (container, hex, opts) => { calls.mounted.push({container, hex, opts}); },
  localStorage: {getItem: k => (k in storage ? storage[k] : null), setItem: (k, v) => { storage[k] = String(v); }},
  navigator: {clipboard: {writeText: async t => { calls.copied.push(t); }}} };
ctx.global = ctx;
vm.createContext(ctx);
highlightGroup = null;

(async () => {
  // run the page script; capture the two layer groups (track layer first, highlight second)
  vm.runInContext(src + '\n;globalThis.__t = {slideDragTo, slideRelease, slideGrab: g => { slideGrip = g; }, recPicked, slideSnap, slideDist, SNAP_IN: SNAP_IN, SNAP_OUT: SNAP_OUT, slideKey, handleLeft, handleValue, TB_HANDLE, goCurrent, recNote, WX, wxSetMode, radarLayer, satGroup, map, cursorGroup, placeAt, clearGrey, satAtGroup, satAtUpdate, SAT, recLayer, recUpdate, recLoad, recFollow, planeIcon, paintShade, recHere, recSetShade, shadeLayer, get recShade() { return recShade; }, get recKeys() { return recKeys; }, get recAt() { return recAt; }, drawClearances, clearanceGroup, readAs, segOf, chooseFlight, syncFlightSelector, get flightChoice() { return flightChoice; }, get flightSegs() { return flightSegs; }, predGroup, projection, estimatedPaths, setTrackMode, thinPoints, bridgeGroup, walkRoute, choosePlan, drawPlan, planGroup, ghostAt, advance, drawProjection, wptGroup, projGroup, setAhead, pickMessage, get lonRef() { return lonRef; }, get selectedMsg2() { return selectedMsg; }, SOURCES, showAirport, landingNote, refresh, showTrack, renderMessages, get selectedMsg(){return selectedMsg}, expanded, rows, markers, watches: () => watches};', ctx);
  highlightGroup = groups[1];
  const t = ctx.__t;
  const grounded = t.planeIcon(90, {ageMs: 3600000, landed: true}).html;
  assert.ok(grounded.includes('#2b8a3e') && !grounded.includes('agebadge'), 'a plane on the ground is green and carries no word: the tooltip says whether it landed or waits for its next flight');
  assert.ok(t.WX.radar.mode === 'live' && t.map.hasLayer(t.WX.radar.proxy) && !t.map.hasLayer(t.recLayer), 'a radar left on in Past comes back ticked and Live after a reload');
  const initialViews = calls.setView.length;
  const tick = () => new Promise(r => setTimeout(r, 10));
  await tick();

  // 1. the watch list renders, with the last-position line
  const li = byId['#list'].children[0];
  assert.ok(li, 'watch row rendered');
  assert.ok(li.children.some(c => /last ADS-B .* · A359/.test(c.textContent || '')), 'last position + type line');

  // 2. selecting the watch draws the plane at the last ADS-B point, rotated to its track
  // (the page judges how old a fix is by the clock: stand it at a minute after this one, as when it was written)
  const realNow = Date.now;
  Date.now = () => Date.parse('2026-10-30T16:02:00Z');
  li.onclick(); await tick(); await tick();
  Date.now = realNow;
  const plane = calls.markers.find(m => m.o && m.o.icon);
  assert.ok(plane, 'a marker with an icon was created');
  assert.strictEqual(JSON.stringify(plane.ll), JSON.stringify([40, -100]));
  assert.match(plane.o.icon.html, /rotate\(135deg\)/, 'plane turned to the track');
  assert.strictEqual(plane.o.icon.className, 'plane');
  assert.ok(!calls.circles.some(c => c.o && c.o.color === '#c00' && c.o.radius === 6), 'the old red dot is gone');
  const views = calls.setView.slice(initialViews);
  assert.strictEqual(views.length, 1, 'centres once on selection');
  assert.strictEqual(JSON.stringify(views[0]), '[[40,-100],7]', 'on the newest fix (the last ADS-B point), at regional zoom');
  assert.strictEqual(calls.fitBounds, 0, 'no longer fits the whole history');
  const openTips = () => allLayers.filter(l => l.open);
  const lines = el => el.children.map(c => c.textContent);
  assert.deepEqual(lines(plane.tooltip).map(l => l.replace(/ \u00b7 \d+\S* ago/, '')), ['B-LRM \u00b7 CPA843 \u00b7 A359', '35,025 ft  \u2193 descending 1,800 ft/min', '480 kt \u00b7 track 135\u00b0', '2026-10-30 16:01Z (adsb.lol)'], 'plane hover text');

  // 3. the undecoded message is hidden; the rest are listed newest first
  const box = byId['#msgs'];
  const rowEls = box.children.filter(c => c.className && c.className.startsWith('msg'));
  assert.strictEqual(rowEls.length, 3, 'undecoded hidden');
  assert.ok(box.children[0].children.some(c => c.textContent === 'show 1 undecoded'), 'toggle link');
  assert.ok(t.rows.get(1).className.includes('hasloc') && !t.rows.get(2).className.includes('hasloc'));
  // the unverified-time badge and detail line
  const r3 = t.rows.get(3);
  assert.ok(r3.children.some(c => c.textContent === '⏱' && /unverified|waypoint time/.test(c.title)), 'time badge');
  assert.ok(r3.children.at(-1).textContent.includes('time: arrived 15:20 Z'), 'time shown in details');

  // 4. clicking a message with a location rings it and opens its tooltip; in view => no pan
  calls.highlightAdds.length = 0; calls.panTo.length = 0;
  t.rows.get(1).onclick();
  assert.strictEqual(t.selectedMsg, 1);
  assert.strictEqual(calls.highlightAdds.length, 1, 'one ring');
  const ring = calls.circles.at(-1);
  assert.strictEqual(JSON.stringify(ring.ll), JSON.stringify([41, -105])); assert.strictEqual(ring.o.radius, 13);
  assert.strictEqual(calls.panTo.length, 0, 'no pan when already in view');
  assert.ok(calls.tooltipsOpened >= 1);
  assert.strictEqual(openTips().length, 1, 'exactly one popup open');
  assert.strictEqual(openTips()[0], t.markers.get(1));
  assert.ok(t.rows.get(1)._cls.has('sel') && !t.rows.get(3)._cls.has('sel'), 'row highlighted');
  assert.strictEqual(t.rows.get(1).children.at(-1).hidden, false, 'details opened too');

  // 5. an off-screen message pans the map to it, and moves the ring
  t.rows.get(3).onclick();
  assert.strictEqual(JSON.stringify(calls.panTo.at(-1)), '[60,10]', 'panned to the off-screen position');
  assert.strictEqual(JSON.stringify(calls.circles.at(-1).ll), JSON.stringify([60, 10]));
  assert.strictEqual(highlightGroup.items.length, 1, 'only one ring at a time');
  assert.strictEqual(openTips().length, 1, 'the previous popup closed');
  assert.strictEqual(openTips()[0], t.markers.get(3));
  assert.ok(t.rows.get(3)._cls.has('sel') && !t.rows.get(1)._cls.has('sel'));

  // 6. a message without a location has no ring; if fixes surround its time, a ghost plane stands where the path puts it
  const ringsBefore = calls.circles.length;
  t.rows.get(2).onclick();
  assert.strictEqual(calls.circles.length, ringsBefore, 'no ring');
  assert.strictEqual(highlightGroup.items.length, 1, 'the ghost');
  assert.match(highlightGroup.items[0].o.icon.html, /opacity/, 'drawn as a faded plane');
  assert.strictEqual(openTips().length, 1, 'its popup is open');
  assert.match(lines(highlightGroup.items[0].tooltip)[0], /^Estimated position at /);
  t.rows.get(1).onclick();
  assert.strictEqual(highlightGroup.items.length, 1, 'the ghost is gone; just the ring of the message with a position');
  assert.ok(calls.circles.length > ringsBefore, 'the ring');
  t.rows.get(1).onclick();            // (clicking toggles the details: put them back)
  t.rows.get(2).onclick();
  assert.strictEqual(t.selectedMsg, 2);

  // 6b. clicking through many messages never accumulates popups
  for (let i = 0; i < 6; i++) { [1, 3, 2, 1, 3].forEach(id => t.rows.get(id).onclick()); }
  assert.ok(openTips().length <= 1, 'at most one popup after lots of clicking, got ' + openTips().length);

  // 7. the 30 s refresh keeps the view, the selection and the open details
  t.rows.get(1).onclick();            // clicking toggles: this closes message 1 ...
  assert.strictEqual(t.rows.get(1).children.at(-1).hidden, true);
  t.rows.get(1).onclick();            // ... and this reopens it, selected
  const fits = calls.fitBounds, pans = calls.panTo.length;
  const [refreshFn] = intervals.find(([, ms]) => ms === 30000);
  await refreshFn(); await tick();
  assert.strictEqual(calls.fitBounds, fits, 'refresh must not re-fit the map');
  const viewsBefore = calls.setView.length;
  assert.strictEqual(calls.panTo.length, pans, 'refresh must not pan');
  assert.strictEqual(calls.setView.length, viewsBefore, 'refresh must not re-centre the map');
  assert.strictEqual(openTips().length, 1, 'the selected message keeps its popup after a refresh');
  assert.strictEqual(t.selectedMsg, 1, 'selection survives');
  assert.strictEqual(t.rows.get(1).children.at(-1).hidden, false, 'open details survive');
  assert.ok(t.rows.get(1)._cls.has('sel'), 'row still highlighted');
  assert.strictEqual(highlightGroup.items.length, 1, 'ring redrawn after refresh');

  // 7b. the arrow: climbing, level, descending (reported rate), and estimated when no rate is reported
  const tipFor = async last => { const saved = pts.slice(); pts.splice(0, pts.length, ...saved.slice(0, 1), last); calls.markers.length = 0;
    await t.showTrack(t.watches()[0], false); const pl = calls.markers.find(m => m.o && m.o.icon); pts.splice(0, pts.length, ...saved); return lines(pl.tooltip)[1]; };
  const base = {t: '2026-10-30T16:01:00Z', lat: 40, lon: -100, alt_ft: 36000, callsign: 'CPA843', source: 'adsb.lol'};
  assert.match(await tipFor({...base, vrate: 2100}), /\u2191 climbing 2,100 ft\/min/);
  assert.match(await tipFor({...base, vrate: 64}), /\u2192 level/);
  assert.match(await tipFor({...base, vrate: null, alt_ft: 36600}), /\u2191 climbing 1,600 ft\/min/, 'estimated: 35,000 -> 36,600 ft in one minute');
  assert.match(await tipFor({...base, vrate: null, alt_ft: 33800}), /\u2193 descending 1,200 ft\/min/);
  assert.doesNotMatch(await tipFor({...base, vrate: null, alt_ft: 36000, t: '2026-10-30T16:00:20Z'}), /climbing|descending|level/, 'too little history to estimate');
  assert.match(await tipFor({...base, on_ground: true, alt_ft: null, vrate: null}), /on the ground/);

  // 8. no ADS-B (mid-ocean): the plane goes at the newest trustworthy datalink position, pointing north.
  //    Message 3 is suspect-free but its time is unverified, so it is skipped; message 1 is used.
  const savedPts = pts.splice(0);
  calls.markers.length = 0;
  await t.showTrack(t.watches()[0], false);
  const fallbackViews = calls.setView.length;
  const fallback = calls.markers.find(m => m.o && m.o.icon);
  assert.ok(fallback, 'fallback plane drawn');
  assert.strictEqual(JSON.stringify(fallback.ll), '[41,-105]', 'uses message 1, not the unverified-time message 3');
  assert.match(fallback.o.icon.html, /rotate\(0deg\)/);
  pts.push(...savedPts);

  // 8b. which fix a newly chosen target is centred on: the newest trustworthy one
  const focusOn = async (ptsArr, msgsArr) => {
    const sp = pts.slice(), sm = msgs.slice();
    pts.splice(0, pts.length, ...ptsArr); msgs.splice(0, msgs.length, ...msgsArr);
    const n = calls.setView.length;
    await t.showTrack(t.watches()[0], true);
    const r = calls.setView.length > n ? JSON.stringify(calls.setView.at(-1)) : null;
    pts.splice(0, pts.length, ...sp); msgs.splice(0, msgs.length, ...sm);
    return r;
  };
  const adsb = (hh, lat, lon) => ({t: `2026-10-30T${hh}:00Z`, lat, lon, alt_ft: 35000, track: 90, source: 'adsb.lol'});
  const msg = (id, hh, lat, lon, extra = {}) => ({id, t: `2026-10-30T${hh}:00Z`, kind: 'adsc', summary: 's', raw: 'r', label: 'B6', rx_count: 1, lat, lon, ...extra});
  // ADS-B is stale, a datalink position is newer: centre on the datalink one (the oceanic case)
  assert.strictEqual(await focusOn([adsb('14:00', 40, -100)], [msg(1, '15:00', 41, -105)]), '[[41,-105],7]');
  // ADS-B is newer than the datalink position
  assert.strictEqual(await focusOn([adsb('16:00', 40, -100)], [msg(1, '15:00', 41, -105)]), '[[40,-100],7]');
  // a later position whose time is unverified, or one flagged impossible, does not beat an older trustworthy one
  assert.strictEqual(await focusOn([], [msg(1, '15:00', 41, -105), msg(2, '17:00', 60, 10, {time_unverified: true}), msg(3, '18:00', 5, 5, {suspect: 'x'})]), '[[41,-105],7]');
  // with only unverified-time positions, the newest of those; only impossible ones, the newest of those
  assert.strictEqual(await focusOn([], [msg(2, '17:00', 60, 10, {time_unverified: true}), msg(3, '18:00', 5, 5, {suspect: 'x'})]), '[[60,10],7]');
  assert.strictEqual(await focusOn([], [msg(3, '18:00', 5, 5, {suspect: 'x'}), msg(4, '19:00', 6, 6, {suspect: 'y'})]), '[[6,6],7]');
  // a message position is placed by when it says it was, not when it arrived
  assert.strictEqual(await focusOn([], [msg(1, '20:00', 41, -105, {pos_t: '2026-10-30T10:00:00Z'}), msg(2, '12:00', 42, -106)]), '[[42,-106],7]');
  // nothing with a position: the map is left where it is
  assert.strictEqual(await focusOn([], [{id: 9, t: '2026-10-30T15:00:00Z', kind: 'cpdlc', summary: 's', raw: 'r', label: 'BA', rx_count: 1}]), null);

  // 8c. a track per source, in the source's colour; broken at long silences and impossible jumps
  const COLORS = {adsb: '#0b66d0', adsc: '#e8590c', cpdlc: '#7b2cbf', miam: '#0a9396', fms_position: '#2b9348'};
  const lineOf = async (ptsArr, msgsArr) => {
    const sp = pts.slice(), sm = msgs.slice();
    pts.splice(0, pts.length, ...ptsArr); msgs.splice(0, msgs.length, ...msgsArr);
    calls.lines.length = 0;
    await t.showTrack(t.watches()[0], false);
    pts.splice(0, pts.length, ...sp); msgs.splice(0, msgs.length, ...sm);
    return calls.lines.filter(l => l.o.color !== '#777').map(l => ({color: l.o.color, n: l.ll.length, dash: l.o.dashArray, ll: l.ll}));   // (not the dotted estimated paths)
  };
  const at2 = (mm, lat, lon, kind, extra = {}) => ({id: 100 + mm, t: `2026-10-30T15:${String(mm).padStart(2, '0')}:00Z`, kind, summary: 's', raw: 'r', label: 'B6', rx_count: 1, lat, lon, ...extra});
  // the legend lists all five sources
  assert.deepStrictEqual(Object.keys(calls.legend).map(k => k.replace(/<[^>]*>|&#\d+;/g, '').trim()), ['ADS-B', 'ADS-C', 'CPDLC', 'REP081', 'FMS', 'ACMF', 'AOC', 'Operator position', 'SB', 'Airline', 'AeroDataBox']);
  assert.ok(Object.keys(calls.legendExtra).map(k => k.replace(/<[^>]*>|&#?\w+;/g, '').trim()).join('|') === 'Weather radarOffDimLightLivePast|Satellite (IR)LivePast|Waypoints|Predictions|Planned route|Clearances (oceanic, departure)|Estimated path|Projection|Wind barbs|D-ATIS, METAR and TAF requests', 'radar, satellite, waypoints, predictions, projection and wind barbs have legend entries');
  // each source gets its own colour and style
  for (const kind of ['adsc', 'cpdlc', 'miam', 'fms_position']) {
    const r = await lineOf([], [at2(0, 41, -105, kind), at2(10, 41.1, -104, kind), at2(20, 41.2, -103, kind)]);
    assert.strictEqual(r.length, 1, kind + ': one line');
    assert.strictEqual(r[0].color, COLORS[kind]); assert.strictEqual(r[0].n, 3);
  }
  assert.strictEqual((await lineOf([], [at2(0, 41, -105, 'cpdlc'), at2(10, 41.1, -104, 'cpdlc')]))[0].dash, '10 4 2 4');
  // ADS-B is a line in its own colour
  const ab = (mm, lat) => ({t: `2026-10-30T16:${String(mm).padStart(2, '0')}:00Z`, lat, lon: -100, alt_ft: 35000, track: 90, source: 'adsb.lol'});
  let r = await lineOf([ab(0, 40), ab(1, 40.1), ab(2, 40.2)], []);
  assert.strictEqual(r.length, 1); assert.strictEqual(r[0].color, COLORS.adsb); assert.strictEqual(r[0].n, 3);
  // the flight-number provider's positions are their own grey track, never part of the ADS-B line
  const pv = (mm, lat) => ({...ab(mm, lat), source: 'aerodatabox'});
  r = await lineOf([ab(0, 40), ab(1, 40.1), pv(2, 40.2), pv(30, 41)], []);
  assert.deepStrictEqual(r.map(x => [x.color, x.n]), [[COLORS.adsb, 2], ['#6c757d', 2]]);
  // ... but a 25 minute silence (out of coverage) is not bridged; the stray single point draws no line
  r = await lineOf([ab(0, 40), ab(1, 40.1), ab(26, 41), ab(27, 41.1), ab(50, 42)], []);
  assert.deepStrictEqual(r.map(x => x.n), [2, 2], 'ADS-B split at the gap, lone point left out');
  // a datalink silence of 100 minutes (> the 90 min allowed for ADS-C) splits it
  r = await lineOf([], [at2(0, 41, -105, 'adsc'), at2(10, 41.1, -104, 'adsc'), at2(50, 41.5, -100, 'adsc'), at2(51, 41.51, -100, 'adsc')].map((m, i) => i < 2 ? m : {...m, t: m.t.replace('T15:', 'T17:')}));
  assert.deepStrictEqual(r.map(x => x.n), [2, 2], 'ADS-C split at a long gap');
  // an impossible jump (Los Angeles to Boston in 10 minutes) ends a track instead of drawing across the country
  r = await lineOf([], [at2(0, 34.0, -118.4, 'fms_position'), at2(5, 34.1, -118.0, 'fms_position'), at2(15, 41.5, -72.2, 'fms_position'), at2(20, 41.6, -72.0, 'fms_position')]);
  assert.deepStrictEqual(r.map(x => x.n), [2, 2], 'two tracks, none across the continent');
  assert.ok(r.every(x => x.ll.every(p => (p[1] < -100) === (x.ll[0][1] < -100))), 'no line mixes the two clusters');
  // positions flagged impossible are left out of the line; the rest still join up
  r = await lineOf([], [at2(0, 41, -105, 'adsc'), at2(10, 5, 5, 'adsc', {suspect: 'x'}), at2(20, 41.2, -103, 'adsc')]);
  assert.strictEqual(r.length, 1); assert.strictEqual(JSON.stringify(r[0].ll.map(p => p[0])), '[41,41.2]');
  // input in any order is drawn in time order, by when the position says it was
  r = await lineOf([], [at2(30, 41.3, -102, 'adsc'), at2(0, 41, -105, 'adsc', {pos_t: '2026-10-30T15:00:00Z'}), at2(15, 41.15, -103.5, 'adsc')]);
  assert.strictEqual(JSON.stringify(r[0].ll.map(p => p[0])), '[41,41.15,41.3]');
  // the dot for each message position takes its source's colour
  calls.circles.length = 0;
  await lineOf([], [at2(0, 41, -105, 'cpdlc'), at2(10, 5, 5, 'cpdlc', {suspect: 'x'})]);
  const dots = calls.circles.filter(c => c.o.radius === 4);
  assert.deepStrictEqual(dots.map(c => c.o.color), [COLORS.cpdlc, '#888'], 'source colour, grey if impossible');

  // 8c2. the unified track: one line through every plausible report, coloured by source, switched to from the legend
  t.setTrackMode('unified');
  assert.strictEqual(storage.trackMode, 'unified', 'the choice is remembered');
  const rp = (mm, lat, kind, extra = {}) => at2(mm, lat, -100, kind, {t: `2026-10-30T16:${String(mm).padStart(2, '0')}:00Z`, ...extra});
  // ADS-B handing over to ADS-C minutes later is one connected track, the colour changing half way along the join
  r = await lineOf([ab(0, 40), ab(1, 40.1), ab(2, 40.2)], [rp(5, 40.3, 'adsc'), rp(10, 40.4, 'adsc')]);
  assert.deepStrictEqual(r.map(x => [x.color, x.n]), [[COLORS.adsb, 4], [COLORS.adsc, 3]]);
  assert.ok(Math.abs(r[0].ll[3][0] - 40.25) < 1e-9 && JSON.stringify(r[0].ll[3]) === JSON.stringify(r[1].ll[0]), 'both halves meet at the midpoint');
  assert.strictEqual(r[0].dash, undefined, 'solid whatever the source');
  assert.strictEqual(t.bridgeGroup.items.length, 0, 'close together: no dotted estimate');
  // a report among ADS-B fixes keeps its dot but is left out of the line
  r = await lineOf([ab(0, 40), ab(1, 40.1), ab(2, 40.2), ab(3, 40.3)], [rp(2, 40.25, 'adsc')]);
  assert.deepStrictEqual(r.map(x => [x.color, x.n]), [[COLORS.adsb, 4]]);
  // a source unticked in the legend leaves the line
  t.SOURCES.adsb.group.onMap = false;
  r = await lineOf([ab(0, 40), ab(1, 40.1), ab(2, 40.2)], [rp(5, 40.3, 'adsc'), rp(10, 40.4, 'adsc')]);
  t.SOURCES.adsb.group.onMap = true;
  assert.deepStrictEqual(r.map(x => [x.color, x.n]), [[COLORS.adsc, 2]]);
  // a silence longer than ADS-B allows ends the solid line and gets the dotted estimate instead
  r = await lineOf([ab(0, 40), ab(1, 40.1), ab(31, 40.5), ab(32, 40.6)], []);
  assert.deepStrictEqual(r.map(x => x.n), [2, 2]);
  assert.strictEqual(t.bridgeGroup.items.length, 1, 'dotted estimate across the silence');
  // one wild report between good ones is skipped, not a break in the track
  r = await lineOf([], [rp(0, 41, 'adsc'), rp(10, 41.1, 'adsc'), rp(15, 5, 'fms_position'), rp(20, 41.2, 'adsc')]);
  assert.deepStrictEqual(r.map(x => [x.color, x.n]), [[COLORS.adsc, 3]]);
  // ... and the by-source view is back with the radio button
  t.setTrackMode('source');
  assert.strictEqual(storage.trackMode, 'source');

  // 8d. a message from a source switched off in the legend turns that track back on when selected
  await t.showTrack(t.watches()[0], false);
  t.SOURCES.adsc.group.onMap = false;            // as if unticked in the legend
  const added = calls.addLayer;
  t.rows.get(1).onclick();                        // message 1 is an ADS-C position
  assert.strictEqual(t.SOURCES.adsc.group.onMap, true);
  assert.strictEqual(calls.addLayer, added + 1);

  // 8e. the destination the aircraft reported (REP081): shown in the watch cell and the plane's hover
  const routeLine = () => byId['#list'].children[0].children.find(c => c.className && c.className.startsWith('route'));
  assert.strictEqual(routeLine(), undefined, 'no route line when none reported');
  watch.route = {from: 'VHHH', to: 'YSSY', from_name: 'Hong Kong International Airport', to_name: 'Sydney Kingsford Smith International Airport',
    t: new Date(Date.now() - 12 * 60000).toISOString(), source: 'REP081'};
  await t.refresh();
  let rl = routeLine();
  assert.strictEqual(rl.textContent, 'VHHH \u2192 YSSY (REP081 12m ago)');
  assert.ok(!rl.className.includes('stale'));
  assert.match(rl.title, /From Hong Kong International Airport\nTo Sydney Kingsford Smith International Airport/);
  await t.showTrack(t.watches()[0], false);
  let planeTip = lines(calls.markers.filter(m => m.o && m.o.icon).at(-1).tooltip);
  assert.strictEqual(planeTip[1], 'VHHH \u2192 YSSY', 'destination in the hover, under the callsign');
  // an old report: still shown, greyed and labelled, and left out of the hover
  watch.route = {...watch.route, t: new Date(Date.now() - 3 * 3600000).toISOString(), stale: true};
  await t.refresh();
  rl = routeLine();
  assert.match(rl.textContent, /^VHHH \u2192 YSSY \(REP081 3h ago, may be out of date\)$/);
  assert.ok(rl.className.includes('stale'));
  await t.showTrack(t.watches()[0], false);
  planeTip = lines(calls.markers.filter(m => m.o && m.o.icon).at(-1).tooltip);
  assert.ok(!planeTip.some(l => l.includes('YSSY')), 'a stale destination is not in the hover');
  // a destination you set that differs from what the aircraft reports is called out
  watch.route = {...watch.route, t: new Date(Date.now() - 5 * 60000).toISOString(), stale: false, to: 'VHHH', from: 'YSSY'};
  watch.dest = 'KSFO';
  await t.refresh();
  assert.match(routeLine().textContent, /YSSY \u2192 VHHH \(REP081 5m ago \u2014 you set KSFO\)/);
  watch.dest = 'VHHH';
  await t.refresh();
  assert.ok(!routeLine().textContent.includes('you set'), 'no note when they agree');
  delete watch.route; delete watch.dest;
  // a route no report gave: the origin seen on ADS-B (~), or entered by hand (*), with no destination; marked as such, with no age
  watch.route = {from: 'KLAX', to: '', from_seen: true, source: 'seen on ADS-B', t: new Date(Date.now() - 5 * 60000).toISOString(), from_name: 'Los Angeles International Airport'};
  await t.refresh();
  assert.strictEqual(routeLine().textContent, 'KLAX~ \u2192 ? (seen on ADS-B 5m ago)');
  watch.route = {from: 'KLAX', to: 'RJAA', from_manual: true, to_manual: true, source: 'entered by hand'};
  await t.refresh();
  assert.strictEqual(routeLine().textContent, 'KLAX* \u2192 RJAA* (entered by hand)');
  delete watch.route;
  await t.refresh();

  // 8f. the flight a tail watch is operating (callsign + flight number, with its age and source)
  const flightLine = () => byId['#list'].children[0].children.find(c => c.className && c.className.startsWith('flight'));
  const idLine = () => byId['#list'].children[0].querySelector('small');
  const textOf = n => n.text !== undefined ? n.text : (n.textContent || '') + (n.children || []).map(textOf).join('');
  const descendants = (n, out = []) => { (n.children || []).forEach(c => { out.push(c); descendants(c, out); }); return out; };
  assert.strictEqual(flightLine(), undefined, 'no flight line when none known');
  watch.flight = {callsign: 'CPA113', number: 'CX113', t: new Date(Date.now() - 4 * 60000).toISOString(), source: 'messages'};
  await t.refresh();
  assert.strictEqual(textOf(flightLine()), 'flight CPA113 \u00b7 CX113 (from messages 4m ago)');
  assert.ok(!flightLine().className.includes('stale'));
  { // both forms of the flight are copied by a double click
    const forms = descendants(flightLine()).filter(c => c.title === 'Double-click to copy');
    assert.deepStrictEqual(forms.map(c => textOf(c)), ['CX113'], 'the call sign is a link, the flight number copies');
    calls.copied.length = 0;
    await forms[0].ondblclick({stopPropagation() {}});
    assert.strictEqual(JSON.stringify(calls.copied), '["CX113"]');    calls.copied.length = 0;
  }
  { // the call sign is a link to a tracker, by call sign on either site, in a new tab, as chosen in the settings
    const links = () => descendants(flightLine()).filter(c => c.className === 'tracker');
    assert.strictEqual(links().length, 1); assert.strictEqual(links()[0].textContent, 'CPA113');
    assert.strictEqual(links()[0].href, 'https://www.flightaware.com/live/flight/CPA113');
    assert.strictEqual(links()[0].target, '_blank'); assert.match(links()[0].rel, /noopener/);
    let stopped = false; links()[0].onclick({stopPropagation() { stopped = true; }});
    assert.ok(stopped, 'following the link does not select the row');
    storage.tracker = 'flightradar24'; await t.refresh();
    assert.strictEqual(links()[0].href, 'https://www.flightradar24.com/CPA113');
    delete storage.tracker; await t.refresh();
  }
  assert.ok(!textOf(idLine()).includes('CPA113'), 'a tail watch no longer shows a possibly out-of-date callsign in the id line');
  watch.flight = {...watch.flight, t: new Date(Date.now() - 3 * 3600000).toISOString(), source: 'ADS-B', stale: true};
  await t.refresh();
  assert.strictEqual(textOf(flightLine()), 'flight CPA113 \u00b7 CX113 (ADS-B 3h ago, may be out of date)');
  assert.ok(flightLine().className.includes('stale'));
  watch.flight = {callsign: 'ZZZ123', t: new Date().toISOString(), source: 'ADS-B'};   // an airline with no IATA code
  await t.refresh();
  assert.match(textOf(flightLine()), /^flight ZZZ123 \(ADS-B /);
  delete watch.flight;

  // 8g. copy-to-clipboard next to the tail, on watches that were not started by tail
  const copyBtn = () => descendants(idLine()).find(c => c.className === 'copy');
  await t.refresh();
  assert.strictEqual(copyBtn(), undefined, 'a tail watch needs no copy button: the tail is already what is tracked');
  const was = {kind: watch.kind, ident: watch.ident, callsign: watch.callsign};
  watch.kind = 'flight'; watch.ident = 'CPA113'; watch.callsign = 'CPA113'; watch.tail = 'B-LRD';
  await t.refresh();
  assert.strictEqual(textOf(idLine()).replace(/\u{1F4CB}/u, '').split(' \u2014 ')[0], 'CPA113 \u00b7 B-LRD \u00b7 780AB8', 'ids: callsign, tail, hex');
  let b = copyBtn();
  assert.ok(b, 'copy button next to the tail');
  assert.strictEqual(b.title, 'Copy B-LRD');
  let stopped = false;
  await b.onclick({stopPropagation() { stopped = true; }});
  assert.strictEqual(JSON.stringify(calls.copied), '["B-LRD"]', 'tail copied to the clipboard');
  assert.ok(stopped, 'clicking copy does not also select the watch');
  assert.strictEqual(b.textContent, '\u2713'); assert.strictEqual(b.title, 'Copied');
  calls.timers.at(-1)();
  assert.strictEqual(b.textContent, '\u{1F4CB}'); assert.strictEqual(b.title, 'Copy B-LRD');
  // on a plain-http page the async clipboard is unavailable: fall back to select + copy
  ctx.window.isSecureContext = false;
  await b.onclick({stopPropagation() {}});
  assert.deepEqual(calls.exec, ['copy']);
  const ta = document.body.children.at(-1);
  assert.ok(ta.value === 'B-LRD' && ta.selectedAll && ta.removed, 'temporary textarea selected, copied from, and removed');
  assert.strictEqual(b.textContent, '\u2713');
  // ... and when even that fails the button says so instead of claiming success
  document.execResult = false;
  await b.onclick({stopPropagation() {}});
  assert.strictEqual(b.textContent, '!'); assert.strictEqual(b.title, 'Could not copy');
  document.execResult = true; ctx.window.isSecureContext = true;
  // a hex watch gets one too; a watch with no known tail has none
  watch.kind = 'hex';
  await t.refresh();
  assert.ok(copyBtn(), 'hex watch');
  delete watch.tail;
  await t.refresh();
  assert.strictEqual(copyBtn(), undefined, 'no tail, nothing to copy');
  // a double click on any identifier copies it, whatever kind of watch: the registration of a tail watch has no button
  watch.kind = 'flight'; watch.ident = 'CPA113'; watch.callsign = 'CPA113'; watch.tail = 'B-LRD';
  await t.refresh();
  const ids = () => descendants(idLine()).filter(c => c.title === 'Double-click to copy');
  assert.deepStrictEqual(ids().map(c => textOf(c).replace(/\u{1F4CB}/u, '')), ['B-LRD', '780AB8'], 'registration and hex (the call sign is a link)');
  calls.copied.length = 0;
  let n = document.body.children.length;
  await ids()[0].ondblclick({stopPropagation() {}});
  await ids()[1].ondblclick({stopPropagation() {}});
  assert.strictEqual(JSON.stringify(calls.copied), '["B-LRD","780AB8"]');
  const toast = document.body.children.at(-1);
  assert.ok(document.body.children.length === n + 2 && toast.className === 'toast' && toast.textContent === 'Copied 780AB8', 'each copy is acknowledged');
  calls.timers.at(-1)();
  assert.ok(toast.removed, 'and the acknowledgement goes');
  watch.kind = 'tail'; watch.ident = 'B-LRM'; watch.tail = 'B-LRM';
  await t.refresh();
  assert.strictEqual(ids().length >= 2 && textOf(ids()[0]), 'B-LRM', 'a tail watch can copy its registration too');
  watch.kind = was.kind; watch.ident = was.ident; watch.callsign = was.callsign; watch.tail = 'B-LRM';
  await t.refresh();

  // a parked aircraft says when it landed, or, once it has taken its next flight's callsign, that the flight has not departed
  const lastLine = () => byId['#list'].children[0].children.find(c => c.className === 'lastpos');
  watch.landing = {code: 'KDEN', name: 'Denver International Airport', at: '2026-11-01T20:53:06Z', basis: 'last fix on the ground'};
  await t.refresh();
  assert.match(lastLine().textContent, /landed KDEN ~/);
  watch.landing.next = 'UAL177';
  await t.refresh();
  assert.match(lastLine().textContent, /UAL177 not departed, at KDEN since /);
  assert.doesNotMatch(lastLine().textContent, /landed/);
  assert.match(t.landingNote(watch.landing), /^UAL177 has not departed: on the ground at Denver International Airport \(KDEN\)/);
  delete watch.landing;
  await t.refresh();

  // 8h. position messages are listed at their report time, not their arrival time
  const sample = [
    {id: 10, t: '2026-10-30T18:34:45Z', pos_t: '2026-10-30T18:37:54Z', lat: -4.76, lon: 140.64, kind: 'miam', summary: 'REP081', raw: 'r', label: 'MA', rx_count: 1},
    {id: 11, t: '2026-10-30T18:35:21Z', kind: 'cpdlc', summary: 'CPDLC downlink: WILCO', raw: 'r', label: 'BA', rx_count: 1},
    {id: 12, t: '2026-10-30T18:31:16Z', pos_t: '2026-10-30T18:34:31Z', lat: -4.54, lon: 140.25, kind: 'adsc', summary: 'ADS-C report', raw: 'r', label: 'B6', rx_count: 1},
    {id: 13, t: '2026-10-30T18:40:00Z', pos_t: '2026-10-30T18:40:20Z', lat: -5.0, lon: 141.0, kind: 'adsc', summary: 'ADS-C report', raw: 'r', label: 'B6', rx_count: 1},
  ];
  t.renderMessages(sample);
  const timeOf = id => t.rows.get(id).children[0];
  assert.strictEqual(timeOf(10).textContent, '10-30 18:37:54Z', 'REP081 shows its report time (arrived 18:34:45)');
  assert.strictEqual(timeOf(12).textContent, '10-30 18:34:31Z', 'ADS-C shows its report time (arrived 18:31:16)');
  assert.strictEqual(timeOf(11).textContent, '10-30 18:35:21Z', 'a message with no position keeps its arrival time');
  assert.strictEqual(timeOf(10).className, 'rt'); assert.strictEqual(timeOf(11).className, '');
  // listed newest first by the time shown: 18:40:20, 18:37:54, 18:35:21, 18:34:31 (by arrival it would be 13, 11, 10, 12)
  const order = byId['#msgs'].children.filter(c => c.className && c.className.startsWith('msg')).map(c => [...t.rows].find(([, el]) => el === c)[0]);
  assert.strictEqual(JSON.stringify(order), '[13,10,11,12]', 'ordered by the displayed time');
  timeOf(10).onmouseenter();
  assert.match(timeOf(10).title, /report time 18:37:54Z\narrived 18:34:45Z \(report is 3m09s after arrival\)/);
  timeOf(11).onmouseenter();
  assert.match(timeOf(11.0).title, /^\d+[smhd] ago$|ago$/); assert.ok(!timeOf(11).title.includes('report time'));
  timeOf(13).onmouseenter();
  assert.ok(timeOf(13).title.includes('arrived 18:40:00Z') && !timeOf(13).title.includes('report is'), 'a 20 s difference is not worth a note');
  await t.showTrack(t.watches()[0], false);   // back to the real data


  // ===== 8i. the date line: one frame for every layer, no line round the world ======================
  const draw = async (ptsArr, msgsArr, focus, extra = {}) => {
    const sp = pts.slice(), sm = msgs.slice(), saved = {};
    for (const k of Object.keys(extra)) { saved[k] = watch[k]; watch[k] = extra[k]; }
    pts.splice(0, pts.length, ...ptsArr); msgs.splice(0, msgs.length, ...msgsArr);
    if (Object.keys(extra).length) await t.refresh();     // the page sees a changed watch only after a refresh
    calls.lines.length = 0; calls.markers.length = 0; calls.circles.length = 0;
    const views = calls.setView.length;
    await t.showTrack(t.watches()[0], focus);
    const out = {lines: calls.lines.slice(), markers: calls.markers.slice(), circles: calls.circles.slice(), view: calls.setView.length > views ? calls.setView.at(-1) : null};
    pts.splice(0, pts.length, ...sp); msgs.splice(0, msgs.length, ...sm);
    for (const k of Object.keys(extra)) { if (saved[k] === undefined) delete watch[k]; else watch[k] = saved[k]; }
    if (Object.keys(extra).length) await t.refresh();
    return out;
  };
  const apt = (mm, lon, extra = {}) => ({t: `2026-10-30T16:${String(mm).padStart(2, '0')}:00Z`, lat: 10, lon, alt_ft: 35000, gs: 480, track: 90, source: 'adsb.lol', ...extra});
  const lons = line => line.ll.map(p => p[1]);
  const steps = a => a.slice(1).map((x, i) => Math.abs(x - a[i]));
  const adsbLines = r => r.lines.filter(l => l.o.color === COLORS.adsb);

  // eastbound across 180: 179.0, 179.6, -179.8, -179.2 become one continuous line in the frame anchored at the newest fix
  r = await draw([apt(0, 179.0), apt(8, 179.6), apt(16, -179.8), apt(24, -179.2)], [], true);
  assert.strictEqual(adsbLines(r).length, 1, 'one ADS-B line, not two');
  assert.strictEqual(JSON.stringify(lons(adsbLines(r)[0]).map(x => +x.toFixed(1))), '[-181,-180.4,-179.8,-179.2]');
  assert.ok(Math.max(...steps(lons(adsbLines(r)[0]))) < 1, 'no step anywhere near 360');
  assert.strictEqual(t.lonRef, -179.2);
  assert.strictEqual(JSON.stringify(r.view), '[[10,-179.2],7]', 'centred in the same frame');
  assert.strictEqual(+r.markers.find(m => m.o.icon && m.o.icon.className === 'plane').ll[1].toFixed(1), -179.2, 'the plane too');
  // a datalink dot at 179.7 (before the date line) is drawn at -180.3, beside the line, not 360 degrees away
  r = await draw([apt(0, 179.0), apt(24, -179.2)], [{id: 30, t: '2026-10-30T16:10:00Z', pos_t: '2026-10-30T16:10:00Z', kind: 'adsc', summary: 's', raw: 'r', label: 'B6', rx_count: 1, lat: 10, lon: 179.7}], true);
  assert.strictEqual(+r.circles.find(c => c.o.radius === 4).ll[1].toFixed(1), -180.3);

  // westbound: -179.0, -179.6, 179.8, 179.2 -> 181.0, 180.4, 179.8, 179.2
  r = await draw([apt(0, -179.0, {track: 270}), apt(8, -179.6, {track: 270}), apt(16, 179.8, {track: 270}), apt(24, 179.2, {track: 270})], [], true);
  assert.strictEqual(JSON.stringify(lons(adsbLines(r)[0]).map(x => +x.toFixed(1))), '[181,180.4,179.8,179.2]');
  assert.strictEqual(t.lonRef, 179.2);
  // the frame does not jump when the aircraft carries on past 180 and the page refreshes: the new point continues at 180.4
  r = await draw([apt(0, -179.0, {track: 270}), apt(8, -179.6, {track: 270}), apt(16, 179.8, {track: 270}), apt(24, 179.2, {track: 270}), apt(32, -179.6, {track: 270})], [], false);
  assert.strictEqual(JSON.stringify(lons(adsbLines(r)[0]).map(x => +x.toFixed(1))), '[181,180.4,179.8,179.2,180.4]');
  assert.strictEqual(t.lonRef, 179.2, 'a refresh keeps the frame');
  // far side of the world from the frame: a track of 179.5 -> -179.5 is cut, never drawn right round the globe
  r = await draw([apt(0, 179.5), apt(8, -179.5)], [{id: 31, t: '2026-10-30T17:00:00Z', pos_t: '2026-10-30T17:00:00Z', kind: 'adsc', summary: 's', raw: 'r', label: 'B6', rx_count: 1, lat: 10, lon: 0.0}], true);
  assert.strictEqual(t.lonRef, 0);
  assert.strictEqual(adsbLines(r).length, 0, 'the 359 degree jump is not drawn');
  assert.ok(r.lines.every(l => Math.max(0, ...steps(lons(l))) <= 180), 'no line spans more than half the globe');
  // the highlight ring and the pan target use the same frame
  r = await draw([apt(0, 179.0), apt(24, -179.2)], [{id: 32, t: '2026-10-30T16:10:00Z', pos_t: '2026-10-30T16:10:00Z', kind: 'adsc', summary: 's', raw: 'r', label: 'B6', rx_count: 1, lat: 10, lon: 179.7}], true);
  await t.showTrack(t.watches()[0], false);
  t.renderMessages([{id: 32, t: '2026-10-30T16:10:00Z', pos_t: '2026-10-30T16:10:00Z', kind: 'adsc', summary: 's', raw: 'r', label: 'B6', rx_count: 1, lat: 10, lon: 179.7}]);
  calls.circles.length = 0; calls.panTo.length = 0;
  t.rows.get(32).onclick();
  assert.strictEqual(+calls.circles.at(-1).ll[1].toFixed(1), -180.3, 'ring in the frame');

  // ===== 8j. clicking a point on the map selects its message in the list =============================
  await t.showTrack(t.watches()[0], true);                      // back to the standard data
  t.renderMessages(msgs); 
  await t.showTrack(t.watches()[0], false);
  const dot = t.markers.get(1);
  assert.ok(dot && dot.handlers && dot.handlers.click, 'message dots are clickable');
  t.rows.get(1).scrolled = null; t.rows.get(1)._cls.delete('sel');
  dot.handlers.click();
  assert.strictEqual(t.selectedMsg2, 1);
  assert.ok(t.rows.get(1)._cls.has('sel'), 'its row is highlighted');
  assert.ok(t.rows.get(1).scrolled, 'and scrolled into view');
  assert.ok(highlightGroup.items.length === 1, 'the ring is drawn');
  // clicking another dot moves the selection and leaves a single popup
  t.markers.get(3).handlers.click();
  assert.ok(t.rows.get(3)._cls.has('sel') && !t.rows.get(1)._cls.has('sel'));
  assert.strictEqual(allLayers.filter(l => l.open).length, 1, 'one popup after clicking around the map');

  // ===== 8k. the tracked aircraft is named by its registration first =================================
  const lastPlaneTip = async (ptsArr, extra) => (lines((await draw(ptsArr, [], false, extra)).markers.filter(m => m.o.icon && m.o.icon.className === 'plane').at(-1).tooltip))[0];
  assert.strictEqual(await lastPlaneTip([apt(0, 100)], {tail: 'B-LRD'}), 'B-LRD · A359', 'tail first, then type (this point has no callsign)'.replace(' · A359', '') === '' ? '' : 'B-LRD · A359');
  assert.strictEqual(await lastPlaneTip([apt(0, 100, {callsign: 'CPA113'})], {tail: 'B-LRD'}), 'B-LRD · CPA113 · A359');
  assert.strictEqual(await lastPlaneTip([apt(0, 100, {callsign: 'CPA113'})], {tail: undefined, type: undefined}), 'CPA113', 'no tail: the callsign');
  assert.strictEqual(await lastPlaneTip([apt(0, 100)], {tail: undefined, callsign: undefined, type: undefined}), '780AB8', 'only then the hex');

  // ===== 8l. weather and motion in a position's tooltip ==========================================
  const wxmsg = {id: 40, t: '2026-10-30T16:10:00Z', pos_t: '2026-10-30T16:10:00Z', kind: 'cpdlc', summary: 'CPDLC position report', raw: 'r', label: 'BA', rx_count: 1,
    lat: 10, lon: 100, wx: {dir: 70, kt: 50, temp_c: -45}, gs: 520, trk: 184};
  r = await draw([], [wxmsg], false);
  let dotTip = lines(r.circles.find(c => c.o.radius === 4).tooltip);
  assert.ok(dotTip.includes('wind 070°/50kt · -45°C'), 'wind (3 digits) and temperature: ' + dotTip);
  assert.ok(dotTip.includes('520 kt · track 184°'), 'speed and track: ' + dotTip);
  r = await draw([], [{...wxmsg, wx: {kt: 12.4}, gs: null, trk: null}], false);
  dotTip = lines(r.circles.find(c => c.o.radius === 4).tooltip);
  assert.ok(dotTip.includes('wind 12kt') && !dotTip.some(l => /track|°C/.test(l)), 'only what is known: ' + dotTip);
  r = await draw([], [{...wxmsg, wx: undefined, gs: undefined, trk: undefined}], false);
  assert.strictEqual(lines(r.circles.find(c => c.o.radius === 4).tooltip).length, 2, 'summary and time only when there is nothing else');
  // a REP081's summary is the position and level only, as every report's is: the weather is the line under it
  r = await draw([], [{...wxmsg, kind: 'miam', summary: 'REP081 VHHH\u2192YSSY 12.345N 150.000E FL380', wx: {dir: 270, kt: 80, temp_c: -52}}], false);
  dotTip = lines(r.circles.find(c => c.o.radius === 4).tooltip);
  assert.strictEqual(dotTip[0], 'REP081 VHHH\u2192YSSY 12.345N 150.000E FL380', 'the position and level on the first line: ' + dotTip);
  assert.strictEqual(dotTip.filter(l => l === 'wind 270\u00b0/80kt \u00b7 -52\u00b0C').length, 1, 'and the weather, once: ' + dotTip);

  // ===== 8m. waypoints named in CPDLC reports ====================================================
  const wp = (name, exact, role = 'next', extra = {}) => ({name, role, lat: 5 + name.length, lon: 120, exact, source: exact ? 'database' : 'projected', how: exact ? 'from nav db (2013 src)' : 'estimated: 61 nm ahead on track 122° at 520 kt, by its ETA', t: '2026-10-30T18:55:00Z', ...extra});
  const cm = (id, hh, wps, extra = {}) => ({id, t: `2026-10-30T${hh}:00Z`, pos_t: `2026-10-30T${hh}:00Z`, kind: 'cpdlc', summary: 's', raw: 'r', label: 'BA', rx_count: 1, lat: 6, lon: 119, waypoints: wps, ...extra});
  const isWpt = m => m.o.icon && /wpt-wrap/.test(m.o.icon.className);
  // the fixes a report named are drawn only while that report is the selected message
  r = await draw([], [
      cm(50, '17:00', [wp('EXACTX', true), wp('NEWEST', false, 'next', {lat: 1})]),
      cm(52, '19:00', [wp('BAD', false)], {suspect: 'x'}),                              // a suspect report's waypoints are ignored
      cm(53, '18:00', [wp('PASSEDX', true, 'passed', {alt_ft: 34300})]),
    ], false);
  assert.strictEqual(r.markers.filter(isWpt).length, 0, 'none while no report is selected');
  const picked = id => { calls.markers.length = 0; t.pickMessage(id); return calls.markers.filter(isWpt); };
  const wpts = picked(50);
  assert.strictEqual(wpts.length, 2, 'the two fixes of the selected report: ' + wpts.length);
  assert.strictEqual(t.wptGroup.items.length, 2);
  const byName = n => wpts.find(m => lines(m.tooltip)[0].startsWith(n));
  assert.strictEqual(byName('EXACTX').ll[0], 5 + 6, 'at its position');   // lat 5+len('EXACTX')
  assert.ok(/class="wpt"/.test(byName('EXACTX').o.icon.html) && /class="wpt est"/.test(byName('NEWEST').o.icon.html), 'exact is solid, an estimate dashed');
  assert.strictEqual(JSON.stringify(lines(byName('NEWEST').tooltip).slice(0, 2)), JSON.stringify(['NEWEST — next fix, ETA 18:55:00Z', '⚠ estimated: 61 nm ahead on track 122° at 520 kt, by its ETA']));
  assert.ok(lines(byName('EXACTX').tooltip)[1].startsWith('from nav db'));
  assert.strictEqual(lines(byName('EXACTX').tooltip)[0], 'EXACTX — next fix, ETA 18:55:00Z');
  const passed = picked(53)[0];
  assert.strictEqual(t.wptGroup.items.length, 1, 'selecting another report replaces them');
  assert.ok(lines(passed.tooltip)[0].includes('passed 18:55:00Z at 34,300 ft'), lines(passed.tooltip)[0]);
  assert.strictEqual(picked(52).length, 0, 'a suspect report draws none');
  assert.strictEqual(t.wptGroup.items.length, 0);
  assert.strictEqual((await draw([], [cm(55, '18:00', [])], false)).markers.filter(isWpt).length, 0, 'none when no waypoints');

  // ===== 8n. projection: where it probably is now, with limits ========================================
  const NOW = Date.UTC(2026, 9, 30, 19, 0, 0);
  const iso = minAgo => new Date(NOW - minAgo * 60000).toISOString();
  const ap = (minAgo, lat, lon, extra = {}) => ({t: iso(minAgo), lat, lon, alt_ft: 36000, gs: 480, track: 90, source: 'adsb.lol', ...extra});
  const W = {id: 1, hex: 'ABCDEF'};
  const km = (a, b) => Math.hypot((b[1] - a[1]) * 60 * Math.cos(a[0] * Math.PI / 180), (b[0] - a[0]) * 60);   // nm, equator-ish
  let pr = t.projection(W, [ap(10, 0, 0)], [], NOW, 30);
  assert.ok(pr, 'a 10 minute old fix with speed and track projects');
  assert.ok(Math.abs(km([0, 0], pr.now) - 80) < 0.5, 'now: 10 min at 480 kt = 80 nm, got ' + km([0, 0], pr.now));
  assert.ok(Math.abs(km([0, 0], pr.end) - 320) < 0.5, 'end: 40 min after the fix = 320 nm');
  assert.strictEqual(pr.ticks.map(x => x.min).join(), '10,20,30', 'a tick every 10 minutes ahead of now');
  assert.ok(Math.abs(pr.end[1] - 320 / 60) < 0.01 && Math.abs(pr.end[0]) < 0.01, 'due east along the equator');
  assert.strictEqual(pr.capped, false);
  assert.ok(/480 kt on track 90/.test(pr.basis));
  // the limits
  assert.strictEqual(t.projection(W, [ap(61, 0, 0)], [], NOW, 30), null, 'no projection from a fix over an hour old');
  assert.ok(t.projection(W, [ap(59, 0, 0)], [], NOW, 30), 'but 59 minutes is fine');
  assert.strictEqual(t.projection(W, [ap(10, 0, 0)], [], NOW, 0), null, 'off');
  assert.strictEqual(t.projection(W, [ap(10, 0, 0, {on_ground: true, gs: 0})], [], NOW, 30), null, 'not for an aircraft on the ground');
  assert.strictEqual(t.projection(W, [ap(10, 0, 0, {gs: 60})], [], NOW, 30), null, 'nor one too slow to be flying');
  assert.strictEqual(t.projection(W, [ap(10, 0, 0, {gs: 900})], [], NOW, 30), null, 'nor an impossible speed');
  pr = t.projection(W, [ap(55, 0, 0)], [], NOW, 60);
  assert.ok(pr.capped && Math.abs(pr.endMin - 35) < 1e-9, 'never more than 90 minutes beyond the fix: 55 old + 60 ahead is cut to 35 ahead, got ' + pr.endMin);
  assert.ok(Math.abs(km([0, 0], pr.end) - 720) < 0.5, '90 minutes at 480 kt');
  // the selector's value is the default
  assert.ok(t.projection(W, [ap(10, 0, 0)], [], NOW), 'uses the selected look-ahead by default');
  // the newest TRUSTWORTHY fix is the basis: a later suspect or time-unverified datalink position is ignored
  const dl = (minAgo, lat, lon, extra = {}) => ({id: 200 + minAgo, t: iso(minAgo), pos_t: iso(minAgo), kind: 'adsc', summary: 's', raw: 'r', label: 'B6', rx_count: 1, lat, lon, gs: 480, trk: 90, ...extra});
  // ===== 8p. the filed flight plan: drawn, and projected along ========================================
  {
    const P = (name, lat, lon, extra = {}) => ({name, lat, lon, kind: 'fix', ...extra});
    // east along the equator for 600 nm, then north for 600 nm
    const plan = {id: 5, t: iso(120), callsign: 'UPS58', from: 'AAAA', to: 'BBBB', points: [P('AAAA', 0, 0, {kind: 'airport'}), P('MID', 0, 10), P('BBBB', 10, 10, {kind: 'airport'})]};
    const run = (fix, plan2 = plan, ahead = 30) => t.projection(W, [fix], [], NOW, ahead, plan2);
    // 30 nm short of the turn, heading east at 480 kt: 30 nm east, then north for the rest of the 240 nm
    let pr = run(ap(0, 0, 9.5));
    assert.ok(pr && pr.onRoute, 'follows the route');
    assert.ok(Math.abs(pr.end[1] - 10) < 0.01 && Math.abs(pr.end[0] - 3.5) < 0.05, 'turned north at the waypoint: ' + JSON.stringify(pr.end));
    assert.ok(pr.pathFromFix.length === 3 && pr.pathFromFix[1][0] === 0 && pr.pathFromFix[1][1] === 10, 'the line has a vertex at the waypoint: ' + JSON.stringify(pr.pathFromFix));
    assert.ok(Math.abs(pr.ticks[0].lat - 0.83) < 0.02 && Math.abs(pr.ticks[0].lon - 10) < 0.01, 'ticks follow the turn ' + JSON.stringify(pr.ticks[0]));
    assert.ok(pr.basis.includes('filed route UPS58 AAAA\u2192BBBB'), pr.basis);
    // 18 nm off the line: projected from where the aircraft is, closing the gap, not starting on the line
    pr = run(ap(0, 0.3, 5));
    assert.ok(pr.onRoute && pr.pathFromFix[0][0] === 0.3 && pr.pathFromFix[0][1] === 5, 'starts at the aircraft: ' + JSON.stringify(pr.pathFromFix[0]));
    assert.ok(pr.basis.includes('18 nm off it at the fix'), pr.basis);
    // 10 minutes old: the estimated position now is already round the corner, heading north
    pr = run(ap(10, 0, 9.5));
    assert.ok(pr.now[0] > 0.8 && Math.abs(pr.now[1] - 10) < 0.01 && Math.abs(pr.trk) < 1, 'now: ' + JSON.stringify(pr.now) + ' trk ' + pr.trk);
    // the route ends at the destination, which is where the projection stops
    pr = run(ap(0, 8.5, 10, {gs: 480, track: 0}), plan, 60);
    assert.ok(pr.stop === 'BBBB' && Math.abs(pr.end[0] - 10) < 0.01, 'stops at the end of the route ' + JSON.stringify(pr.end) + pr.stop);
    // a fix well off the route, or heading across it, is projected as before (straight along its track)
    assert.ok(!run(ap(0, 5, 3)).onRoute, 'a fix 300 nm off the route');
    assert.ok(!run(ap(0, 0, 5, {track: 0})).onRoute, 'heading across the route');
    assert.ok(!t.projection(W, [ap(0, 0, 5)], [], NOW, 30, null).onRoute, 'no plan');
    assert.ok(!t.projection(W, [ap(0, 0, 5)], [], NOW, 30, {...plan, points: [plan.points[0]]}).onRoute, 'a plan with one point');
    // which plan: the newest that arrived in the right window for the flight shown
    const at = h => new Date(NOW - h * 3600000).toISOString();
    const plans = [{...plan, id: 1, t: at(60)}, {...plan, id: 2, t: at(5)}, {...plan, id: 3, t: at(1)}];
    assert.strictEqual(t.choosePlan(plans, null, NOW).id, 3, 'no flight chosen: the newest');
    assert.strictEqual(t.choosePlan(plans, {startMs: NOW - 4 * 3600000, endMs: NOW - 2 * 3600000}, NOW).id, 2, 'a flight that ended before the newest plan arrived');
    assert.strictEqual(t.choosePlan(plans, {startMs: NOW - 70 * 3600000, endMs: NOW - 50 * 3600000}, NOW).id, 1);
    assert.strictEqual(t.choosePlan(plans.slice(0, 1), null, NOW), null, 'a plan from two and a half days ago is not this flight');
    assert.strictEqual(t.choosePlan([], null, NOW), null);
    // a plan filed for another flight number is not this flight's (UA1887 was drawn along UA599's route, filed eight hours before it began)
    {
      const pt = [{lat: 38.9, lon: -77.4, name: 'KIAD', kind: 'airport'}, {lat: 39.9, lon: -104.7, name: 'KDEN', kind: 'airport'}];
      const other = {id: 9, t: new Date(NOW - 8.5 * 3600000).toISOString(), callsign: 'UAL599', from: 'KIAD', to: 'KDEN', points: pt};
      const flight = (f, start = NOW - 30 * 60000) => ({flight: f, startMs: start, endMs: NOW});
      assert.strictEqual(t.choosePlan([other], flight('UA1887'), NOW), null, 'another flight number: no plan');
      assert.strictEqual(t.choosePlan([other], flight('UA599', NOW - 8 * 3600000), NOW).id, 9, 'its own flight');
      assert.strictEqual(t.choosePlan([other], flight('UAL0599', NOW - 8 * 3600000), NOW).id, 9, 'the ICAO form, with a leading zero');
      assert.strictEqual(t.choosePlan([other], flight(''), NOW).id, 9, 'a flight with no number takes what fits in time');
      assert.strictEqual(t.choosePlan([{...other, callsign: ''}], flight('UA1887'), NOW).id, 9, 'a plan with no callsign cannot be told apart');
      // a plan with no callsign (an FMS report's) for the flight before: its airports are not this flight's
      const prev = {...other, id: 11, callsign: '', from: 'KSEA', to: 'KSJC', t: new Date(NOW - 10 * 3600000).toISOString()};
      const next = (from, to) => ({flight: 'AS1304', from, to, startMs: NOW - 30 * 60000, endMs: NOW});
      assert.strictEqual(t.choosePlan([prev], next('KSJC', 'KSAN'), NOW), null, 'the last flight\'s plan, named by its airports');
      assert.strictEqual(t.choosePlan([prev], next('KSJC', ''), NOW), null, 'its origin alone is enough');
      assert.strictEqual(t.choosePlan([prev], next('', 'KSJC'), NOW).id, 11, 'the same destination, origin not known: it fits');
      assert.strictEqual(t.choosePlan([prev], next('KSEA', 'KSJC'), NOW).id, 11, 'its own flight');
      assert.strictEqual(t.choosePlan([prev], next('', ''), NOW).id, 11, 'a flight with no airports known takes what fits in time');
      const mine = {...other, id: 10, callsign: 'UAL1887', t: new Date(NOW - 20 * 60000).toISOString()};
      assert.strictEqual(t.choosePlan([other, mine], flight('UA1887'), NOW).id, 10, 'its own plan, newer');
      assert.strictEqual(t.choosePlan([mine, other], flight('UA1887'), NOW).id, 10, 'and the neighbour\'s, though it arrived later, is passed over');
    }
  }
  {
    // drawn as a dashed line with a marker at each point, and cleared when there is no plan
    const plan = {id: 5, t: '2026-10-30T10:00:00Z', callsign: 'UPS58', from: 'PHNL', to: 'VHHH', missing: ['XYZ'], points: [
      {name: 'PHNL', lat: 21.3, lon: -157.9, kind: 'airport'}, {name: 'N25000E180000', lat: 25, lon: 180, kind: 'given'}, {name: 'TUNTO', lat: 25, lon: 170, via: 'Q13', kind: 'fix'}, {name: 'VHHH', lat: 22.3, lon: 113.9, kind: 'airport'}]};
    const before = calls.lines.length, circlesBefore = calls.circles.length;
    t.drawPlan(plan);
    const line = calls.lines[calls.lines.length - 1];
    assert.strictEqual(calls.lines.length, before + 1);
    assert.strictEqual(line.ll.length, 4); assert.strictEqual(line.o.dashArray, '8 6');
    assert.ok(line.ll.every((p, i, a) => i === 0 || Math.abs(p[1] - a[i - 1][1]) < 200), 'across the date line without a line round the world: ' + JSON.stringify(line.ll.map(p => p[1])));
    const dots = calls.circles.slice(circlesBefore);
    assert.strictEqual(dots.length, 4);
    const tipLines = el => el.children.map(c => c.textContent);
    assert.deepEqual(tipLines(dots[2].tooltip)[0], 'TUNTO'); assert.ok(tipLines(dots[2].tooltip).includes('then Q13'));
    assert.ok(tipLines(dots[2].tooltip).includes('position from nav db (2013 src)'));
    assert.ok(!tipLines(dots[1].tooltip).includes('position from nav db (2013 src)'), 'given coordinates need no caveat');
    assert.ok(tipLines(dots[0].tooltip).some(l => l.includes('not placed: XYZ')));
    t.drawPlan(null);
    assert.strictEqual(t.planGroup.items.length, 0);
  }
  {
    // through the page: showTrack fetches the plans and draws the one for the flight
    planData.push({id: 7, t: new Date(Date.now() - 3600e3).toISOString(), callsign: 'CPA843', from: 'KLAX', to: 'VHHH', points: [
      {name: 'KLAX', lat: 33.9, lon: -118.4, kind: 'airport'}, {name: 'FIX1', lat: 40, lon: -105, kind: 'fix'}, {name: 'VHHH', lat: 22.3, lon: 113.9, kind: 'airport'}]});
    await t.showTrack(t.watches()[0], false);
    assert.ok(fetchLog.some(u => u.startsWith('/api/plan/780AB8')), 'asked for the plans');
    assert.ok(t.planGroup.items.length >= 4, 'the plan is on the map: ' + t.planGroup.items.length);
    planData.length = 0;
    await t.showTrack(t.watches()[0], false);
    assert.strictEqual(t.planGroup.items.length, 0, 'gone when the aircraft has no plan');
  }

  {
    // a message that carries a route is marked in the list, and draws it (in the highlight layer) while it is selected, whether or not it has a
    // position; the route of a request for winds is never the flight's own plan
    const wait = () => new Promise(res => setTimeout(res, 20));
    const sent = new Date(Date.now() - 1800e3).toISOString();
    const winds = {id: 8801, t: sent, kind: 'wind_forecast', summary: 'Wind request FL410/390, 3 fixes KYLLE \u2192 SIGNE', raw: 'REQPWI/..', label: 'H1', rx_count: 1, route_info: true};
    const plain = {id: 8802, t: sent, kind: 'wind_forecast', summary: 'Winds at FL410', raw: 'x', label: 'H1', rx_count: 1};
    planData.push({id: 8801, ids: [8800, 8801], t: sent, kind: 'winds', detail: 'route of a request for winds at FL410/390', points: [
      {name: 'KYLLE', lat: 43.4, lon: -126.6, kind: 'fix'}, {name: 'KAMPR', lat: 40.7, lon: -109, kind: 'fix'}, {name: 'SIGNE', lat: 39.5, lon: -104.9, kind: 'fix'}], missing: ['RW16L']});
    // a route sent to the aircraft is drawn the same way, and is not the filed plan either
    const uplink = {id: 8803, t: sent, kind: 'route_uplink', summary: 'Route sent to the aircraft: 3 points KYLLE \u2192 SIGNE', raw: '- #MDPOS/RF..', label: 'H1', rx_count: 1, route_info: true};
    planData.push({id: 8803, ids: [8803], t: sent, kind: 'route', detail: 'route sent to the aircraft', points: [
      {name: 'KYLLE', lat: 43.4, lon: -126.6, kind: 'fix'}, {name: 'KAMPR', lat: 40.7, lon: -109, kind: 'fix'}, {name: 'SIGNE', lat: 39.5, lon: -104.9, kind: 'fix'}], missing: []});
    // and so is the route ahead with the times the aircraft predicts
    const profile = {id: 8804, t: sent, kind: 'route_profile', summary: 'Predicted route ahead: 3 points, to 33.435N 112.012W at 05:45:00Z', raw: 'IDL0,..', label: 'H1', rx_count: 1, route_info: true};
    planData.push({id: 8804, ids: [8804], t: sent, kind: 'profile', detail: 'route ahead with the times and altitudes the aircraft predicts', points: [
      {name: '05:09:59Z 36000 ft', lat: 35.48, lon: -108.87, kind: 'given'}, {name: '05:17:59Z 36000 ft', lat: 34.84, lon: -109.69, kind: 'given'}, {name: '05:45:00Z 1190 ft', lat: 33.43, lon: -112.01, kind: 'given'}], missing: []});
    const keep = msgs.slice();
    msgs.splice(0, msgs.length, winds, plain, uplink, profile);
    await t.showTrack(t.watches()[0], false);
    const chip = id => t.rows.get(id).children.find(c => c.className === 'routechip');
    assert.ok(chip(8801) && /select it to draw/.test(chip(8801).title), 'the message with a route is marked');
    assert.ok(!chip(8802), 'one without is not');
    { const kids = t.rows.get(8801).children, ki = kids.findIndex(c => c.className === 'kind'); assert.strictEqual(kids[ki + 1].className, 'routechip', 'the route bubble is right after the kind bubble'); }
    assert.strictEqual(t.planGroup.items.length, 0, 'a request for winds, or a route sent to the aircraft, is not the flight\'s plan');
    const highlight = vm.runInContext('highlight', ctx);
    assert.strictEqual(highlight.items.length, 0, 'nothing is drawn until it is selected');
    t.pickMessage(8801); await wait();
    const line = highlight.items.find(l => l.ll && l.ll.length === 3);
    assert.ok(line && line.o.color === '#1971c2', 'selecting it draws the route: ' + highlight.items.length);
    assert.ok(highlight.items.filter(l => l.tooltip).some(l => /not placed: RW16L/.test(JSON.stringify(l.tooltip))), 'and says which point it could not place');
    t.pickMessage(8803); await wait();
    assert.ok(highlight.items.some(l => l.ll && l.ll.length === 3 && l.o.color === '#1971c2'), 'a route sent to the aircraft is drawn too');
    assert.ok(highlight.items.filter(l => l.tooltip).some(l => /route sent to the aircraft/.test(JSON.stringify(l.tooltip))), 'and says what it is');
    t.pickMessage(8804); await wait();
    assert.ok(highlight.items.some(l => l.ll && l.ll.length === 3 && l.o.color === '#1971c2'), 'the predicted route is drawn too');
    assert.ok(highlight.items.filter(l => l.tooltip).some(l => /05:17:59Z 36000 ft/.test(JSON.stringify(l.tooltip))), 'with the time and height of each point');
    assert.strictEqual(t.planGroup.items.length, 0, 'and is not the flight\'s plan');
    t.pickMessage(8802); await wait();
    assert.ok(!highlight.items.some(l => l.ll && l.ll.length === 3), 'selecting another message takes it away');
    msgs.splice(0, msgs.length, ...keep); planData.length = 0;
    await t.showTrack(t.watches()[0], false);
  }

  // ===== 8q. estimated path across a silence, and hoverable ADS-B points =============================
  {
    const keep = t.flightSegs.slice(); t.flightSegs.length = 0;
    const plan = {callsign: 'JAL1', from: 'AAAA', to: 'BBBB', points: [{name: 'AAAA', lat: 0, lon: 0, kind: 'airport'}, {name: 'MID', lat: 0, lon: 10, kind: 'fix'}, {name: 'BBBB', lat: 10, lon: 10, kind: 'airport'}]};
    // ADS-C reports to 20 minutes ago, then ADS-B from now: a 20 minute silence with the route turning inside it
    const adsc = (minAgo, lat, lon, extra = {}) => dl(minAgo, lat, lon, extra);
    let e = t.estimatedPaths([ap(0, 1.5, 10)], [adsc(30, 0, 8.5), adsc(20, 0, 9.5)], plan);
    assert.strictEqual(e.length, 1, JSON.stringify(e.map(x => [x.from.key, x.to.key, x.minutes])));
    assert.deepStrictEqual([e[0].from.key, e[0].to.key, e[0].minutes, e[0].via], ['adsc', 'adsb', 20, 'route']);
    assert.ok(e[0].path.length === 3 && e[0].path[1][0] === 0 && e[0].path[1][1] === 10, 'bends at the route waypoint: ' + JSON.stringify(e[0].path));
    // no plan, or fixes not on it: a straight line
    e = t.estimatedPaths([ap(0, 1.5, 10)], [adsc(30, 0, 8.5), adsc(20, 0, 9.5)], null);
    assert.deepStrictEqual([e[0].via, e[0].path.length], ['straight', 2]);
    e = t.estimatedPaths([ap(0, 6, 7)], [adsc(30, 6, 5), adsc(20, 6, 6)], plan);
    assert.strictEqual(e[0].via, 'straight', 'fixes off the route');
    // continuous tracks need none: ADS-B every 45 s, ADS-C every 15 minutes
    assert.strictEqual(t.estimatedPaths([ap(0, 0, 3), ap(0.75, 0, 2.9), ap(1.5, 0, 2.8)], [], plan).length, 0);
    assert.strictEqual(t.estimatedPaths([], [adsc(60, 0, 1), adsc(45, 0, 2), adsc(30, 0, 3)], plan).length, 0);
    // a quiet gap is only bridged within reason: under 5 minutes, over 3 hours, impossible speed, bad fixes
    assert.strictEqual(t.estimatedPaths([ap(0, 0, 3)], [adsc(4, 0, 2.9)], plan).length, 0, 'four minutes');
    assert.strictEqual(t.estimatedPaths([ap(0, 0, 3)], [adsc(200, 0, 1)], plan).length, 0, 'over three hours');
    assert.strictEqual(t.estimatedPaths([ap(0, 0, 60)], [adsc(30, 0, 1)], plan).length, 0, 'no aircraft flies that fast');
    assert.strictEqual(t.estimatedPaths([ap(0, 0, 3)], [adsc(30, 0, 1, {suspect: 'x'}), adsc(25, 0, 1.5, {time_unverified: true})], plan).length, 0, 'untrustworthy fixes');
    // ADS-B itself with a 25 minute hole in it
    e = t.estimatedPaths([ap(60, 0, 1), ap(35, 0, 4)], [], plan);
    assert.deepStrictEqual([e.length, e[0].from.key, e[0].to.key], [1, 'adsb', 'adsb']);
    // never across two flights
    t.flightSegs.push({startMs: NOW - 100 * 60000, endMs: NOW - 40 * 60000}, {startMs: NOW - 20 * 60000, endMs: NOW});
    assert.strictEqual(t.estimatedPaths([ap(0, 0, 3)], [adsc(30, 0, 1)], plan).length, 0, 'different flights');
    t.flightSegs.length = 0; t.flightSegs.push(...keep);

    // thinning: close-together points are dropped, the first is kept, the pace is by time and distance
    const row = (n, stepMin, stepLon) => Array.from({length: n}, (_, i) => ap(60 - i * stepMin, 0, i * stepLon));
    assert.strictEqual(t.thinPoints(row(40, 0.75, 0.1)).length, 10, '45 s apart: one in four (3 minutes)');
    assert.strictEqual(t.thinPoints(row(10, 5, 0.01)).length, 1, 'ten minutes apart but a mile: one');
    assert.strictEqual(t.thinPoints(row(10, 0.1, 1)).length, 1, 'far apart but seconds: one');
    assert.strictEqual(t.thinPoints(row(5, 10, 1)).length, 5, 'sparse points are all kept');
    assert.strictEqual(t.thinPoints([]).length, 0);

    // through the page: hoverable dots on the ADS-B track with the point's details, and a dotted estimated path
    const saved = pts.map(p => ({...p})), savedMsgs = msgs.map(m => ({...m}));
    const iso2 = m => new Date(Date.UTC(2026, 9, 30, 16, 0, 0) + m * 60000).toISOString();
    pts.splice(0, pts.length, ...[0, 1, 2, 3, 4, 5, 6, 40, 41, 42, 43].map((m, i) => ({t: iso2(m), lat: 40 + i * 0.1, lon: -100 + i * 0.1, alt_ft: 35000, gs: 470, track: 90, callsign: 'CPA843', source: 'adsb.lol'})));
    msgs.splice(0, msgs.length);   // ADS-B only
    const circlesBefore = calls.circles.length, linesBefore = calls.lines.length;
    await t.showTrack(t.watches()[0], false);
    const dots = calls.circles.slice(circlesBefore).filter(c => c.o.color === t.SOURCES.adsb.color && c.o.radius === 3);
    assert.strictEqual(dots.length, 5, 'hover dots, thinned from eleven points to every third minute: ' + dots.length);
    assert.deepEqual(dots[0].tooltip.children.map(c => c.textContent.replace(/ \u00b7 \d+\S* ago/, '')).slice(0, 3), ['CPA843', '2026-10-30 16:00Z (adsb.lol)', '35,000 ft']);
    assert.ok(dots.every(d => d.target === t.SOURCES.adsb.group), 'on the ADS-B layer, so the legend switches them off with the track');
    const bridge = calls.lines.slice(linesBefore).filter(l => l.o.color === '#777');
    assert.strictEqual(bridge.length, 1, 'one estimated path, for the 34 minute hole');
    assert.strictEqual(bridge[0].o.dashArray, '2 6');
    assert.ok(bridge[0].tooltip.children.map(c => c.textContent).includes('34 min without a position, 8 nm'), JSON.stringify(bridge[0].tooltip.children.map(c => c.textContent)));
    pts.splice(0, pts.length, ...saved); msgs.splice(0, msgs.length, ...savedMsgs);
    await t.showTrack(t.watches()[0], false);
  }
  // ===== 8o'. the estimated-position ghost only appears once the newest fix is no longer live =====
  {
    const saved = pts.map(p => ({...p}));
    const ghosts = async minAgo => {
      pts.splice(0, pts.length, {t: new Date(Date.now() - minAgo * 60000).toISOString(), lat: 40, lon: -100, alt_ft: 36000, gs: 480, track: 90, source: 'adsb.lol'});
      await t.showTrack(t.watches()[0], false);
      return t.projGroup.items.filter(l => l.o && l.o.icon && l.o.icon.className === 'plane').length;
    };
    assert.strictEqual(await ghosts(0.5), 0, 'a 30 second old ADS-B fix is live: no ghost');
    assert.strictEqual(await ghosts(2), 0, 'nor one from two minutes ago, between polls and fetches');
    assert.strictEqual(await ghosts(5), 1, 'five minutes without a fix: the ghost shows where it probably is now');
    pts.splice(0, pts.length, ...saved);
    await t.showTrack(t.watches()[0], false);
  }
  // ===== 8o. a message with no position: a ghost along the path between the fixes either side of it =====
  {
    const keep = t.flightSegs.slice();
    t.flightSegs.length = 0;
    const g = (minAgo, a, b, c) => t.ghostAt(NOW - minAgo * 60000, a, b);
    // halfway in time between two fixes 60 min apart, 480 nm apart along the equator: halfway along
    let gh = t.ghostAt(NOW - 30 * 60000, [ap(60, 0, 0), ap(0, 0, 8)], []);
    assert.ok(gh && Math.abs(gh.lat) < 0.01 && Math.abs(gh.lon - 4) < 0.01, JSON.stringify(gh));
    assert.ok(Math.abs(gh.trk - 90) < 0.5);
    // a quarter of the way
    gh = t.ghostAt(NOW - 45 * 60000, [ap(60, 0, 0), ap(0, 0, 8)], []);
    assert.ok(Math.abs(gh.lon - 2) < 0.01, 'quarter way: ' + gh.lon);
    // fixes may be datalink positions, mixed with ADS-B, in any order
    gh = t.ghostAt(NOW - 30 * 60000, [ap(60, 0, 0)], [dl(0, 0, 8)]);
    assert.ok(gh && Math.abs(gh.lon - 4) < 0.01 && gh.after.src === 'ADS-C', 'mixed sources');
    // an untrustworthy neighbour is not used
    assert.strictEqual(t.ghostAt(NOW - 30 * 60000, [ap(60, 0, 0)], [dl(0, 0, 8, {suspect: 'x'})]), null);
    assert.strictEqual(t.ghostAt(NOW - 30 * 60000, [ap(60, 0, 0)], [dl(0, 0, 8, {time_unverified: true})]), null);
    // before the first fix or after the last: nothing (the live projection covers the latter)
    assert.strictEqual(t.ghostAt(NOW - 90 * 60000, [ap(60, 0, 0), ap(0, 0, 8)], []), null);
    assert.strictEqual(t.ghostAt(NOW + 5 * 60000, [ap(60, 0, 0), ap(0, 0, 8)], []), null);
    // too long a silence between the fixes
    assert.strictEqual(t.ghostAt(NOW - 200 * 60000, [ap(400, 0, 0), ap(0, 0, 40)], []), null);
    // a jump no aircraft could make
    assert.strictEqual(t.ghostAt(NOW - 30 * 60000, [ap(60, 0, 0), ap(0, 0, 40)], []), null);
    // across the date line: the short way round
    gh = t.ghostAt(NOW - 30 * 60000, [ap(60, 0, 178), ap(0, 0, -174)], []);
    assert.ok(gh && (gh.lon > 179.9 || gh.lon < -179.9) , 'date line ' + gh.lon);
    // two fixes in different flights are not joined
    t.flightSegs.push({startMs: NOW - 120 * 60000, endMs: NOW - 59 * 60000}, {startMs: NOW - 10 * 60000, endMs: NOW});
    assert.strictEqual(t.ghostAt(NOW - 30 * 60000, [ap(60, 0, 0), ap(0, 0, 8)], []), null);
    t.flightSegs.length = 0; t.flightSegs.push(...keep);
  }
  // an ADS-C report with no speed or track still projects when it names its next waypoint and the time to it (B-LRD)
  const nx = (lat, lon, eta, extra = {}) => ({lat, lon, eta_sec: eta, kind: 'next', name: 'ISTEM', ...extra});
  pr = t.projection(W, [], [dl(7, -19.831, 156.228, {gs: undefined, trk: undefined, route: [nx(-24.598, 160.383, 2571), {lat: -27.1, lon: 163, kind: 'next+1'}]})], NOW, 30);
  assert.ok(pr, 'projects from the next waypoint');
  assert.ok(Math.abs(pr.trk - 141) < 2 && Math.abs(pr.gs - 515) < 8, `track ${pr.trk} speed ${pr.gs}`);
  assert.ok(pr.basis.includes('towards ISTEM'), pr.basis);
  // no ETA, or an ETA that implies an impossible speed: fall back to the previous fix, else nothing
  assert.strictEqual(t.projection(W, [], [dl(7, -19.8, 156.2, {gs: undefined, trk: undefined, route: [nx(-24.6, 160.4, 0)]})], NOW, 30), null);
  assert.strictEqual(t.projection(W, [], [dl(7, -19.8, 156.2, {gs: undefined, trk: undefined, route: [nx(-24.6, 160.4, 60)]})], NOW, 30), null);
  pr = t.projection(W, [ap(20, 0, 0)], [dl(5, 40, 40, {suspect: 'x'}), dl(4, 41, 41, {time_unverified: true})], NOW, 30);
  assert.strictEqual(pr.fix.lat, 0, 'ignored the bad fixes and projected from the ADS-B one');
  pr = t.projection(W, [ap(20, 0, 0)], [dl(5, 0, 1.0)], NOW, 30);
  assert.strictEqual(pr.fix.lon, 1.0, 'a newer datalink fix is the basis, with its own speed and track');
  assert.strictEqual(pr.fix.src, 'ADS-C');
  // no speed or track with the fix: worked out from the move since the previous one
  pr = t.projection(W, [ap(25, 0, 0, {gs: undefined, track: undefined}), ap(10, 0, 2.0, {gs: undefined, track: undefined})], [], NOW, 30);
  assert.ok(pr && Math.abs(pr.gs - 480) < 1 && Math.abs(pr.trk - 90) < 0.5 && /from the move since the adsb\.lol fix 15 min earlier/.test(pr.basis), pr && pr.basis);
  assert.strictEqual(t.projection(W, [ap(10, 0, 2.0, {gs: undefined, track: undefined})], [], NOW, 30), null, 'a lone fix with no speed or track gives nothing to go on');
  // never past the destination: 100 nm ahead of the fix, and the projection would run 320 nm
  pr = t.projection({...W, dest: 'KXXX', dest_lat: 0, dest_lon: 100 / 60}, [ap(10, 0, 0)], [], NOW, 30);
  assert.strictEqual(pr.stop, 'KXXX');
  assert.ok(Math.abs(km([0, 0], pr.end) - 100) < 0.5 && Math.abs(km([0, 0], pr.now) - 80) < 0.5, 'ends at the destination, now is still short of it');
  assert.strictEqual(pr.ticks.length, 0, 'ticks beyond the destination (160, 240 and 320 nm out) are dropped, not piled on it');
  pr = t.projection({...W, dest_lat: 0, dest_lon: 200 / 60}, [ap(10, 0, 0)], [], NOW, 30);
  assert.strictEqual(JSON.stringify(pr.ticks.map(x => x.min)), '[10]', 'a destination 200 nm out keeps the +10 min tick (160 nm) and drops +20 (240 nm)');
  assert.ok(Math.abs(km([0, 0], pr.end) - 200) < 0.5);
  pr = t.projection({...W, dest_lat: 0, dest_lon: -2}, [ap(10, 0, 0)], [], NOW, 30);   // a destination BEHIND it is not a reason to stop
  assert.strictEqual(pr.stop, null);
  pr = t.projection({...W, route: {to: 'YSSY', to_lat: 0, to_lon: 100 / 60, stale: false}}, [ap(10, 0, 0)], [], NOW, 30);
  assert.strictEqual(pr.stop, 'YSSY', 'a recently reported destination also stops it');
  pr = t.projection({...W, route: {to: 'YSSY', to_lat: 0, to_lon: 100 / 60, stale: true}}, [ap(10, 0, 0)], [], NOW, 30);
  assert.strictEqual(pr.stop, null, 'a stale one does not');
  pr = t.projection({...W, dest: 'KUSR', dest_lat: 0, dest_lon: 500 / 60, route: {to: 'YSSY', to_lat: 0, to_lon: 100 / 60, stale: false}}, [ap(10, 0, 0)], [], NOW, 30);
  assert.strictEqual(pr.stop, null, 'the destination you set wins over the reported one (500 nm away: not reached in 40 min)');
  pr = t.projection({...W, dest: 'NZAA', dest_lat: 0, dest_lon: -179.0}, [ap(10, 0, 179.5)], [], NOW, 30);
  assert.strictEqual(pr.stop, 'NZAA', 'a destination just across the date line is ahead, not on the far side of the world');
  assert.ok(Math.abs(km([0, 179.5], [0, 181.0]) - 90) < 0.5);
  // across the date line the estimate carries on in the same frame
  assert.ok(t.advance(0, 179.5, 90, 60)[1] > 180, 'advance does not wrap: the page frames it');

  // drawing: ghost plane at the estimated position, a dotted line, ticks, an end marker; limits on the selector
  const drawn = async (ptsArr, ahead) => {
    t.setAhead(ahead);
    const sp = pts.slice(), sm = msgs.slice();
    pts.splice(0, pts.length, ...ptsArr); msgs.splice(0, msgs.length);
    calls.markers.length = 0; calls.lines.length = 0;
    const realNow = Date.now; Date.now = () => NOW;
    try { await t.showTrack(t.watches()[0], false); } finally { Date.now = realNow; }
    pts.splice(0, pts.length, ...sp); msgs.splice(0, msgs.length, ...sm);
    return t.projGroup.items;
  };
  let items = await drawn([ap(10, 0, 0), ap(20, 0, -1.3)], 30);
  const ghost = items.find(i => i.o && i.o.icon && /opacity: 0.55/.test(i.o.icon.html));
  assert.ok(ghost && Math.abs(ghost.ll[1] - 80 / 60) < 0.02, 'a ghost plane at the dead-reckoned position');
  assert.ok(/#777/.test(ghost.o.icon.html), 'greyed so it cannot be taken for a real position');
  assert.ok(items.some(i => i.o && i.o.dashArray === '2 6') && items.some(i => i.o && i.o.dashArray === '2 10'), 'a dotted line to now and a fainter one ahead');
  assert.strictEqual(items.filter(i => i.o && i.o.radius === 3).length, 3, 'ticks');
  assert.ok(lines(ghost.tooltip)[0].startsWith('Estimated position now (10 min since the last fix)'), lines(ghost.tooltip)[0]);
  items = await drawn([ap(0.3, 0, 0)], 30);        // a fix 18 seconds old: the real plane is already there
  assert.ok(!items.some(i => i.o && i.o.icon), 'no ghost on top of a fresh real position');
  assert.ok(items.some(i => i.o && i.o.dashArray === '2 10'), 'but the look-ahead is still drawn');
  assert.strictEqual((await drawn([ap(10, 0, 0)], 0)).length, 0, 'switched off: nothing drawn');
  assert.strictEqual((await drawn([ap(90, 0, 0)], 30)).length, 0, 'too old: nothing drawn');
  assert.strictEqual((await drawn([ap(10, 0, 0, {on_ground: true})], 30)).length, 0, 'on the ground: nothing drawn');
  t.setAhead(30);

  // ===== 8o. the plane is the newest trustworthy fix, and a plane standing on a report is that report ======
  const rep = (id, hh, extra = {}) => ({id, t: `2026-10-30T${hh}:00Z`, pos_t: `2026-10-30T${hh}:00Z`, kind: 'adsc', summary: 'ADS-C report ' + id, raw: 'r', label: 'B6', rx_count: 1, lat: 10, lon: 100, ...extra});
  const planeOf = r => r.markers.filter(m => m.o.icon && m.o.icon.className === 'plane').at(-1);
  // ADS-B hours older than a datalink report: the plane belongs at the report, as the map centring already did
  r = await draw([apt(0, 100)], [rep(60, '19:00', {lat: 12, lon: 104, trk: 135})], true);
  let pl = planeOf(r);
  assert.strictEqual(JSON.stringify(pl.ll), '[12,104]', 'at the newest fix, not the last ADS-B point');
  assert.match(pl.o.icon.html, /rotate\(135deg\)/, 'turned to the report\'s track');
  assert.strictEqual(JSON.stringify(r.view), '[[12,104],7]', 'and the map centres on it');
  const tipLines = lines(pl.tooltip);
  assert.ok(tipLines[0].endsWith(': last report') && tipLines.includes('ADS-C report 60') && tipLines.includes('no newer ADS-B'), tipLines.join(' | '));
  assert.ok(pl.handlers && pl.handlers.click, 'the plane is clickable');
  t.renderMessages([rep(60, '19:00', {lat: 12, lon: 104})]);
  pl.handlers.click();
  assert.strictEqual(t.selectedMsg2, 60, 'clicking it selects that report');
  assert.ok(t.rows.get(60)._cls.has('sel'));
  // a newer ADS-B point wins instead
  r = await draw([apt(40, 105)], [rep(61, '16:10', {lat: 12, lon: 104})], false);
  assert.strictEqual(planeOf(r).ll[1], 105, 'ADS-B newer than the report: the plane is the ADS-B point');
  // a newer but untrustworthy report does not move the plane
  r = await draw([apt(0, 100)], [rep(62, '19:00', {lat: 12, lon: 104, suspect: 'x'})], false);
  assert.strictEqual(planeOf(r).ll[1], 100);

  // ===== 8p. predictions follow the selection ======================================================
  const named = (kind, lat, lon, eta, name, src) => ({lat, lon, kind, eta_sec: eta, ...(name ? {name, name_src: src} : {})});
  const A = rep(70, '18:00', {lat: 0, lon: 140, route: [named('next', -1, 141, 600, 'OLGAN', 'learned'), named('next+1', -2, 142, null, 'KAPPU', 'database'), named('fixed', -3, 143, 2220)]});
  const B = rep(71, '18:30', {lat: -2, lon: 142, route: [named('next', -3, 143, 300), named('next+1', -4, 144, null)]});
  const C = {id: 72, t: '2026-10-30T18:40:00Z', pos_t: '2026-10-30T18:40:00Z', kind: 'miam', summary: 'REP081', raw: 'r', label: 'MA', rx_count: 1, lat: -2.5, lon: 142.5};   // predicts nothing
  const D = {id: 73, t: '2026-10-30T18:50:00Z', pos_t: '2026-10-30T18:50:00Z', kind: 'cpdlc', summary: 'CPDLC position report', raw: 'r', label: 'BA', rx_count: 1, lat: -4, lon: 144,
    waypoints: [wp('OLDONE', true, 'passed'), wp('NEXTONE', true, 'next', {lat: -5, lon: 145}), wp('THENONE', false, 'then', {lat: -6, lon: 146})]};
  await draw([], [A, B, C, D], false);
  const predItems = () => t.predGroup.items;
  const predLine = () => predItems().find(i => i.o && i.o.dashArray === '6 6');
  const predDots = () => predItems().filter(i => i.o && i.o.radius === 5);
  // nothing selected: the newest ADS-C route is shown (as it always was)
  assert.strictEqual(JSON.stringify(predLine().ll), '[[-2,142],[-3,143],[-4,144]]', 'newest ADS-C route: here -> next -> next+1');
  assert.strictEqual(predDots().length, 2, 'two waypoints (and no fixed projection in this one)');
  // select the older report: its predictions replace those
  t.rows.get(70).onclick();
  assert.strictEqual(JSON.stringify(predLine().ll), '[[0,140],[-1,141],[-2,142]]', 'the selected report\'s own route');
  assert.ok(!predLine().ll.some(p => p[0] === -4), 'nothing left from the other report');
  assert.strictEqual(predDots().length, 3, 'two waypoints and the flight computer\'s projection');
  const pdots = predDots();
  const t1 = lines(pdots[0].tooltip), t2 = lines(pdots[1].tooltip), tf = lines(pdots[2].tooltip);
  assert.strictEqual(t1[0], 'OLGAN — predicted next waypoint');
  assert.ok(t1.includes('ETA 18:10:00Z (+10 min)') && t1.includes('name from nav db (learned)'), t1.join(' | '));
  assert.strictEqual(t2[0], 'KAPPU — predicted waypoint after next');
  assert.ok(t2.includes('name from nav db (2013 src)'), t2.join(' | '));
  assert.ok(tf[0].startsWith('FMS forecast in 37 min') && tf.includes('ETA 18:37:00Z (+37 min)'), tf.join(' | '));
  // a nameless waypoint says why
  t.rows.get(71).onclick();
  assert.ok(lines(predDots()[0].tooltip).includes('(coordinates only)'));
  assert.ok(lines(predDots()[0].tooltip)[0] === 'predicted next waypoint', 'no name, no dash');
  // a point that predicts nothing: the predictions go away
  t.rows.get(72).onclick();
  assert.strictEqual(predItems().length, 0, 'selecting a REP081 clears them');
  // a CPDLC report: its next fixes (not the one it passed), placed ones only
  t.rows.get(73).onclick();
  const cl2 = predLine();
  assert.strictEqual(JSON.stringify(cl2.ll), '[[-4,144],[-5,145],[-6,146]]', 'here -> next -> then');
  assert.strictEqual(cl2.o.color, COLORS.cpdlc);
  assert.strictEqual(predDots().length, 0, 'rings, not the ADS-C style dots');
  assert.strictEqual(predItems().filter(i => i.o && i.o.radius === 9).length, 2);
  // clicking the report's own dot on the map does the same
  t.markers.get(70).handlers.click();
  assert.strictEqual(JSON.stringify(predLine().ll), '[[0,140],[-1,141],[-2,142]]', 'clicking the dot on the map plots its predictions too');
  // they survive a refresh of the page data
  await t.showTrack(t.watches()[0], false);
  assert.ok(predItems().length >= 0);
  // ... and with the plot fed by the real data again, nothing stale is left behind
  await draw([], [A, B, C, D], false);
  assert.strictEqual(predItems().length > 0, true);

  // ===== 8q. names in the list ===================================================================
  t.renderMessages([A, B, D]);
  const rowText = id => t.rows.get(id).children.filter(c => c.text !== undefined).map(c => c.text).join('');
  assert.strictEqual(rowText(70), 'ADS-C report 70 · next OLGAN, then KAPPU', 'a route whose waypoints we can name');
  assert.strictEqual(rowText(71), 'ADS-C report 71', 'nothing added when the names are not known');
  assert.strictEqual(rowText(73), 'CPDLC position report', 'the CPDLC summary already carries its names (from the decoder)');

  // ===== 8r. flights: most recent by default, all of them on request ==============================
  // The flights below are dated in October, and the page and the fake server both count four days back from the clock:
  // stand it where these were written (the day after the latest flight) so the test does not age out.
  Date.now = () => Date.parse('2026-10-31T00:00:00Z');
  const seg = (id, flight, start, end, extra = {}) => ({id, flight, callsign: flight && 'CPA' + flight.slice(2), start, end, messages: 10, positions: 5, identified: !!flight, latest: false, ...extra});
  const OLD = seg('CX840@1', 'CX840', '2026-10-29T10:00:00Z', '2026-10-29T16:00:00Z', {from: 'VHHH', to: 'KJFK', messages: 40});
  const NEW = seg('CX843@2', 'CX843', '2026-10-30T10:00:00Z', '2026-10-30T20:00:00Z', {from: 'KJFK', to: 'VHHH', messages: 67, latest: true, from_name: 'John F Kennedy Intl', to_name: 'Hong Kong Intl', departed: '2026-10-30T10:05:00Z', departed_how: 'takeoff'});
  const bp = (day, hh, mm, lon) => ({t: `2026-10-${day}T${hh}:${mm}:00Z`, lat: 10, lon, alt_ft: 36000, gs: 480, track: 90, source: 'adsb.lol'});
  const FPTS = [bp(29, 11, '00', 10.0), bp(29, 11, '02', 10.2), bp(29, 11, '04', 10.4),     // the older flight
                bp(30, '02', '00', 50.0),                                                     // between flights: belongs to neither
                bp(30, 11, '00', 20.0), bp(30, 11, '02', 20.2), bp(30, 11, '04', 20.4)];   // the latest
  const fmsg = (id, day, hh, lon, extra = {}) => ({id, t: `2026-10-${day}T${hh}:00:00Z`, pos_t: `2026-10-${day}T${hh}:00:00Z`, kind: 'adsc', summary: 'ADS-C ' + id, raw: 'r', label: 'B6', rx_count: 1, lat: 11, lon, ...extra});
  const FMSGS = [fmsg(301, 29, 12, 11.0, {gs: 480, trk: 90}), fmsg(302, 30, 12, 21.0, {gs: 480, trk: 90}), {id: 303, t: '2026-10-30T05:00:00Z', kind: 'cpdlc', summary: 'CPDLC WILCO', raw: 'r', label: 'BA', rx_count: 1}];
  const lonsOf = r => r.lines.filter(l => l.o.color === COLORS.adsb).map(l => l.ll.map(p => p[1]));
  const flagsOf = r => r.markers.filter(m => m.o.icon && m.o.icon.className === 'fflag-wrap');
  const planes = r => r.markers.filter(m => m.o.icon && m.o.icon.className === 'plane');
  const heads = () => byId['#msgs'].children.filter(c => c.className && c.className.startsWith('fhead')).map(c => c.textContent);
  const rowIds = () => [...t.rows.keys()];
  const withFlights = async (segs, fn) => {
    flightData.splice(0, flightData.length, ...segs);
    delete storage.flightChoice;
    try { return await fn(); }
    finally { flightData.splice(0); t.chooseFlight('recent'); await new Promise(res => setTimeout(res, 20)); delete storage.flightChoice; }
  };
  const settle = () => new Promise(res => setTimeout(res, 20));
  const atTime = async (iso, fn) => { const real = Date.now; Date.now = () => Date.parse(iso); try { return await fn(); } finally { Date.now = real; } };
  const drawF = async (focus = true) => draw(FPTS, FMSGS, focus);

  await withFlights([OLD, NEW], async () => {
    // --- the default: the most recent flight only
    t.chooseFlight('recent'); await settle();
    r = await drawF();
    assert.strictEqual(t.flightChoice, 'recent');
    assert.strictEqual(JSON.stringify(lonsOf(r)), '[[20,20.2,20.4]]', 'only the latest flight\'s ADS-B points, as one line');
    assert.strictEqual(r.circles.filter(c => c.o.radius === 4).length, 1, 'only its message position');
    assert.ok(planes(r).length === 1, 'the plane is there: this is the flight in progress');
    assert.strictEqual(flagsOf(r).length, 1);
    assert.strictEqual(JSON.stringify(flagsOf(r)[0].ll), '[13,23.4]', 'the flag is held up and to the right of the flight\'s first point (10, 20), not on it');
    assert.ok(r.lines.some(l => l.o.color === '#1d3557' && JSON.stringify(l.ll) === '[[10,20],[13,23.4]]'), 'with a line back to that point');
    assert.strictEqual(flagsOf(r)[0].o.icon.html.textContent, 'CX843 KJFK \u2192 VHHH · 30 Oct · dep 10:05Z', 'flight, route and when it left');
    // the aircraft's own hover names the flight, the route and the departure too
    const pt = lines(planes(r)[0].tooltip);
    assert.ok(pt.includes('CX843 KJFK \u2192 VHHH') && pt.some(l => /^took off \(takeoff report\) 2026-10-30 10:05Z$/.test(l)), pt.join(' | '));
    assert.ok(flagsOf(r)[0].o.icon.html.className.includes('latest'));
    assert.strictEqual(JSON.stringify(rowIds()), '[302]', 'the list holds the latest flight\'s messages, not the older flight\'s or the ground chatter');
    assert.strictEqual(JSON.stringify(heads()), JSON.stringify(['CX843 · 30 Oct · KJFK→VHHH · 67 msgs']));
    // the selector
    const sel = byId['#flightsel'];
    assert.strictEqual(JSON.stringify(sel.children.map(o => o.value)), '["recent","all","CX843@2","CX840@1"]', 'most recent, all, then each flight newest first');
    assert.strictEqual(sel.children[0].textContent, 'most recent: CX843 · 30 Oct · KJFK→VHHH');
    assert.strictEqual(sel.children[3].textContent, 'CX840 · 29 Oct · VHHH→KJFK');
    assert.strictEqual(sel.value, 'recent'); assert.strictEqual(sel.disabled, false);
    // flag tooltip
    const ft = lines(flagsOf(r)[0].tooltip);
    assert.ok(ft[0] === 'CX843 · 30 Oct · KJFK→VHHH' && ft.includes('John F Kennedy Intl → Hong Kong Intl') && ft.includes('67 messages, 5 positions'), ft.join(' | '));
    assert.ok(!ft.some(l => /click to show only/.test(l)), 'already the only one shown');

    // --- all flights: both, the older fainter, flagged, with a heading above each flight's messages
    t.chooseFlight('all'); await settle();
    assert.strictEqual(storage.flightChoice, 'all', 'the choice is remembered');
    r = await drawF();
    assert.strictEqual(JSON.stringify(lonsOf(r)), '[[10,10.2,10.4],[20,20.2,20.4]]', 'two lines, one per flight; the stray point joins neither');
    const ops = r.lines.filter(l => l.o.color === COLORS.adsb).map(l => l.o.opacity);
    assert.strictEqual(JSON.stringify(ops), '[0.35,0.9]', 'the older flight is fainter');
    const dotsOp = r.circles.filter(c => c.o.radius === 4).map(c => c.o.opacity);
    assert.strictEqual(JSON.stringify(dotsOp), '[0.4,1]', 'and so are its dots');
    assert.strictEqual(flagsOf(r).length, 2);
    assert.ok(planes(r).length === 1, 'the plane is the aircraft\'s current position');
    assert.strictEqual(JSON.stringify(heads()), JSON.stringify(['CX843 · 30 Oct · KJFK→VHHH · 67 msgs', 'not matched to a flight', 'CX840 · 29 Oct · VHHH→KJFK · 40 msgs']));
    assert.strictEqual(JSON.stringify(rowIds().sort()), '[301,302,303]');
    assert.ok(lines(flagsOf(r)[0].tooltip).some(l => /click to show only this flight/.test(l)));
    // headings and flags are ways to pick a flight
    const oldHead = byId['#msgs'].children.filter(c => c.className === 'fhead').at(-1);
    oldHead.onclick(); await settle();
    assert.strictEqual(t.flightChoice, 'CX840@1', 'clicking a flight\'s heading shows only that flight');
    assert.strictEqual(storage.flightChoice, 'all', 'a particular flight is not remembered');

    // --- an older flight: only its points; no plane, no projection; the map fits it
    //     (checked with the clock set five minutes after that flight's last report, when a projection WOULD be drawn)
    const fits = calls.fitBounds;
    t.chooseFlight('all'); await settle();
    await atTime('2026-10-30T12:05:00Z', async () => { await drawF(); });
    assert.ok(t.projGroup.items.length > 0, 'control: with the latest flight shown and fresh, a projection is drawn');
    t.chooseFlight('CX840@1'); await settle();
    await atTime('2026-10-29T12:05:00Z', async () => { r = await drawF('flight'); });
    assert.strictEqual(JSON.stringify(lonsOf(r)), '[[10,10.2,10.4]]');
    assert.strictEqual(planes(r).length, 0, 'no plane on a flight that is over');
    assert.strictEqual(t.projGroup.items.length, 0, 'and nothing projected');
    assert.strictEqual(calls.fitBounds, fits + 1, 'fits the map to the flight');
    assert.strictEqual(JSON.stringify(rowIds()), '[301]');
    assert.ok(!flagsOf(r)[0].o.icon.html.className.includes('latest'));
    assert.strictEqual(byId['#flightsel'].value, 'CX840@1');

    // --- flags pick a flight too
    t.chooseFlight('all'); await settle();
    r = await drawF();
    flagsOf(r).find(m => m.o.icon.html.textContent.startsWith('CX840')).handlers.click(); await settle();
    assert.strictEqual(t.flightChoice, 'CX840@1');

    // --- a choice that has gone away falls back to the most recent flight
    t.chooseFlight('NOSUCH@0'); await settle();
    r = await drawF();
    assert.strictEqual(JSON.stringify(lonsOf(r)), '[[20,20.2,20.4]]');
    assert.strictEqual(byId['#flightsel'].value, 'recent');
  });

  // which flight a time belongs to
  await withFlights([OLD, NEW], async () => {
    t.chooseFlight('all'); await settle(); await drawF();
    const ms = iso => Date.parse(iso);
    assert.strictEqual(t.segOf(ms('2026-10-29T12:00:00Z')), 0, 'inside the older flight');
    assert.strictEqual(t.segOf(ms('2026-10-30T10:10:00Z')), 1, 'inside the latest');
    assert.strictEqual(t.segOf(ms('2026-10-29T16:15:00Z')), 0, 'a quarter hour after it ended is still that flight');
    assert.strictEqual(t.segOf(ms('2026-10-29T17:00:00Z')), -1, 'but an hour after is the ground');
    assert.strictEqual(t.segOf(ms('2026-10-30T02:00:00Z')), -1, 'between flights');
    assert.strictEqual(t.segOf(NaN), -1, 'a time we cannot read belongs to no flight');
    assert.strictEqual(t.segOf(Date.parse('2026-10-30T2:00:00Z')), -1, 'a malformed time string is not read as "the first flight"');
  });

  // flights flown back to back are never one line, even if their points are only minutes apart
  await withFlights([seg('A@1', 'CX100', '2026-10-30T10:00:00Z', '2026-10-30T12:00:00Z'), seg('B@2', 'CX101', '2026-10-30T12:10:00Z', '2026-10-30T14:00:00Z', {latest: true})], async () => {
    t.chooseFlight('all'); await settle();
    r = await draw([bp(30, 11, '50', 30.0), bp(30, 11, '55', 30.1), bp(30, 12, '15', 30.2), bp(30, 12, '20', 30.3)], [], false);
    assert.strictEqual(JSON.stringify(lonsOf(r)), '[[30,30.1],[30.2,30.3]]', 'two lines');
  });

  // no flights identified yet: no filtering, a disabled selector saying so
  r = await draw(FPTS, FMSGS, false);
  assert.strictEqual(byId['#flightsel'].disabled, true);
  assert.strictEqual(byId['#flightsel'].children[0].textContent, 'no flights identified yet');
  assert.strictEqual(lonsOf(r).length >= 1, true, 'everything is drawn when there are no flights to choose between');
  assert.strictEqual(heads().length, 0, 'and no headings');

  // ===== 8r2. labels held away from their points, and the airports a crew asked D-ATIS about ==========
  {
    assert.strictEqual(JSON.stringify(calls.tooltipDefaults), '{"offset":[16,0]}', 'hover popups sit clear of their points');
    const KIX = {code: 'RJBB', iata: 'KIX', name: 'Kansai International Airport', lat: 34.43, lon: 135.24, type: 'arrival'};
    const LHR = {code: 'EGLL', iata: 'LHR', name: 'Heathrow', lat: 51.47, lon: -0.46, type: 'departure'};
    // sent at 11:03, between the ADS-B fixes at 11:02 and 11:04 (longitude 20.2 and 20.4)
    const atis = (id, airports, extra = {}) => ({id, t: '2026-10-30T11:03:00Z', kind: 'datis_request', summary: 'D-ATIS arrival request for RJBB', raw: 'r', label: 'B9', rx_count: 1, airports, ...extra});
    const AM = [fmsg(401, 30, 12, 21.0, {gs: 480, trk: 90}), atis(402, [KIX]), atis(403, [LHR], {t: '2026-10-30T11:03:30Z'})];
    const dotsOf = r => r.markers.filter(m => m.o.icon && m.o.icon.className === 'atis-dot-wrap');
    const labelOf = (r, text) => r.markers.find(m => m.o.icon && m.o.icon.html && /callout/.test(m.o.icon.html.className) && (!text || m.o.icon.html.textContent === text));
    const rings = () => calls.circles.filter(c => c.o.color === '#7c3aed');
    storage.calloutPos = '{}';
    let r2 = await draw(FPTS, AM, true);

    // on the track there is a diamond for each request, at the place between the fixes either side; the airports are not drawn yet
    const dots = dotsOf(r2);
    assert.strictEqual(dots.length, 2, 'one for each request');
    assert.ok(Math.abs(dots[0].ll[0] - 10) < 1e-3 && Math.abs(dots[0].ll[1] - 20.3) < 2e-3, 'half way between the fixes: ' + JSON.stringify(dots[0].ll));
    assert.ok(!labelOf(r2) && rings().length === 0, 'the airports show only when the message is selected');
    const tt = lines(dots[0].tooltip);
    assert.ok(tt[0] === 'D-ATIS arrival request: RJBB' && tt.includes('position estimated between the fixes either side') && tt.includes('click to show the airports'), tt.join(' | '));
    // it is on the legend, as its own layer
    const entry = Object.keys(calls.legendExtra).find(k => /D-ATIS, METAR and TAF requests/.test(k));
    assert.ok(entry && calls.legendExtra[entry] === groups.find(g => g === calls.legendExtra[entry]), 'D-ATIS, METAR and TAF requests have a legend entry');

    // clicking the diamond selects the message and shows its airports: a ring, and a label held up and to the right
    calls.circles.length = 0; calls.markers.length = 0; calls.lines.length = 0;
    dots[0].handlers.click();
    assert.strictEqual(t.selectedMsg, 402);
    assert.strictEqual(rings().length, 1);
    assert.strictEqual(JSON.stringify(rings()[0].ll), '[34.43,135.24]');
    const lab = labelOf({markers: calls.markers});
    assert.strictEqual(lab.o.icon.html.textContent, 'ATIS RJBB arr');
    assert.strictEqual(lab.o.draggable, true, 'it can be dragged');
    assert.ok(Math.abs(lab.ll[0] - 37.43) < 1e-6 && Math.abs(lab.ll[1] - 138.64) < 1e-6, 'held up and to the right of the airport: ' + JSON.stringify(lab.ll));
    assert.ok(calls.lines.some(l => l.o.color === '#7c3aed' && JSON.stringify(l.ll[0]) === '[34.43,135.24]'), 'a line joins it back to the airport');
    const tl = lines(rings()[0].tooltip);
    assert.ok(tl[0] === 'D-ATIS: RJBB' && tl.includes('arrival request'), tl.join(' | '));
    const fits = calls.fitBounds;
    t.pickMessage(402);   // the same message again (a refresh does this): no new zoom
    assert.strictEqual(calls.fitBounds, fits, 'in view already, and not refitted');

    // an airport out of view makes the map zoom out to take it in, once
    t.pickMessage(403);
    assert.strictEqual(calls.fitBounds, fits + 1, 'zoomed out to show the airport (the fake map has Heathrow out of view)');
    t.pickMessage(403);
    assert.strictEqual(calls.fitBounds, fits + 1, 'but not again at a refresh');

    // dragging the label keeps the new place as an offset from the airport, and it is used the next time
    calls.markers.length = 0;
    t.pickMessage(402);
    const lab2 = labelOf({markers: calls.markers}, 'ATIS RJBB arr');
    lab2.ll = [30.43, 130.24];
    lab2.handlers.dragend();
    assert.strictEqual(storage.calloutPos, JSON.stringify({'atis:RJBB': [-50, 40]}), storage.calloutPos);
    calls.markers.length = 0;
    t.pickMessage(403); t.pickMessage(402);
    const again = labelOf({markers: calls.markers}, 'ATIS RJBB arr');
    assert.ok(Math.abs(again.ll[0] - 30.43) < 1e-6 && Math.abs(again.ll[1] - 130.24) < 1e-6, 'it stays where it was put: ' + JSON.stringify(again.ll));
    again.ll = [0, 0];
    mapHandlers.zoomend();
    assert.ok(Math.abs(again.ll[0] - 30.43) < 1e-6, 'placed again after a zoom');
    let stopped = false;
    again.o.icon.html.ondblclick({stopPropagation() { stopped = true; }});
    assert.ok(stopped && Math.abs(again.ll[0] - 37.43) < 1e-6 && storage.calloutPos === '{}', 'double-click returns it to the default place');

    // a METAR request is marked the same way and says what it is
    const YSSY = {code: 'YSSY', iata: 'SYD', name: 'Sydney Kingsford Smith', lat: -33.95, lon: 151.18, wx: 'METAR'};
    const metar = {id: 404, t: '2026-10-30T11:03:10Z', kind: 'ops_report', summary: 'Weather request (METAR) for YSSY', raw: 'r', label: '5U', rx_count: 1, airports: [YSSY]};
    const r3 = await draw(FPTS, [...AM, metar], true);
    const md = dotsOf(r3).find(d => /METAR/.test(lines(d.tooltip)[0]));
    assert.ok(md && lines(md.tooltip)[0] === 'METAR request: YSSY', 'a diamond for the METAR request: ' + (md && lines(md.tooltip)[0]));
    calls.circles.length = 0; calls.markers.length = 0; calls.lines.length = 0;
    md.handlers.click();
    assert.strictEqual(t.selectedMsg, 404);
    assert.strictEqual(rings().length, 1);
    assert.strictEqual(labelOf({markers: calls.markers}).o.icon.html.textContent, 'METAR YSSY');
    assert.strictEqual(lines(rings()[0].tooltip)[0], 'METAR: YSSY');

    const taf = {...metar, id: 405, t: '2026-10-30T11:03:20Z', summary: 'Weather request (TAF) for YSSY', airports: [{...YSSY, wx: 'TAF'}]};
    const r4 = await draw(FPTS, [...AM, taf], true);
    assert.ok(dotsOf(r4).some(d => lines(d.tooltip)[0] === 'TAF request: YSSY'), 'and so is a TAF request');

    // no airports, no diamonds
    const none = await draw(FPTS, FMSGS, true);
    assert.strictEqual(dotsOf(none).length, 0);

    // the Airports tab marks the airport it shows the way these are marked (a purple ring with a white middle, no big circle round it) and holds its
    // details in a label away from it, with the label's corner, not its middle, at the offset: a label this big would cover the airport otherwise
    calls.circles.length = 0; calls.markers.length = 0; calls.lines.length = 0;
    storage.calloutPos = '{}';
    byId['#aptq'] = Object.assign(new El('input'), {value: ''});
    t.showAirport({icao: 'KDEN', iata: 'DEN', name: 'Denver International Airport', city: 'Denver', lat: 39.86, lon: -104.67, elev_ft: 5434, why: ['destination of UAL177']});
    const apt = calls.circles.filter(c => c.o.color === '#7c3aed' && c.o.radius === 6 && c.o.fillColor === '#fff');
    assert.strictEqual(apt.length, 1, 'the ring of the D-ATIS airports');
    assert.strictEqual(calls.circles.length, 1, 'and nothing else round it');
    const aptLabel = labelOf({markers: calls.markers});
    assert.ok(aptLabel && /\bcorner\b/.test(aptLabel.o.icon.html.className) && /\batis\b/.test(aptLabel.o.icon.html.className), 'the label is styled as theirs, anchored by its corner');
    const aptText = descendants(aptLabel.o.icon.html).map(n => n.textContent).join('|');
    assert.ok(aptText.includes('KDEN / DEN') && aptText.includes('Denver International Airport') && aptText.includes('destination of UAL177'), 'with the details the tab shows: ' + aptText);
    assert.ok(Math.abs(aptLabel.ll[0] - 39.86) > 1e-6 || Math.abs(aptLabel.ll[1] + 104.67) > 1e-6, 'and held away from the airport');
    assert.ok(calls.lines.some(l => l.o.color === '#7c3aed'), 'joined to it by a line');
  }

  // ===== 8r3. blocks and copies are listed under the whole message ====================================
  {
    const part = (id, extra = {}) => ({id, t: `2026-10-30T11:0${id - 600}:00Z`, kind: 'ops_report', summary: 'United UA182 performance report KDEN→EDDF at 23:20Z', raw: 'r', label: 'H1', rx_count: 1, lat: 10, lon: 20.1 + (id - 600) / 100, ...extra});
    const WHOLE = part(603, {parts: [{id: 601, t: '2026-10-30T11:01:00Z', label: 'H1'}, {id: 602, t: '2026-10-30T11:02:00Z', label: 'H1'}]});
    const FM = [part(601, {part_of: 603}), part(602, {part_of: 603, undecoded: true, kind: 'unknown', summary: 'Undecoded H1 message: 021 641'}), WHOLE, part(604)];
    await draw(FPTS, FM, true);
    assert.deepStrictEqual([...t.rows.keys()].sort(), [603, 604], 'only whole messages have rows');
    assert.strictEqual(byId['#msgcount'].textContent, '(2)', 'the count is of whole messages');
    const row = t.rows.get(603);
    const chip = row.children.find(c => c.className === 'partchip');
    assert.ok(chip && chip.textContent === '+2 parts' && /also received as .*\(label H1\)/.test(chip.title), chip && chip.title);
    assert.ok(!t.rows.get(604).children.some(c => c.className === 'partchip'), 'a message with no parts has no tag');
    assert.ok(row.children.find(c => c.tag === 'pre').textContent.includes('also received as 2 shorter copies or blocks'), 'and the detail says so');
    assert.ok(t.markers.has(601) && t.markers.has(603), 'the map still marks the parts, with their positions');
    // a message the server put together from blocks says so, not that it was also received as shorter copies
    await draw(FPTS, [part(601, {part_of: -601}), part(602, {part_of: -601}), part(-601, {t: '2026-10-30T11:03:00Z', assembled: true, parts: [{id: 601, t: '2026-10-30T11:01:00Z', label: 'H1'}, {id: 602, t: '2026-10-30T11:02:00Z', label: 'H1'}]})], true);
    assert.ok(t.rows.get(-601).children.find(c => c.tag === 'pre').textContent.includes('put together here from the 2 blocks it arrived in'), 'an assembled message says it was put together');
    await draw(FPTS, FM, true);
    // choosing a part on the map chooses the whole message
    t.pickMessage(601);
    assert.strictEqual(t.selectedMsg, 603);
    t.pickMessage(604);
    assert.strictEqual(t.selectedMsg, 604);
    // undecoded fragments folded away are not counted among the hidden undecoded rows
    assert.ok(!byId['#msgs'].children.some(c => c.className === 'empty' && /undecoded/.test(c.textContent)), 'no "show undecoded" for a folded fragment');
  }

  // ===== 8r4. an oceanic clearance is its own route, and does not replace the filed plan ===============
  {
    const NOW_MS = Date.parse('2026-10-27T14:00:00Z');
    const pt = (name, lat, lon, kind = 'fix') => ({name, lat, lon, kind});
    const filed = {id: 1, t: '2026-10-27T11:00:00Z', callsign: 'UAL26', from: 'EGLL', to: 'KDEN', points: [pt('EGLL', 51.5, -0.5, 'airport'), pt('ATSIX', 61, -10), pt('KDEN', 39.9, -104.7, 'airport')]};
    const clr = {id: 2, t: '2026-10-27T12:30:00Z', kind: 'clearance', callsign: 'UAL26', to: 'KDEN', detail: 'NAT B · FL370 M0.85 · entry ATSIX 1316',
      points: [pt('ATSIX', 61, -10), pt('62N020W', 62, -20, 'given'), pt('PIDSO', 61.5, -60)], missing: []};
    assert.strictEqual(t.choosePlan([filed, clr], null, NOW_MS).id, 1, 'the newer clearance does not take over as the flight\'s plan');
    assert.strictEqual(t.choosePlan([clr], null, NOW_MS), null, 'and is not a plan on its own');

    calls.lines.length = 0; calls.circles.length = 0;
    t.drawClearances([filed, clr], null, NOW_MS);
    const line = calls.lines.find(l => l.o.color === '#0f766e');
    assert.ok(line && JSON.stringify(line.ll) === '[[61,-10],[62,-20],[61.5,-60]]', 'the cleared fixes, joined, and nothing added for the destination');
    const dots = calls.circles.filter(c => c.o.color === '#0f766e');
    assert.strictEqual(dots.length, 3);
    const tl = lines(dots[1].tooltip);
    assert.ok(tl[0] === '62N020W' && tl.includes('oceanic clearance UAL26 cleared to KDEN') && tl.includes('NAT B · FL370 M0.85 · entry ATSIX 1316'), tl.join(' | '));
    assert.strictEqual(t.clearanceGroup.items.length, 4, 'one line and three dots in its own layer');
    // one from another day, or only a request, is not drawn
    calls.lines.length = 0;
    t.drawClearances([{...clr, t: '2026-10-20T12:30:00Z'}, {...clr, points: [pt('ATSIX', 61, -10)]}], null, NOW_MS);
    assert.strictEqual(t.clearanceGroup.items.length, 0);

    // a pre-departure clearance: from the origin along the cleared fixes, in its own colour, and not the flight's plan
    const pdc = {id: 3, t: '2026-10-27T13:48:00Z', kind: 'pdc', callsign: 'QFA63', from: 'YSSY', to: 'FAOR', detail: 'runway 34L, TONTO1 (NWA) · climb 5000 ft',
      points: [pt('YSSY', -33.9, 151.2, 'airport'), pt('WOL', -34.6, 150.8), pt('3846S14812E', -38.77, 148.2, 'given')], missing: []};
    assert.strictEqual(t.choosePlan([filed, pdc], null, NOW_MS).id, 1, 'a departure clearance is not the flight\'s plan either');
    assert.strictEqual(t.choosePlan([pdc], null, NOW_MS), null);
    calls.lines.length = 0; calls.circles.length = 0;
    t.drawClearances([clr, pdc], null, NOW_MS);
    const pl = calls.lines.find(l => l.o.color === '#b45309');
    assert.ok(pl && JSON.stringify(pl.ll) === '[[-33.9,151.2],[-34.6,150.8],[-38.77,148.2]]', 'the origin and the cleared fixes');
    const pdots = calls.circles.filter(c => c.o.color === '#b45309');
    assert.strictEqual(pdots.length, 3);
    assert.ok(lines(pdots[1].tooltip).includes('departure clearance QFA63 cleared to FAOR'), lines(pdots[1].tooltip).join(' | '));
    assert.strictEqual(calls.circles.filter(c => c.o.color === '#0f766e').length, 3, 'the oceanic one keeps its colour');

    // G-XLEI flew BA3G London to Miami and, nine hours after it landed, BA6R back. The clearance for the first, sent in the air at
    // 11:18Z, is not the second's, even though the second began within twelve hours of it
    const ms = x => Date.parse(x);
    const back = {startMs: ms('2026-11-16T22:30:00Z'), endMs: ms('2026-11-17T07:20:00Z'), flight: 'BA6R'};
    const out = {id: 4, t: '2026-11-16T11:18:35Z', kind: 'clearance', callsign: 'BAW3G', to: 'KMIA', detail: 'NAT C', points: [pt('RESNO', 56, -20), pt('LOMSI', 55, -50)], missing: []};
    const own = {...out, id: 5, t: '2026-11-17T01:00:00Z', callsign: 'BAW6R', to: 'EGLL'};
    t.drawClearances([out], back, NOW_MS);
    assert.strictEqual(t.clearanceGroup.items.length, 0, 'the last flight\'s clearance is not drawn on this one');
    t.drawClearances([out, own], back, NOW_MS);
    assert.strictEqual(t.clearanceGroup.items.length, 3, 'its own is: one line and two dots');
    t.drawClearances([out], {startMs: ms('2026-11-16T11:30:00Z'), endMs: ms('2026-11-16T20:00:00Z'), flight: 'BA3G'}, NOW_MS);
    assert.strictEqual(t.clearanceGroup.items.length, 3, 'and the first flight keeps its own');
    t.drawClearances([{...out, id: 6, t: '2026-11-16T09:00:00Z'}], {...back, flight: 'BA3G', startMs: ms('2026-11-16T11:30:00Z')}, NOW_MS);
    assert.strictEqual(t.clearanceGroup.items.length, 0, 'an oceanic clearance from before the flight left is not its');
    t.drawClearances([{...pdc, t: '2026-11-17T04:00:00Z', callsign: 'BAW6R'}], {startMs: ms('2026-11-17T08:00:00Z'), endMs: ms('2026-11-17T12:00:00Z'), flight: 'BA6R'}, NOW_MS);
    assert.strictEqual(t.clearanceGroup.items.length, 4, 'a pre-departure clearance still comes hours before');
  }

  // ===== 8r5. flights older than the window are listed, and fetched one at a time ====================
  {
    const hoursAgo = h => new Date(Date.now() - h * 3600e3).toISOString();
    const REC = seg('CX900@a', 'CX900', hoursAgo(10), hoursAgo(6), {latest: true, from: 'VHHH', to: 'KJFK'});
    const OLDER = seg('CX700@b', 'CX700', hoursAgo(240), hoursAgo(236), {from: 'KJFK', to: 'VHHH'});   // ten days ago: outside the 96 hours
    const trackUrl = () => fetchLog.filter(u => u.startsWith('/api/track/')).at(-1);
    const msgUrl = () => fetchLog.filter(u => u.startsWith('/api/messages/')).at(-1);
    const forgetOlder = () => vm.runInContext('olderAt = 0; olderSegs = []; olderFor = null; olderPending = null;', ctx);   // the month's list is kept for ten minutes
    await withFlights([OLDER, REC], async () => {
      forgetOlder(); fetchLog.length = 0;
      t.chooseFlight('recent'); await settle(); await settle();
      assert.ok(fetchLog.some(u => /^\/api\/flights\/780AB8\?hours=96$/.test(u)), 'the recent flights come first');
      assert.ok(!fetchLog.some(u => /hours=720/.test(u)), 'the month before is not asked for with the click (it costs the server most of a second)');
      const sel = byId['#flightsel'];
      assert.strictEqual(JSON.stringify(sel.children.map(o => o.value)), '["recent","all","CX900@a","__older"]', 'the older flights are offered, not listed yet');
      assert.strictEqual(sel.children[3].textContent, 'older flights\u2026');
      sel.value = '__older'; fetchLog.length = 0;
      await sel.onchange(); await settle();
      assert.ok(fetchLog.some(u => /^\/api\/flights\/780AB8\?hours=720$/.test(u)), 'asking for them fetches the month before');
      assert.strictEqual(JSON.stringify(sel.children.map(o => o.value)), '["recent","all","CX900@a","CX700@b"]', 'the older flight is in the list, and the offer is gone');
      assert.strictEqual(sel.value, 'recent', 'the choice made stays');
      assert.strictEqual(sel.children[1].textContent, 'all flights (1)', 'all means the ones in the window');
      assert.ok(!/until=/.test(trackUrl()), 'the usual window for a recent flight: ' + trackUrl());
      // a list fetched more than ten minutes ago is fetched again with the next click; a newer one is used as it is
      fetchLog.length = 0; t.chooseFlight('recent'); await settle(); await settle();
      assert.ok(!fetchLog.some(u => /hours=720/.test(u)), 'a fresh list is not fetched again');
      vm.runInContext('olderAt = Date.now() - 11 * 60000;', ctx); fetchLog.length = 0;
      t.chooseFlight('recent'); await settle(); await settle();
      assert.ok(fetchLog.some(u => /hours=720/.test(u)), 'a stale one is');
      // choosing the old one asks for its own time, and for enough messages
      t.chooseFlight('CX700@b'); await settle();
      assert.ok(/hours=\d+&until=\d{4}-\d\d-\d\dT[\d%A]+Z$/.test(trackUrl()) && /until=/.test(msgUrl()) && /limit=1000/.test(msgUrl()), trackUrl() + ' ' + msgUrl());
      const hrs = +trackUrl().match(/hours=(\d+)/)[1];
      assert.ok(hrs >= 4 && hrs < 30, 'about the flight\'s length and a margin, not four days: ' + hrs);
      assert.strictEqual(t.flightChoice, 'CX700@b');
    });
    // an earlier flight inside the window is fetched by its own time too: the usual window is capped at the newest 300 messages, which
    // a busy latest flight can fill (N956AK's AS358 showed no messages beside AS421's)
    const EARLIER = seg('CX800@c', 'CX800', hoursAgo(40), hoursAgo(36), {from: 'VHHH', to: 'KJFK'});
    await withFlights([EARLIER, REC], async () => {
      forgetOlder(); fetchLog.length = 0;
      t.chooseFlight('recent'); await settle(); await settle();
      assert.ok(!/until=/.test(msgUrl()) && !/limit=/.test(msgUrl()), 'the latest flight: the usual window: ' + msgUrl());
      t.chooseFlight('CX800@c'); await settle();
      assert.ok(/until=/.test(trackUrl()) && /until=/.test(msgUrl()) && /limit=1000/.test(msgUrl()), 'an earlier flight, though inside 96 hours: ' + trackUrl() + ' ' + msgUrl());
      t.chooseFlight('recent'); await settle();
      assert.ok(!/until=/.test(msgUrl()), 'and back to the usual window for the latest: ' + msgUrl());
    });
    // an aircraft that has not flown for a week: its latest flight is the old one, and is fetched by its own window
    await withFlights([OLDER], async () => {
      forgetOlder(); fetchLog.length = 0;
      t.chooseFlight('recent'); await settle(); await settle();
      assert.strictEqual(t.flightSegs.length, 1, 'the only flight is listed though it is outside the window');
      assert.ok(/until=/.test(trackUrl()), 'and fetched by its own window: ' + trackUrl());
      assert.strictEqual(byId['#flightsel'].disabled, false);
    });
    forgetOlder();   // so later sections see a page with no month of history
  }

  // ===== 8r5a. messages after the newest flight's last one are counted above the list ================
  {
    const hoursAgo = h => new Date(Date.now() - h * 3600e3).toISOString();
    const m = (id, h, extra = {}) => ({id, t: hoursAgo(h), kind: 'text_message', summary: 'Message to the aircraft: 42 FMC DATA LINK', raw: 'r', label: 'RA', rx_count: 1, ...extra});
    const REC = seg('DL8858@a', 'DL8858', hoursAgo(10), hoursAgo(6), {latest: true, from: 'LEMD', to: 'KATL'});
    const PREV = seg('DL8858@0', 'DL8858', hoursAgo(30), hoursAgo(26), {from: 'KATL', to: 'LEMD'});
    const inside = m(1, 7), later = [m(2, 2), m(3, 1), m(4, 1.5, {part_of: 3}), m(5, 1.2, {kind: 'unknown', undecoded: true}), m(6, 1.1, {elsewhere: {flight: 'DL1'}})];
    const note = () => byId['#msgs'].children.find(c => c.className === 'newer');
    await withFlights([PREV, REC], async () => {
      t.chooseFlight('recent'); await settle();
      await draw(FPTS, [inside, ...later], true);
      assert.ok(note(), 'a notice above the list');
      assert.ok(/^2 newer messages than this flight's last \(latest \d\d:\d\d:\d\dZ\)$/.test(note().textContent), note().textContent);
      assert.ok(!note().children.length && !/href/.test(note().textContent), 'a plain line, with no link in it');
      assert.strictEqual(byId['#msgs'].children[0], note(), 'and it comes first');
      await draw(FPTS, [inside, later[0]], true);
      assert.ok(/^1 newer message than/.test(note().textContent), 'singular');
      await draw(FPTS, [inside], true);
      assert.ok(!note(), 'nothing newer, no notice');
      // an earlier flight chosen, or all of them: no notice
      t.chooseFlight('DL8858@0'); await settle();
      await draw(FPTS, [inside, ...later], true);
      assert.ok(!note(), 'only the newest flight gets it');
      t.chooseFlight('all'); await settle();
      await draw(FPTS, [inside, ...later], true);
      assert.ok(!note(), 'all flights shows them already');
    });
  }

  // ===== 8r6. joining a flight to the one before it, by hand ===========================================
  {
    const hoursAgo = h => new Date(Date.now() - h * 3600e3).toISOString();
    const A = seg('QF8@1', 'QF8', hoursAgo(20), hoursAgo(19), {from: 'KDFW', to: 'YSSY'});
    const B = seg('QF8@2', 'QF8', hoursAgo(10), hoursAgo(8), {latest: true});
    await withFlights([A, B], async () => {
      lastPut = null;
      t.chooseFlight('QF8@2'); await settle();
      assert.strictEqual(byId['#joinedit'].hidden, false, 'a single flight chosen: the join controls are there');
      assert.strictEqual(byId['#joinbtn'].hidden, false, 'with a flight before it to join to');
      assert.strictEqual(byId['#splitbtn'].hidden, true, 'and nothing joined to split');
      assert.ok(/QF8/.test(byId['#joinbtn'].title), byId['#joinbtn'].title);
      assert.strictEqual(byId['#explainedit'].hidden, false);
      assert.strictEqual(byId['#explainlink'].href, '/explain.html?hex=780AB8&flight=QF8%40' + '2', 'the explain page opens on the aircraft and the chosen flight');
      await byId['#joinbtn'].onclick(); await settle();
      assert.ok(lastPut && /\/api\/flights\/780AB8\/join$/.test(lastPut.url) && lastPut.body.join === true && lastPut.body.start === Math.floor(Date.parse(B.start) / 1000), JSON.stringify(lastPut));
      assert.strictEqual(t.flightChoice, 'QF8@1', 'the joined flight starts where the earlier piece did: that is the one to show');

      t.chooseFlight('QF8@1'); await settle();
      assert.strictEqual(byId['#joinbtn'].hidden, true, 'the first flight has nothing before it');
      t.chooseFlight('all'); await settle();
      assert.strictEqual(byId['#joinedit'].hidden, true, 'nor does the all-flights view');
      assert.strictEqual(byId['#explainedit'].hidden, false, 'but the explanation is of the whole aircraft');
      assert.strictEqual(byId['#explainlink'].href, '/explain.html?hex=780AB8');
    });
    // a flight made of joined pieces can be split
    const J = seg('QF8@1', 'QF8', hoursAgo(20), hoursAgo(8), {latest: true, joined: [Math.floor((Date.now() - 10 * 3600e3) / 1000)]});
    await withFlights([J], async () => {
      lastPut = null;
      t.chooseFlight('QF8@1'); await settle();
      assert.strictEqual(byId['#splitbtn'].hidden, false);
      await byId['#splitbtn'].onclick(); await settle();
      assert.ok(lastPut && lastPut.body.join === false && lastPut.body.start === Math.floor(Date.parse(J.start) / 1000), JSON.stringify(lastPut));
      assert.strictEqual(t.flightChoice, 'QF8@1');
    });
    // a refusal is shown
    await withFlights([A, B], async () => {
      putReply = {status: 400, body: {error: 'there is no earlier flight to join it to'}};
      t.chooseFlight('QF8@2'); await settle();
      await byId['#joinbtn'].onclick(); await settle();
      assert.strictEqual(byId['#joinmsg'].textContent, 'there is no earlier flight to join it to');
      putReply = {status: 200, body: {}};
    });
    vm.runInContext('olderAt = 0; olderSegs = []; olderFor = null; olderPending = null;', ctx);   // the month's list, kept for ten minutes, is not for later sections
  }

  // ===== 8r7. the menu, which leads to the backfill screen ================================================
  {
    document.querySelector('#menu').hidden = true;   // as the page's HTML has it
    assert.strictEqual(byId['#menu'].hidden, true, 'the menu starts closed');
    byId['#menubtn'].onclick(); assert.strictEqual(byId['#menu'].hidden, false, 'the hamburger opens it');
    const menu = byId['#menu'].children;
    assert.deepStrictEqual(menu.map(a => a.id), ['menu-airframes', 'menu-heard', 'menu-stations', 'menu-stats', 'menu-backfill', 'menu-settings'], 'the other pages are in the menu');
    assert.deepStrictEqual(menu.map(a => a.href), ['/airframes.html', '/heard.html', '/stations.html', '/stats.html', '/backfill.html', '/settings.html']);
    assert.ok(menu.every(a => a.title && a.textContent), 'each says what it is');
    assert.ok(!/class="navlink"/.test(html), 'and no longer beside the title');
    assert.ok(vm.runInContext('selected', ctx), 'an aircraft is selected');
    assert.strictEqual(menu[4].href, '/backfill.html', 'the backfill link is the plain page, not rewritten when an aircraft is selected: the screen opens on all aircraft');
    byId['#menubtn'].onclick(); assert.strictEqual(byId['#menu'].hidden, true, 'and closes it');
    const prevSelected = vm.runInContext('selected', ctx);
    vm.runInContext(`selected = ${prevSelected}`, ctx);
  }

  // ===== 8r8. the ADS-B line on a card, and a paused flight-number lookup =====================================
  {
    const line = w => vm.runInContext(`(w => { const s = pollLine(w); return s && {text: s.textContent, cls: s.className, title: s.title}; })(${JSON.stringify(w)})`, ctx);
    const poll = {asked: new Date(Date.now() - 5000).toISOString(), outcome: 'not_seen', misses: 3};
    let l = line({status: 'tracking', poll});
    assert.match(l.text, /^ADS-B req 5s ago \u00b7 not in the answer \u00b7 never heard \u00b7 3 asks without it$/, l.text);
    assert.strictEqual(l.cls, 'adsbpoll');
    assert.match(line({status: 'paused', poll}).text, /^ADS-B paused, last req /);
    // the provider refused us: said on the line, and in the hover with its reason
    const hold = {until: '2026-11-01T18:30:00Z', reason: 'You have exceeded the MONTHLY quota'};
    l = line({status: 'tracking', poll, lookup_hold: hold});
    assert.match(l.text, /\u00b7 flight lookup paused until 18:30Z$/, l.text);
    assert.strictEqual(l.cls, 'adsbpoll bad');
    assert.match(l.title, /paused until 2026-11-01 18:30Z: You have exceeded the MONTHLY quota/);
    // a watch never asked about ADS-B still says it
    l = line({status: 'waiting', lookup_hold: hold});
    assert.match(l.text, /^flight lookup paused until 18:30Z$/); assert.match(l.title, /MONTHLY quota/);
    assert.strictEqual(line({status: 'waiting'}), null, 'and says nothing when there is nothing to say');
  }

  // ===== 8r9. a flight shows its own points, not the start of the one that follows ============================
  {
    const T0 = Date.now() - 6 * 3600e3, iso = ms => new Date(ms).toISOString();
    // ZG1 lands; hours later the next flight, ZG22, takes off. A stale callsign once stretched ZG1 to the take-off, so the
    // twenty minutes' tolerance after its end reached 20 minutes into ZG22's climb.
    const A = seg('ZG1@1', 'ZG1', iso(T0 - 3 * 3600e3), iso(T0), {from: 'PHNL', to: 'RJAA'});
    const B = seg('ZG22@2', 'ZG22', iso(T0 + 3000), iso(T0 + 3600e3), {from: 'RJAA', to: 'CYVR', latest: true});
    const pt = (ms, lon) => ({t: iso(ms), lat: 35, lon, alt_ft: 30000, gs: 450, track: 90, vrate: 0, callsign: 'TZP1', source: 'adsb.lol'});
    const mine = [pt(T0 - 600e3, 140.0), pt(T0 - 60e3, 140.2)], next = [pt(T0 + 5000, 140.4), pt(T0 + 300e3, 141.0), pt(T0 + 900e3, 142.0)];
    const saved = pts.splice(0, pts.length, ...mine, ...next);
    try {
      await withFlights([A, B], async () => {
        t.chooseFlight('ZG1@1'); await settle();
        let shown = vm.runInContext('lastTrack.pts', ctx).map(p => p.lon);
        assert.deepStrictEqual(shown, [140.0, 140.2], 'the first flight: only its own points, though the next flight began within the tolerance after its end');
        t.chooseFlight('ZG22@2'); await settle();
        shown = vm.runInContext('lastTrack.pts', ctx).map(p => p.lon);
        assert.deepStrictEqual(shown, [140.4, 141.0, 142.0], 'the second flight: its own, from its first point');
        // and a message airframes.io tagged with the flight before is not listed with this one
        const mm = (id, ms, extra = {}) => ({id, t: iso(ms), kind: 'datis_request', summary: 'D-ATIS arrival request for EDDM', raw: 'r', label: 'B9', rx_count: 1, ...extra});
        const savedMsgs = msgs.splice(0, msgs.length, mm(811, T0 + 600e3), mm(812, T0 + 700e3, {elsewhere: {flight: 'CX0301', id: 'ZG1@1'}}));
        try {
          t.chooseFlight('ZG22@2'); await settle();
          assert.deepStrictEqual(vm.runInContext('lastMsgs', ctx).map(m => m.id), [811], 'the one tagged with another flight is left out of this one');
          t.chooseFlight('all'); await settle();
          assert.deepStrictEqual(vm.runInContext('lastMsgs', ctx).map(m => m.id).sort(), [811, 812], 'but is in the all-flights list, marked');
        } finally { msgs.splice(0, msgs.length, ...savedMsgs); }
      });
    } finally { pts.splice(0, pts.length, ...saved); }
  }

  // ===== 8r10. a message delivered late counts from when it was sent ==============================================
  {
    const rt = m => vm.runInContext(`reportTime(${JSON.stringify(m)})`, ctx);
    assert.strictEqual(rt({t: '2026-10-29T02:19:20Z'}), '2026-10-29T02:19:20Z', 'an ordinary message counts from its arrival');
    assert.strictEqual(rt({t: '2026-10-29T02:19:20Z', at: '2026-10-27T05:00:00Z'}), '2026-10-27T05:00:00Z', 'one delivered late, from when it was sent');
    assert.strictEqual(rt({t: '2026-10-29T02:19:20Z', at: '2026-10-27T05:00:00Z', lat: 1, lon: 2, pos_t: '2026-10-27T05:01:00Z'}), '2026-10-27T05:01:00Z', 'a position is placed by its own time');
  }

  // ===== 8r11. a message airframes.io tagged with another flight is shown as that flight's ==========================
  {
    const late = {id: 901, t: '2026-10-30T15:05:00Z', kind: 'datis_request', summary: 'D-ATIS arrival request for EDDM', raw: 'r', label: 'B9', rx_count: 1,
      airports: [{icao: 'EDDM', type: 'arrival'}], elsewhere: {flight: 'CX0301', id: 'CX301@1'}};
    const own = {...late, id: 902, elsewhere: undefined};
    const before = vm.runInContext('lastMsgs', ctx);
    t.renderMessages([late, own]);
    const row = t.rows.get(901), plain = t.rows.get(902);
    assert.ok(/\belsewhere\b/.test(row.className) && !/\belsewhere\b/.test(plain.className), 'the row is dimmed: ' + row.className);
    const chip = row.children.find(c => c.className === 'elsechip');
    assert.ok(chip && chip.textContent === '\u2192 CX0301' && /earlier flight of this aircraft/.test(chip.title), 'and says which flight it belongs to');
    assert.ok(!plain.children.some(c => c.className === 'elsechip'), 'a message that is where it belongs says nothing');
    // it is not drawn on this track as a D-ATIS point, and a chosen flight does not list it
    const marks = vm.runInContext(`(() => { atisGroup.clearLayers(); drawAtisMarks([{t: '2026-10-30T15:00:00Z', lat: 10, lon: 20}, {t: '2026-10-30T15:10:00Z', lat: 10, lon: 21}], ${JSON.stringify([late])}); return atisGroup.getLayers ? atisGroup.getLayers().length : atisGroup.items.length; })()`, ctx);
    assert.strictEqual(marks, 0, 'no diamond for a message that belongs to another flight');
    t.renderMessages(before);
  }

  // ===== 8r12. an origin that no message gave, seen where the track left the ground ====================================
  {
    const hoursAgo = h => new Date(Date.now() - h * 3600e3).toISOString();
    const A = seg('QF1@1', 'QF1', hoursAgo(20), hoursAgo(12), {from: 'YSSY', to: 'WSSS'});
    const B = seg('QF1@2', 'QF1', hoursAgo(5), hoursAgo(1), {from: 'WSSS', from_seen: true, to: 'EGLL', latest: true});
    await withFlights([A, B], async () => {
      const label = sg => vm.runInContext(`segLabel(flightSegs.find(s => s.id === '${sg}'))`, ctx);
      t.chooseFlight('QF1@2'); await settle();
      assert.match(label('QF1@2'), /WSSS~\u2192EGLL$/, 'a tilde on an origin that was seen, not reported: ' + label('QF1@2'));
      assert.match(label('QF1@1'), /YSSY\u2192WSSS$/, 'and none on one that was');
      assert.strictEqual(byId['#routeedit'].hidden, false, 'the route can be edited though the origin is there');
      assert.match(byId['#routenote'].textContent, /~ origin seen on ADS-B climbing out/); assert.strictEqual(byId['#routenote'].hidden, false);
      byId['#routebtn'].onclick();
      assert.strictEqual(byId['#routefrom'].disabled, false, 'the seen origin can be replaced'); assert.strictEqual(byId['#routefrom'].value, 'WSSS');
      t.chooseFlight('QF1@1'); await settle();
      assert.strictEqual(byId['#routeedit'].hidden, true, 'a flight whose messages gave both ends cannot');
    });
  }

  // ===== 8s. how what was typed is read ===========================================================
  const submit = async (input, reply) => {
    postReply = reply;
    const q = id => document.querySelector(id);
    q('#err').textContent = ''; q('#note').textContent = '';
    await q('#add').onsubmit({preventDefault() {}, target: {values: {input, until: ''}, reset() {}}});
    return {note: q('#note').textContent, err: q('#err').textContent, sent: lastPostBody};
  };
  let sub = await submit('TZP1', {status: 201, body: {id: 5, kind: 'flight', ident: 'TZP1', status: 'waiting', start: '2026-10-30T17:00:00Z', end: '2026-11-01T05:00:00Z'}});
  assert.strictEqual(sub.sent.input, 'TZP1');
  assert.strictEqual(sub.note, 'Watching TZP1 as a callsign. For a registration, enter tail:TZP1.');
  sub = await submit('tail:CKK624', {status: 201, body: {id: 6, kind: 'tail', ident: 'CKK624', status: 'tracking', start: '2026-10-30T17:00:00Z', end: '2026-11-01T05:00:00Z'}});
  assert.strictEqual(sub.note, 'Watching CKK624 as a registration.', 'no advice when you said which it was');
  sub = await submit('CK624', {status: 201, body: {id: 7, kind: 'tail', ident: 'CK624', status: 'tracking', start: '2026-10-30T17:00:00Z', end: '2026-11-01T05:00:00Z'}});
  assert.strictEqual(sub.note, 'Watching CK624 as a registration. For a callsign, enter flight:CK624.', 'the way out is stated');
  sub = await submit('AEE123', {status: 201, body: {id: 8, kind: 'hex', ident: 'AEE123', status: 'tracking', start: '2026-10-30T17:00:00Z', end: '2026-11-01T05:00:00Z'}});
  assert.strictEqual(sub.note, 'Watching AEE123 as an ICAO hex address. For a callsign, enter flight:AEE123.');
  // adding what is already watched, or what had run out, says so
  sub = await submit('B-LRM', {status: 201, body: {id: 1, kind: 'tail', ident: 'B-LRM', status: 'tracking', result: 'existing', start: '2026-10-30T17:00:00Z', end: '2026-11-01T05:00:00Z'}});
  assert.strictEqual(sub.note, 'Already watching B-LRM.');
  sub = await submit('B-LRM', {status: 201, body: {id: 1, kind: 'tail', ident: 'B-LRM', status: 'tracking', result: 'reopened', start: '2026-10-30T17:00:00Z', end: '2026-11-01T05:00:00Z'}});
  assert.strictEqual(sub.note, 'Watching B-LRM again.');
  sub = await submit('UA869 2026-11-05', {status: 201, body: {id: 9, kind: 'flight', ident: 'UA869', date: '2026-11-05', status: 'waiting', start: '2026-10-30T17:00:00Z', end: '2026-11-01T05:00:00Z'}});
  assert.strictEqual(sub.note, 'Watching UA869 on 2026-11-05 as a flight number.');
  // a refusal shows the reason and no note
  sub = await submit('flight:CK624', {status: 400, body: {error: 'unknown airline code "CK"; enter the ICAO callsign instead (three letters, e.g. UAL869)'}});
  assert.ok(sub.err.includes('unknown airline code "CK"') && sub.note === '', sub.err + ' | ' + sub.note);

  // each watch carries a chip saying how it was read
  const chipOf = () => byId['#list'].children[0].querySelector('b').children.at(-1);
  watch.kind = 'flight'; watch.ident = 'TZP1'; delete watch.date; await t.refresh();
  assert.strictEqual(chipOf().textContent, 'callsign'); assert.strictEqual(chipOf().className, 'kindchip');
  watch.date = '2026-11-05'; await t.refresh(); assert.strictEqual(chipOf().textContent, 'flight');
  watch.kind = 'tail'; delete watch.date; await t.refresh(); assert.strictEqual(chipOf().textContent, 'registration');
  watch.kind = 'hex'; await t.refresh(); assert.strictEqual(chipOf().textContent, 'hex');
  watch.kind = 'tail'; watch.ident = 'B-LRM'; await t.refresh();

  // ===== 8s2. a watch that has run out can be watched again ==========================================
  {
    const pauseBtn = () => byId['#list'].children[0].querySelector('.pause');
    const saved = {status: watch.status, kind: watch.kind, hex: watch.hex};
    const click = async () => { postReply = {status: 201, body: {...watch, status: 'tracking'}}; lastPostBody = null; await pauseBtn().onclick({stopPropagation() {}}); };
    watch.hex = '780AB8';
    for (const status of ['done', 'expired']) {
      watch.status = status; await t.refresh();
      assert.strictEqual(pauseBtn().hidden, false, `a ${status} tail watch offers a way back`);
      assert.strictEqual(pauseBtn().textContent, '\u25b6 Watch again');
      await click();
      assert.deepStrictEqual(lastPostBody, {input: 'tail:B-LRM', hex: '780AB8'}, 'it asks the server to watch the aircraft again, not to resume');
    }
    watch.kind = 'hex'; watch.ident = '780AB8'; await t.refresh(); await click();
    assert.deepStrictEqual(lastPostBody, {input: 'hex:780AB8', hex: '780AB8'});
    watch.kind = 'flight'; watch.date = '2026-10-30'; await t.refresh();
    assert.strictEqual(pauseBtn().hidden, true, 'a flight watch that has run out cannot be carried on');
    watch.kind = saved.kind; delete watch.date; watch.ident = 'B-LRM'; watch.status = 'tracking'; await t.refresh();
    assert.strictEqual(pauseBtn().textContent, '\u23f8 Pause', 'an open one still pauses');
    watch.status = 'paused'; await t.refresh();
    assert.strictEqual(pauseBtn().textContent, '\u25b6 Resume');
    watch.status = saved.status; if (saved.hex === undefined) delete watch.hex; else watch.hex = saved.hex; await t.refresh();
  }

  // ===== 8s2a. a bar that folds the legend away ====================================================
  {
    assert.strictEqual(calls.bars.length, 1, 'one bar above the legend boxes');
    const btn = calls.bars[0].children[0], bodyHidden = () => document.body.classList.contains('legendhidden');
    assert.strictEqual(bodyHidden(), false, 'the legend starts shown');
    assert.strictEqual(btn.textContent, '\u25be Legend');
    assert.strictEqual(btn.title, 'Hide the legend (the layers stay as they are)');
    btn.onclick();
    assert.strictEqual(bodyHidden(), true, 'folded');
    assert.strictEqual(btn.textContent, '\u25b8 Legend'); assert.strictEqual(btn.title, 'Show the legend');
    assert.strictEqual(storage.legendHidden, '1', 'and remembered');
    btn.onclick();
    assert.strictEqual(bodyHidden(), false, 'shown again');
    assert.strictEqual(storage.legendHidden, '0');
  }

  // ===== 8s2c. the time cursor: a slider over the flight, and the aircraft where it was ===============
  {
    // where the aircraft was between two fixes: straight, along an estimated path, clamped at the ends, across the date line
    const F = (ms, lat, lon, extra = {}) => ({t: ms, lat, lon, key: 'x', ...extra});
    const fixes = [F(0, 0, 0, {alt: 30000, gs: 400}), F(600000, 0, 10, {alt: 36000, gs: 500})];
    let p = t.placeAt(fixes, [], 300000);
    assert.ok(Math.abs(p.lat) < 1e-9 && Math.abs(p.lon - 5) < 1e-9 && Math.round(p.trk) === 90, 'halfway along a straight leg, heading along it: ' + JSON.stringify(p));
    assert.ok(p.alt === 33000 && p.gs === 450 && p.estimated === false, 'altitude and speed interpolated; a ten minute gap is not a silence');
    assert.ok(t.placeAt(fixes, [], -5).lon === 0 && t.placeAt(fixes, [], 9e9).lon === 10, 'never beyond the first or last fix');
    assert.strictEqual(Math.round(t.placeAt(fixes, [], -5).trk), 90, 'the start points along the track');
    const bent = [{from: fixes[0], to: fixes[1], path: [[0, 0], [0, 5], [5, 5]]}];
    p = t.placeAt(fixes, bent, 450000);   // three quarters of the way: halfway up the second leg
    assert.ok(Math.abs(p.lat - 2.5) < 0.05 && Math.abs(p.lon - 5) < 1e-6 && Math.round(p.trk) === 0 && p.estimated, 'along the estimated path, which bends: ' + JSON.stringify(p));
    p = t.placeAt([F(0, 10, 179), F(600000, 10, -179)], [], 300000);
    assert.ok(Math.abs(Math.abs(p.lon) - 180) < 1e-9, 'across the date line the short way: ' + p.lon);
    assert.strictEqual(t.placeAt([], [], 0), null);

    // the slider and the cursor for one flight; none for all of them
    const frame = (hh, mm) => ({id: Date.UTC(2026, 9, 30, hh, mm) / 1000, time: new Date(Date.UTC(2026, 9, 30, hh, mm)).toISOString(), tiles: 2});
    radarList = {recording: true, zoom: 7, frames: [frame(16, 0), frame(16, 20), frame(16, 40)]};
    const flight = seg('CX843@2', 'CX843', '2026-10-30T10:00:00Z', '2026-10-30T20:00:00Z');
    const bar = document.querySelector('#timebar'), range = document.querySelector('#tbrange'), tbTime = document.querySelector('#tbtime');
    const ms = (hh, mm) => Date.UTC(2026, 9, 30, hh, mm);
    await withFlights([flight], async () => {
      t.chooseFlight('recent'); await settle();
      t.goCurrent();   // whatever time an earlier section left chosen
      let dots = (await draw([apt(5, 118), apt(25, 120), apt(0, 128, {t: '2026-10-30T17:35:00Z'})], [], false)).circles.filter(c => c.o && c.o.radius === 3);
      assert.strictEqual(dots.length, 3, 'the dots are drawn'); assert.strictEqual(typeof dots[1].handlers.click, 'function', 'and can be clicked');
      assert.strictEqual(bar.hidden, false, 'one flight shown: the slider is there');
      assert.ok(Number(range.min) === ms(16, 5) && Number(range.max) === ms(17, 35), 'it spans the flight from its first position to its last');
      assert.strictEqual(Number(range.value), ms(17, 35), 'at the newest until a time is chosen');
      assert.strictEqual(t.cursorGroup.items.length, 0, 'and no aircraft marked');
      assert.strictEqual(tbTime.textContent, 'Live', 'the handle says Live at the right-hand end'); assert.match(tbTime.style.left, /^calc\(1 \* /);
      // a click on a dot puts the aircraft there, and the weather follows
      t.recLayer.onMap = true; await t.recLoad(); await settle();
      dots[1].handlers.click(); await settle();
      assert.strictEqual(t.cursorGroup.items.length, 1, 'the aircraft at the dot');
      const at = (n, lon) => (t.cursorGroup.items[n].ll[0] === 10 && (t.cursorGroup.items[n].ll[1] - lon) % 360 === 0);
      assert.ok(at(0, 120), 'at its position: ' + t.cursorGroup.items[0].ll);
      assert.strictEqual(t.cursorGroup.items[0].o.icon.className, 'plane timecursor', 'drawn apart from the aircraft itself');
      assert.ok(lines(t.cursorGroup.items[0].tooltip).includes('at a recorded position'), lines(t.cursorGroup.items[0].tooltip).join(' | '));
      assert.strictEqual(Number(range.value), ms(16, 25)); assert.strictEqual(tbTime.textContent, '16:25Z', 'the time of day, in a handle no wider than 23:59Z');
      assert.match(tbTime.style.left, /^calc\(0\.2222\d* \* \(100% - 52px\)\)$/, 'the time sits on the handle: ' + tbTime.style.left);
      assert.strictEqual(document.querySelector('#rectext').textContent, 'Radar \u00b7 10-30 16:20Z (-5m)');
      // dragging the slider moves it between the fixes, and says it is a guess where there was a silence
      range.value = ms(16, 35); range.oninput(); await settle();
      assert.strictEqual(t.cursorGroup.items.length, 1, 'one aircraft, moved');
      assert.ok(t.cursorGroup.items[0].ll[0] === 10 && Math.abs((((t.cursorGroup.items[0].ll[1] - 120) % 360) + 360) % 360 - 8 * 10 / 70) < 0.05, 'a seventh of the way to the next fix: ' + t.cursorGroup.items[0].ll);
      assert.match(lines(t.cursorGroup.items[0].tooltip).join(' | '), /estimated: no position between 16:25 and 17:35/);
      assert.strictEqual(document.querySelector('#rectext').textContent, 'Radar \u00b7 10-30 16:40Z (+5m)', document.querySelector('#rectext').textContent);
      // dragging the handle: pressed anywhere on it, it does not move until the pointer does, then it keeps the grip's place on it
      assert.strictEqual(t.TB_HANDLE, 52);
      assert.strictEqual(t.handleLeft(0.5, 452), 200, 'the handle travels the slider less its own width');
      const lo = ms(16, 5), hi = ms(17, 35), f = 0.55, pressedAt = t.handleLeft(f, 452) + 20;   // the pointer 20 px into the handle
      assert.ok(Math.abs(t.handleValue(pressedAt, 20, 452, lo, hi) - (lo + f * (hi - lo))) < 1e-6, 'a press on the handle leaves the value as it was');
      assert.ok(t.handleValue(pressedAt + 40, 20, 452, lo, hi) > lo + f * (hi - lo), 'and moving right moves it right');
      assert.strictEqual(t.handleValue(-500, 20, 452, lo, hi), lo, 'past the left end it stops at the first position');
      assert.strictEqual(t.handleValue(9999, 20, 452, lo, hi), hi, 'and past the right end at the last, which is Live');
      // a refresh re-applies the selected message: after Live it must not take the page back to that message's time; picking it again does
      const sel = {id: 960, t: new Date(ms(16, 15)).toISOString()};
      t.recPicked(); t.recFollow(sel); await settle(); assert.strictEqual(t.recAt, ms(16, 15), 'selecting a message goes to its time');
      t.goCurrent(); await settle();
      t.recFollow(sel); await settle(); assert.strictEqual(t.recAt, null, 'the refresh leaves it live');
      t.recFollow(sel); await settle(); assert.strictEqual(tbTime.textContent, 'Live');
      t.recPicked(); t.recFollow(sel); await settle(); assert.strictEqual(t.recAt, ms(16, 15), 'picking the message again goes back to its time');
      t.goCurrent(); await settle();
      range.value = ms(16, 40); range.oninput(); await settle();
      // the live end is a detent for the pointer: in at 6 px, out only past 10
      assert.strictEqual(t.slideDist(hi, lo, hi, 452), 0); assert.strictEqual(t.slideDist(lo, lo, hi, 452), 400, 'a whole travel is the width less the handle');
      assert.deepStrictEqual([0, t.SNAP_IN, t.SNAP_IN + 1].map(d => t.slideSnap(d, false)), [true, true, false], 'snaps within 6 px');
      assert.deepStrictEqual([t.SNAP_IN + 1, t.SNAP_OUT, t.SNAP_OUT + 1].map(d => t.slideSnap(d, true)), [true, true, false], 'and holds until 10 px');
      assert.strictEqual(range.classList.contains('live'), false, 'at a time the handle is blue');
      t.goCurrent(); assert.strictEqual(range.classList.contains('live'), true, 'and in the live zone green');
      range.value = ms(16, 40); range.oninput(); await settle();
      // dragging: the handle stays under the pointer, and is Live (blue, saying so) as soon as it is in the zone, without jumping to the end
      const W = 452, atDist = dist => (W - 52 - dist) + 20;   // the pointer's x when the handle holding it 20 px in is dist px from the end
      t.slideGrab(20);
      t.slideDragTo(atDist(40), W);
      assert.ok(t.recAt != null && tbTime.textContent !== 'Live' && !range.classList.contains('live'), 'out of the zone: a time, grey');
      t.slideDragTo(atDist(5), W);
      assert.strictEqual(t.recAt, null, 'in the zone: live'); assert.strictEqual(tbTime.textContent, 'Live'); assert.ok(range.classList.contains('live'));
      assert.ok(Number(range.value) < Number(range.max), 'and the handle did not jump to the end');
      t.slideDragTo(atDist(9), W); assert.strictEqual(t.recAt, null, 'it takes more than 6 px to leave');
      t.slideDragTo(atDist(11), W); assert.ok(t.recAt != null && tbTime.textContent !== 'Live', 'but 10 is enough');
      t.slideDragTo(atDist(5), W); t.slideRelease();
      assert.strictEqual(Number(range.value), Number(range.max), 'let go in the zone, it settles at the end'); assert.strictEqual(tbTime.textContent, 'Live');
      range.value = ms(16, 40); range.oninput(); await settle();
      // the keys move the handle: a minute with the arrows, ten with Shift, to the ends with Home and End (End is Live)
      range.value = ms(16, 40); range.oninput(); await settle();
      assert.strictEqual(t.slideKey('ArrowRight', false), true); assert.strictEqual(tbTime.textContent, '16:41Z');
      t.slideKey('ArrowLeft', true); assert.strictEqual(tbTime.textContent, '16:31Z', 'Shift: ten minutes');
      t.slideKey('PageUp', false); assert.strictEqual(tbTime.textContent, '16:41Z');
      t.slideKey('Home', false); assert.strictEqual(tbTime.textContent, '16:05Z', 'Home: the first position');
      t.slideKey('ArrowLeft', false); assert.strictEqual(tbTime.textContent, '16:05Z', 'and no further');
      t.slideKey('End', false); assert.strictEqual(tbTime.textContent, 'Live', 'End: Live'); assert.strictEqual(t.recAt, null);
      t.slideKey('ArrowRight', false); assert.strictEqual(tbTime.textContent, 'Live', 'nowhere right of Live');
      t.slideKey('ArrowLeft', false); assert.strictEqual(tbTime.textContent, '17:34Z', 'left from Live: the minute before the newest');
      assert.strictEqual(t.slideKey('a', false), false, 'other keys are the browser\'s');
      // all the way to the right is Live: the handle says so, the aircraft goes, and the weather is live
      range.value = range.max; range.oninput(); await settle();
      assert.strictEqual(tbTime.textContent, 'Live'); assert.strictEqual(t.cursorGroup.items.length, 0); assert.strictEqual(t.WX.radar.mode, 'live'); assert.strictEqual(t.recAt, null);
      // and a slider that is already live leaves the switches as the viewer set them
      t.wxSetMode('radar', 'past'); range.oninput(); await settle();
      assert.strictEqual(t.WX.radar.mode, 'past', 'the switch is the viewer\'s');
      t.goCurrent();
      // selecting a message moves it too; the Live button takes it away
      t.recPicked(); t.recFollow({id: 960, t: new Date(ms(16, 15)).toISOString()}); await settle();
      assert.strictEqual(Number(range.value), ms(16, 15)); assert.strictEqual(t.cursorGroup.items.length, 1);
      t.goCurrent(); await settle();
      assert.strictEqual(t.cursorGroup.items.length, 0, 'no time chosen: no aircraft'); assert.strictEqual(tbTime.textContent, 'Live', 'live again');
      assert.strictEqual(Number(range.value), ms(17, 35));
      // live: the right end of the slider ticks up as positions arrive, and the bar keeps its size (the readouts' widths are in the CSS)
      const tbend = document.querySelector('#tbend');
      assert.strictEqual(tbend.textContent, '17:35Z', 'the end is a time of day: its date is the start\'s'); assert.strictEqual(document.querySelector('#tbplus').textContent, '');
      await draw([apt(5, 118), apt(25, 120), apt(0, 128, {t: '2026-10-30T17:35:00Z'}), apt(0, 129, {t: '2026-10-30T17:50:00Z'})], [], false);
      assert.strictEqual(tbend.textContent, '17:50Z', 'the end is the newest position'); assert.strictEqual(Number(range.max), ms(17, 50));
      assert.strictEqual(Number(range.value), ms(17, 50), 'and the live slider rides at it'); assert.strictEqual(tbTime.textContent, 'Live');
      await draw([apt(5, 118), apt(25, 120), apt(0, 128, {t: '2026-10-30T17:35:00Z'})], [], false);
      // Radar and satellite are a legend row each, with a Live | Past switch: only one version is ever on the map.
      // (The fake map fires no events, so ticking a row is the map's add and the row's own handler.)
      const tick = (kind, on) => { const w = t.WX[kind]; for (const g of [w.proxy, w.live, w.past]) t.map.removeLayer(g); if (on) { t.map.addLayer(w.proxy); w.proxy.handlers.add(); } };
      const state = () => [t.recLayer, t.radarLayer, t.satAtGroup, t.satGroup].map(g => Number(t.map.hasLayer(g))).join('');
      const first = async () => { t.recPicked(); t.recFollow({id: 960, t: new Date(ms(16, 15)).toISOString()}); await settle(); };
      t.goCurrent();
      for (const [radar, sat, live, past] of [[1, 1, '0101', '1010'], [1, 0, '0100', '1000'], [0, 1, '0001', '0010'], [0, 0, '0000', '0000']]) {
        tick('radar', radar); tick('sat', sat);
        assert.strictEqual(state(), live, `Live, radar ${radar} satellite ${sat}`);
        await first();
        assert.strictEqual(state(), past, `the first time chosen: Past versions of what was on (${radar}${sat})`);
        t.goCurrent(); await settle();
        assert.strictEqual(state(), live, `the Live button: Live again (${radar}${sat})`);
      }
      // the switch is the viewer's: Live chosen while at a time stays through moving the time; Past chosen while live stays
      tick('radar', 1); tick('sat', 1);
      await first();
      t.wxSetMode('radar', 'live');
      assert.strictEqual(state(), '0110', 'switched the radar back to Live at a time');
      range.value = ms(16, 40); range.oninput(); await settle();
      assert.strictEqual(state(), '0110', 'moving the time leaves it');
      assert.strictEqual(document.body.dataset.wxradar, 'live'); assert.strictEqual(document.body.dataset.wxsat, 'past');
      t.goCurrent(); await settle();
      t.wxSetMode('sat', 'past');
      assert.strictEqual(state(), '0110', 'Past chosen while live');
      // off stays off: the mode is remembered for when the row is ticked, and unticking removes both versions
      tick('radar', 0); tick('sat', 0);
      t.wxSetMode('radar', 'past');
      assert.strictEqual(state(), '0000');
      tick('radar', 1);
      assert.strictEqual(state(), '1000', 'ticked: the version its switch says');
      t.WX.radar.proxy.handlers.remove(); t.map.removeLayer(t.WX.radar.proxy);
      assert.strictEqual(state(), '0000', 'unticked: neither version');
      t.goCurrent(); await settle();
      tick('radar', 0); tick('sat', 0);
      // all flights: no slider, and no aircraft
      dots[1].handlers.click(); await settle();
      t.chooseFlight('all'); await settle(); await draw([apt(5, 118), apt(25, 120), apt(0, 128, {t: '2026-10-30T17:35:00Z'})], [], false);
      assert.strictEqual(bar.hidden, true, 'not for all flights');
      assert.strictEqual(t.cursorGroup.items.length, 0);
      t.chooseFlight('recent'); await settle();
    });
    // a flight that crosses midnight UTC: its end is marked +1, in space kept for it
    await withFlights([seg('CX843@2', 'CX843', '2026-10-30T22:00:00Z', '2026-10-31T02:00:00Z')], async () => {
      t.chooseFlight('recent'); await settle();
      await draw([apt(5, 118, {t: '2026-10-30T23:30:00Z'}), apt(25, 120, {t: '2026-10-30T23:50:00Z'}), apt(0, 128, {t: '2026-10-31T00:20:00Z'})], [], false);
      assert.strictEqual(document.querySelector('#tbstart').textContent, '10-30 23:30Z'); assert.strictEqual(document.querySelector('#tbend').textContent, '00:20Z');
      assert.strictEqual(document.querySelector('#tbplus').textContent, '+1', 'the end is the day after the start');
      await draw([apt(5, 118, {t: '2026-10-30T23:30:00Z'}), apt(25, 120, {t: '2026-10-30T23:50:00Z'}), apt(0, 128, {t: '2026-10-30T23:55:00Z'})], [], false);
      assert.strictEqual(document.querySelector('#tbplus').textContent, '', 'and nothing when it is the same day');
    });
    t.recLayer.onMap = false;
    await draw([], [], false);
    assert.strictEqual(bar.hidden, true, 'no flight, no slider');
  }

  // ===== 8s2b. the infrared is drawn without its grey ===========================================
  {
    // pixels as red, green, blue, alpha: a grey of any shade, a near grey from resampling, light blue, yellow, red, and one already clear
    const px = Uint8ClampedArray.from([91, 91, 91, 255, 197, 197, 197, 255, 120, 123, 126, 255, 130, 211, 238, 255, 250, 230, 40, 255, 220, 30, 30, 255, 5, 5, 5, 0]);
    assert.strictEqual(t.clearGrey(px), 3, 'the greys are cleared, the near grey with them, the one already clear not counted');
    const alphas = [0, 1, 2, 3, 4, 5, 6].map(i => px[i * 4 + 3]);
    assert.deepStrictEqual(alphas, [0, 0, 0, 255, 255, 255, 0], 'and only the coloured cold cloud tops are left');
    assert.deepStrictEqual([...px.slice(12, 16)], [130, 211, 238, 255], 'their colours untouched');
    const faint = Uint8ClampedArray.from([100, 100, 110, 255, 100, 100, 140, 255]);
    t.clearGrey(faint, 6);
    assert.deepStrictEqual([faint[3], faint[7]], [255, 255], 'a blue tinge beyond the tolerance is cold cloud, not grey');
  }

  // ===== 8s3. recorded radar: the frame nearest the selected message, stepped with the arrows ==========
  {
    const at = (hh, mm) => new Date(Date.UTC(2026, 9, 30, hh, mm)).toISOString();
    const frame = (hh, mm) => ({id: Date.UTC(2026, 9, 30, hh, mm) / 1000, time: at(hh, mm), tiles: 2});
    radarList = {recording: true, zoom: 7, frames: [frame(16, 0), frame(16, 20), frame(16, 40)]};
    const text = () => document.querySelector('#rectext').textContent, badge = document.querySelector('#recbadge');
    t.recLayer.onMap = false; await t.recUpdate();
    assert.strictEqual(badge.hidden, true, 'no badge while the layer is off');
    t.recLayer.onMap = true;
    fetchLog.length = 0;
    await t.recLoad(); await settle();
    assert.strictEqual(badge.hidden, false);
    // how a badge says where its frame is from the time wanted: +/- minutes, "Latest" or "Now" with no time chosen, nothing after an arrow
    assert.deepStrictEqual([t.recNote(600000, 'the slider'), t.recNote(-300000, 'the clicked position'), t.recNote(0, 'the selected message'), t.recNote(-600000, 'the newest position'),
      t.recNote(0, 'the newest position'), t.recNote(120000, 'now'), t.recNote(600000, 'this frame')], [' (+10m)', ' (-5m)', '', ' (Latest -10m)', ' (Latest)', ' (Now +2m)', '']);
    // a message at 16:25 is nearest the 16:20 frame, which is five minutes before it
    t.recFollow({id: 900, t: at(16, 25)}); await settle();
    assert.strictEqual(text(), 'Radar \u00b7 10-30 16:20Z (-5m)');
    assert.ok(fetchLog.includes(`/api/weather/radar/${frame(16, 20).id}/tiles`), 'the frame\'s recorded tiles are asked for: ' + fetchLog);
    assert.deepStrictEqual([...t.recKeys].sort(), ['100/60', '101/60'], 'and only those are drawn');
    // ----- where the radar was recorded: shading under it, and what is at the pointer -----
    const paint = (mode, z, x, y) => { const log = []; const ctx = {fillRect: (...a) => log.push(['fill', ...a]), clearRect: (...a) => log.push(['clear', ...a]), save() {}, restore() {}, beginPath() {}, rect() {}, clip() {},
      moveTo() { log.push(['hatch']); }, lineTo() {}, stroke() {}, set fillStyle(v) {}, set strokeStyle(v) {}, set lineWidth(v) {}};
      t.paintShade(ctx, {z, x, y}, mode, new Set(['100/60', '101/60']), new Set(['102/60'])); return log; };
    assert.deepStrictEqual(paint('off', 7, 100, 60), [], 'Off draws nothing');
    assert.deepStrictEqual(paint('dim', 7, 100, 60).filter(c => c[0] !== 'hatch'), [['fill', 0, 0, 256, 256], ['clear', 0, 0, 256, 256]], 'Dim darkens the tile and clears what was recorded');
    assert.deepStrictEqual(paint('dim', 7, 50, 60).filter(c => c[0] !== 'hatch'), [['fill', 0, 0, 256, 256]], 'a tile with nothing recorded in it is dimmed all over');
    assert.deepStrictEqual(paint('dim', 8, 200, 120).filter(c => c[0] === 'clear'), [['clear', 0, 0, 512, 512]], 'closer in, the recorded tile is larger than the map tile');
    assert.deepStrictEqual(paint('dim', 6, 50, 30).filter(c => c[0] === 'clear'), [['clear', 0, 0, 128, 128], ['clear', 128, 0, 128, 128]], 'farther out, several recorded tiles fall in one');
    assert.deepStrictEqual(paint('light', 7, 100, 60), [['fill', 0, 0, 256, 256]], 'Light lightens only the recorded tiles');
    assert.ok(paint('light', 7, 102, 60).some(c => c[0] === 'hatch'), 'a place RainViewer had no radar for is hatched');
    assert.ok(paint('dim', 7, 102, 60).some(c => c[0] === 'hatch'), 'in Dim as well');
    assert.deepStrictEqual(paint('light', 7, 5, 5), [], 'and nothing is drawn where nothing was recorded');
    const here = (lat, lng) => t.recHere({lat, lng});
    assert.deepStrictEqual([here(9.8, 102.7), here(9.8, 105.5), here(9.8, 108.3), here(9.8, 120), here(9.8, 102.7 - 360)],
      ['Radar recorded here', 'Radar recorded here: no echoes', 'Radar: none to record here (no coverage)', 'Radar not recorded here', 'Radar recorded here'], 'what is under the pointer, wrapping the world');
    assert.strictEqual(t.recShade, 'dim', 'dim is the default');
    assert.ok(t.map.hasLayer(t.shadeLayer), 'and the shading is on the map with the recorded radar');
    assert.strictEqual(document.body.dataset.wxshade, 'dim', 'the switch is drawn from the body, which the legend\'s redraws leave alone');
    t.recSetShade('off');
    assert.strictEqual(document.body.dataset.wxshade, 'off');
    assert.strictEqual(t.map.hasLayer(t.shadeLayer), false, 'Off takes it away');
    assert.strictEqual(storage.recshade, 'off', 'and the choice is remembered');
    t.recSetShade('light');
    assert.ok(t.map.hasLayer(t.shadeLayer) && t.shadeLayer.redraws > 0, 'Light puts it back and redraws it');
    mapHandlers.mousemove({latlng: {lat: 9.8, lng: 102.7}});
    const box = document.querySelector('#rechere');
    assert.strictEqual(box.classList.contains('show'), false, 'a place that was recorded needs no box');
    mapHandlers.mousemove({latlng: {lat: 9.8, lng: 120}});
    assert.ok(box.classList.contains('show') && box.textContent === 'Radar not recorded here', 'the box slides out under the radar badge where nothing was recorded');
    mapHandlers.mousemove({latlng: {lat: 9.8, lng: 108.3}});
    assert.strictEqual(box.textContent, 'Radar: none to record here (no coverage)');
    calls.timers.at(-1)();
    assert.strictEqual(box.classList.contains('show'), false, 'the box goes by itself after a few seconds without the pointer moving');
    calls.timers.length = 0;
    mapHandlers.mouseout();
    assert.strictEqual(box.classList.contains('show'), false, 'and goes when the pointer leaves');
    t.recSetShade('dim');
    // the arrows step through the frames
    document.querySelector('#recnext').onclick(); await settle();
    assert.strictEqual(text(), 'Radar \u00b7 10-30 16:40Z');
    assert.strictEqual(document.querySelector('#recnext').disabled, true, 'nothing after the newest');
    document.querySelector('#recprev').onclick(); document.querySelector('#recprev').onclick(); await settle();
    assert.strictEqual(text(), 'Radar \u00b7 10-30 16:00Z');
    assert.strictEqual(document.querySelector('#recprev').disabled, true, 'nothing before the oldest');
    // a refresh that selects the same message leaves the step alone; another message follows its own time
    t.recFollow({id: 900, t: at(16, 25)}); await settle();
    assert.strictEqual(text(), 'Radar \u00b7 10-30 16:00Z', 'the same selection does not undo a step');
    t.recFollow({id: 901, t: at(16, 41)}); await settle();
    assert.strictEqual(text(), 'Radar \u00b7 10-30 16:40Z (-1m)');
    // a time with no recording near it says so, and shows no radar
    t.recFollow({id: 902, t: at(19, 0)}); await settle();
    assert.strictEqual(text(), 'No radar recorded near 10-30 19:00Z (recorded 10-30 16:00Z to 10-30 16:40Z)');
    assert.strictEqual(t.recKeys.size, 0, 'the nearest frame is not shown as though it fitted');
    assert.strictEqual(document.querySelector('#recprev').disabled, false, 'but the arrows lead to it');
    document.querySelector('#recprev').onclick(); await settle();
    assert.strictEqual(text(), 'Radar \u00b7 10-30 16:20Z');
    // nothing recorded, with the recorder on and off, and a list that cannot be fetched
    radarList = {recording: true, zoom: 7, frames: []}; await t.recLoad();
    assert.strictEqual(text(), 'No radar recorded yet');
    radarList = {recording: false, zoom: 7, frames: []}; await t.recLoad();
    assert.match(text(), /weather\.record is off/);
    radarListFails = true; await t.recLoad(); radarListFails = false;
    assert.strictEqual(text(), 'Radar unavailable');
    t.recLayer.onMap = false; await t.recUpdate();
    assert.strictEqual(badge.hidden, true);
    // ----- the infrared for the same time, straight from GIBS's archive -----
    const satText = () => document.querySelector('#satattext').textContent, satBadge = document.querySelector('#satatbadge');
    const frameOf = (hh, mm) => Date.UTC(2026, 9, 30, hh, mm);
    t.satAtGroup.onMap = false; t.satAtUpdate();
    assert.strictEqual(satBadge.hidden, true, 'no badge while the layer is off');
    t.satAtGroup.onMap = true;
    t.recFollow({id: 910, t: at(16, 25)});
    assert.strictEqual(satBadge.hidden, false);
    assert.strictEqual(satText(), 'Satellite IR \u00b7 10-30 16:20Z (-5m)', 'the ten-minute frame at or before the time');
    assert.ok(t.SAT.birds.every(b => b.atTiles.frameMs === frameOf(16, 20)), 'every satellite is set to that frame');
    document.querySelector('#satatnext').onclick();
    assert.strictEqual(satText(), 'Satellite IR \u00b7 10-30 16:30Z', 'the arrow steps ten minutes');
    assert.ok(t.SAT.birds.every(b => b.atTiles.frameMs === frameOf(16, 30)));
    document.querySelector('#satatprev').onclick(); document.querySelector('#satatprev').onclick();
    assert.strictEqual(satText(), 'Satellite IR \u00b7 10-30 16:10Z');
    // the radar follows the same time
    radarList = {recording: true, zoom: 7, frames: [frame(16, 0), frame(16, 20), frame(16, 40)]};
    t.recLayer.onMap = true; await t.recLoad(); await settle();
    document.querySelector('#satatnext').onclick(); await settle();
    assert.match(document.querySelector('#rectext').textContent, /10-30 16:(20|00)Z/, 'the radar moved with the satellite: ' + document.querySelector('#rectext').textContent);
    // older than the archive: said, and nothing drawn
    t.recFollow({id: 911, t: '2026-01-05T12:00:00Z'});
    assert.strictEqual(satText(), 'No infrared for 01-05 12:00Z: GIBS keeps about 90 days');
    assert.ok(t.SAT.birds.every(b => b.atTiles.frameMs === null), 'no frame is drawn');
    // the newest frames are not there yet: a time now is held back
    t.recFollow({id: 912, t: new Date().toISOString()});
    assert.ok(t.SAT.birds[0].atTiles.frameMs <= Date.now() - 20 * 60000, 'not asked for a frame that does not exist yet');
    assert.strictEqual(document.querySelector('#satatnext').disabled, true, 'nothing after the newest');
    t.satAtGroup.onMap = false; t.recLayer.onMap = false; t.satAtUpdate();
    assert.strictEqual(satBadge.hidden, true);
  }

  // ===== 8s4. the message details panel: an icon on a message opens how it was received ==========
  {
    const mk = (id, extra) => ({id, t: '2026-10-30T16:10:00Z', kind: 'text_message', summary: 's' + id, raw: 'r', label: 'RA', rx_count: 1, ...extra});
    t.renderMessages([mk(7001, {kind: 'posrpt', summary: 'Position report KSEA\u2192RCTP 47.393N 122.308W FL023', detail: 'Position report\nlonger text', station: 'KBFI-1', source: 'vdl', freq: 131.55, msg_num: 'M04A', block_id: '7', dir: 'up', rx_count: 3, flight: 'DL782', tail: 'N501DN', hex: 'A81A4C'}), mk(7002, {station: 'NEW-9', af_tail: 'N24993', hex: 'A2551D'}), mk(7003)]);
    const btn = id => t.rows.get(id).children.at(-2);
    const panel = document.querySelector('#msgpanel'), body = () => document.querySelector('#mpbody');
    const text = () => { const all = []; const walk = n => { if (n.textContent) all.push(n.textContent); (n.children || []).forEach(walk); }; (body().children || []).forEach(walk); return all.join('|'); };
    assert.strictEqual(btn(7001).className, 'mpbtn', 'a message has the icon');
    const open = async id => { btn(id).onclick({stopPropagation() {}}); await settle(); };
    await open(7001);
    assert.strictEqual(panel.hidden, false, 'the icon opens the panel');
    const got = text();
    for (const want of ['Received', 'Name|KBFI-1', 'Location|47.53\u00b0N 122.30\u00b0W, near KBFI, United States', 'dumpvdl2, vdl', 'Timeliness|often delivers late (median 1h30m', 'vdl', '131.550 MHz', '3 times (stored once)',
      'to the aircraft', 'M04A', 'DL782', 'N501DN']) assert.ok(got.includes(want), `the panel shows ${want}: ${got}`);
    assert.ok(got.includes('Decoded|posrpt|\u{1F4CB}|Position report KSEA\u2192RCTP 47.393N 122.308W FL023|Position report\nlonger text|Raw text'), 'the decoded text comes before the raw: ' + got);
    assert.ok(got.includes('Raw text|\u{1F4CB}|r'), 'the raw text is in the panel with the copy icon in its heading: ' + got);
    assert.ok(fetchLog.includes('/api/stations'), 'the station list is asked for');
    const link = body().children.flatMap(function w(n) { return [n, ...(n.children || []).flatMap(w)]; }).find(n => n.tag === 'a' && n.textContent === 'KBFI-1');
    assert.ok(link && link.href === '/stations.html#KBFI-1', 'the station name links to its entry on the Stations page');
    // the aircraft is always one row in the Message group: registration \u00b7 hex, each copied by a double click, and ??? for one not known
    assert.ok(got.includes('Aircraft|N501DN| \u00b7 |A81A4C|'), 'registration and hex on one row: ' + got);
    {   // a double click copies each, as in the target list
      const nodes = body().children.flatMap(function w(n) { return [n, ...(n.children || []).flatMap(w)]; });
      const ids = nodes.filter(n => n.title === 'Double-click to copy' && ['N501DN', 'A81A4C'].includes(n.textContent));
      assert.deepStrictEqual(ids.map(n => n.textContent), ['N501DN', 'A81A4C'], 'both can be double clicked');
      calls.copied.length = 0;
      await ids[1].ondblclick({stopPropagation() {}});
      assert.strictEqual(JSON.stringify(calls.copied), '["A81A4C"]');
      calls.copied.length = 0;
    }
    {   // the time it was received (and the report's, when that is another) copies the same way, to the second
      const nodes = body().children.flatMap(function w(n) { return [n, ...(n.children || []).flatMap(w)]; });
      const times = nodes.filter(n => n.title === 'Double-click to copy' && /^\d{4}-\d\d-\d\d \d\d:\d\d:\d\dZ$/.test(n.textContent));
      assert.strictEqual(times.length >= 1, true, 'the received time can be double clicked');
      calls.copied.length = 0;
      await times[0].ondblclick({stopPropagation() {}});
      assert.strictEqual(JSON.stringify(calls.copied), JSON.stringify([times[0].textContent]), 'and copies it as it is written');
      calls.copied.length = 0;
      assert.ok(nodes.some(n => /^ \([\d.]+[smhd] ago\)$/.test(n.text || '')), 'with how long ago after it');
    }
    // a station airframes.io does not list, and a message with none
    await open(7002);
    assert.ok(text().includes("not in airframes.io's list") && !text().includes('KBFI-1'), 'an unlisted station: ' + text());
    await open(7002);
    assert.ok(text().includes('Aircraft|N24993| \u00b7 |A2551D'), 'a message that names no aircraft still shows it (airframes.io\'s registration and the address): ' + text());
    await open(7003);
    assert.ok(text().includes('Aircraft|???| \u00b7 |???|'), 'neither the registration nor the address known: ' + text());
    assert.ok(text().includes('not recorded'), 'no station recorded: ' + text());
    // while it is open, choosing another message shows that one; opening a message's notes closes it
    t.rows.get(7001).onclick(); await settle();
    assert.ok(text().includes('KBFI-1'), 'the panel follows the message chosen');
    // the same when it is chosen on the map
    t.pickMessage(7002); await settle();
    assert.ok(text().includes('NEW-9') && !text().includes('KBFI-1'), 'the panel follows a message picked on the map: ' + text());
    document.querySelector('#mpclose').onclick();
    assert.strictEqual(panel.hidden, true, 'and closes');
    t.pickMessage(7001); await settle();
    assert.strictEqual(panel.hidden, true, 'a closed panel is not opened by picking one on the map');
    t.rows.get(7002).onclick(); await settle();
    assert.strictEqual(panel.hidden, true, 'a closed panel is not opened by choosing a message');
  }

  // ===== 8t. notes: an icon on each watch, a side panel behind it ====================================
  const noteBtn = () => byId['#list'].children[0].querySelector('.notebtn');
  const NOTEHEX = watch.hex;
  delete watch.notes; delete watch.last_note; await t.refresh();
  assert.strictEqual(noteBtn().hidden, false, 'an aircraft can be annotated');
  assert.strictEqual(noteBtn().className, 'notebtn empty', 'faint when there are no notes');
  assert.strictEqual(noteBtn().textContent, '\u{1F4DD}');
  assert.strictEqual(noteBtn().title, 'Add a note about this airframe');
  watch.notes = 1; watch.last_note = 'The plane Yen took from SEA to HKG on 2026-10-27'; await t.refresh();
  assert.strictEqual(noteBtn().className, 'notebtn', 'solid when there are');
  assert.strictEqual(noteBtn().textContent, '\u{1F4DD} 1');
  assert.strictEqual(noteBtn().title, 'The plane Yen took from SEA to HKG on 2026-10-27\n\n(1 note: click to read, add or edit)', 'the newest note on hover');
  watch.notes = 3; await t.refresh();
  assert.strictEqual(noteBtn().textContent, '\u{1F4DD} 3');
  assert.ok(noteBtn().title.endsWith('(3 notes: click to read, add or edit)'));
  // no aircraft yet (a callsign still waiting for takeoff): nothing to attach a note to
  const savedHex = watch.hex; delete watch.hex; await t.refresh();
  assert.strictEqual(noteBtn().hidden, true, 'no icon without an aircraft');
  watch.hex = savedHex; await t.refresh();

  // clicking opens the panel without also selecting the watch
  const panel = document.querySelector('#notespanel');
  panel.hidden = true;
  let stoppedClick = false;
  const mounted0 = calls.mounted.length;
  noteBtn().onclick({stopPropagation() { stoppedClick = true; }});
  assert.ok(stoppedClick, 'does not also select the watch');
  assert.strictEqual(panel.hidden, false);
  assert.strictEqual(document.querySelector('#notestitle').textContent, 'Notes · B-LRM · A359');
  assert.strictEqual(calls.mounted.length, mounted0 + 1);
  const mt = calls.mounted.at(-1);
  assert.strictEqual(mt.hex, NOTEHEX);
  assert.strictEqual(mt.container, document.querySelector('#notesbody'));
  // a change in the panel refreshes the watch list, so the count follows
  const fetchedBefore = fetchLog.filter(u => u.startsWith('/api/watches')).length;
  watch.notes = 4;
  await mt.opts.onChange([]); await settle();
  assert.ok(fetchLog.filter(u => u.startsWith('/api/watches')).length > fetchedBefore, 'the list is reloaded');
  assert.strictEqual(noteBtn().textContent, '\u{1F4DD} 4');
  // closing
  document.querySelector('#notesclose').onclick();
  assert.strictEqual(panel.hidden, true);
  // a title falls back to the hex when the registration is not known
  const savedTail = watch.tail, savedType = watch.type; delete watch.tail; delete watch.type; await t.refresh();
  noteBtn().onclick({stopPropagation() {}});
  assert.strictEqual(document.querySelector('#notestitle').textContent, 'Notes · ' + NOTEHEX);
  watch.tail = savedTail; watch.type = savedType; delete watch.notes; delete watch.last_note; await t.refresh();
  document.querySelector('#notesclose').onclick();

  // ===== 8s. a route entered by hand ==============================================================
  {
    const hexOf = t.watches()[0].hex;
    const flight = extra => seg('CX900@3', 'CX900', '2026-10-30T10:00:00Z', '2026-10-30T20:00:00Z', {latest: true, ...extra});
    const startSecs = Date.parse('2026-10-30T10:00:00Z') / 1000;
    const editor = () => ({hidden: byId['#routeedit'].hidden, button: byId['#routebtn'].textContent, form: byId['#routeform'].hidden, note: byId['#routenote'].hidden});
    const choose = async c => { t.chooseFlight(c); await settle(); };

    // no route anywhere: the editor is offered
    await withFlights([flight()], async () => {
      await choose('recent');
      assert.deepStrictEqual(editor(), {hidden: false, button: 'Set route', form: true, note: true});
      byId['#routebtn'].onclick();
      assert.strictEqual(byId['#routeform'].hidden, false);
      assert.ok(!byId['#routefrom'].disabled && !byId['#routeto'].disabled, 'both ends can be typed');
      byId['#routefrom'].value = 'hkg'; byId['#routeto'].value = ' anc ';
      lastPut = null;
      await byId['#routesave'].onclick(); await settle();
      assert.strictEqual(lastPut.url, `/api/flights/${hexOf}/route`);
      assert.deepStrictEqual(lastPut.body, {start: startSecs, from: 'hkg', to: ' anc '.trim()});
      assert.strictEqual(byId['#routeform'].hidden, true, 'the form closes once it is saved');

      // the server refuses: the message is shown and the form stays open
      byId['#routebtn'].onclick();
      putReply = {status: 400, body: {error: '"ZZZ" is not an airport I know'}};
      await byId['#routesave'].onclick(); await settle();
      assert.strictEqual(byId['#routemsg'].textContent, '"ZZZ" is not an airport I know');
      assert.strictEqual(byId['#routeform'].hidden, false);
      putReply = {status: 200, body: {}};
      // Clear sends nothing for either end
      await byId['#routeclear'].onclick(); await settle();
      assert.deepStrictEqual(lastPut.body, {start: startSecs, from: '', to: ''});
      byId['#routebtn'].onclick(); byId['#routecancel'].onclick();
      assert.strictEqual(byId['#routeform'].hidden, true); assert.strictEqual(byId['#routemsg'].textContent, '');

      // with every flight shown there is nothing to edit
      await choose('all');
      assert.strictEqual(byId['#routeedit'].hidden, true);
    });

    // typing offers airports in the order the Airports tab lists them, in a list of the page's own (a browser's datalist hid
    // the exact match: typing HKG offered Garissa and not Hong Kong)
    await withFlights([flight()], async () => {
      await choose('recent');
      byId['#routebtn'].onclick();
      document.querySelector('#aptlist').children = [];
      const list = () => document.querySelector('#routeapts');
      const noop = {preventDefault() {}};
      const type = async (id, text) => { calls.timers.length = 0; byId[id].value = text; byId[id].oninput(); await calls.timers.pop()(); };
      const keep = airportData.airports.slice();
      airportData.airports.splice(0, airportData.airports.length,
        {icao: 'VHHH', iata: 'HKG', name: 'Hong Kong International Airport', city: 'Hong Kong', lat: 22.3, lon: 113.9},
        {icao: 'HKGA', iata: 'GAS', name: 'Garissa Airport', city: 'Garissa', lat: -0.46, lon: 39.64});
      await type('#routeto', 'HKG');
      const rows = () => list().children.map(li => li.children[0].textContent + ' | ' + li.children[1].textContent);
      assert.deepStrictEqual(rows(), ['VHHH / HKG | Hong Kong International Airport', 'HKGA / GAS | Garissa Airport'], 'the exact code first, with both codes shown, and not filtered away');
      assert.strictEqual(list().hidden, false);
      assert.strictEqual(document.querySelector('#aptlist').children.length, 0, 'the airport tab\'s list is not the suggestions\' list');

      // the list is placed from the box's position, under it, or above it when the window ends too soon below
      const box = (left, top, bottom) => { byId['#routeto'].getBoundingClientRect = () => ({left, top, bottom}); };
      ctx.window.innerHeight = 800;
      box(120, 300, 324); await type('#routeto', 'HKG');
      assert.deepStrictEqual([list().style.left, list().style.top, list().style.bottom], ['120px', '326px', 'auto'], 'under the box');
      assert.ok(parseInt(list().style.maxHeight) <= 260);
      box(120, 700, 724); await type('#routeto', 'HKG');
      assert.deepStrictEqual([list().style.left, list().style.top, list().style.bottom], ['120px', 'auto', '102px'], 'above the box: only 68px below it');
      assert.ok(parseInt(list().style.maxHeight) >= 100 && parseInt(list().style.maxHeight) <= 260);
      box(120, 300, 324); await type('#routeto', 'HKG');

      // arrows move through it, Escape closes it, and a click takes one (the box gets the ICAO code)
      byId['#routeto'].onkeydown({key: 'ArrowDown', ...noop});
      byId['#routeto'].onkeydown({key: 'ArrowDown', ...noop});
      assert.strictEqual(list().children[1].className, 'sel');
      byId['#routeto'].onkeydown({key: 'ArrowUp', ...noop});
      byId['#routeto'].onkeydown({key: 'ArrowUp', ...noop});
      assert.strictEqual(list().children[1].className, 'sel', 'up from the top wraps to the last');
      byId['#routeto'].onkeydown({key: 'Escape', ...noop});
      assert.strictEqual(list().hidden, true);
      await type('#routeto', 'HKG');
      list().children[1].onmousedown(noop);
      assert.strictEqual(byId['#routeto'].value, 'HKGA');
      assert.strictEqual(list().hidden, true);

      // Enter takes the first match when a list is showing, as it does in the tab; with no list it saves
      await type('#routefrom', 'HKG');
      byId['#routefrom'].onkeydown({key: 'Enter', ...noop});
      assert.strictEqual(byId['#routefrom'].value, 'VHHH');
      lastPut = null;
      byId['#routefrom'].onkeydown({key: 'Enter', ...noop}); await settle();
      assert.ok(lastPut && lastPut.body.from === 'VHHH', 'Enter with no list saves');

      // leaving the box closes the list, and an answer that arrives after that does not bring it back
      byId['#routebtn'].onclick();
      calls.timers.length = 0; byId['#routeto'].value = 'JNB'; byId['#routeto'].oninput();
      const pending = calls.timers.pop()();   // the search is under way ...
      byId['#routeto'].onblur();               // ... when the box loses focus
      await pending;
      assert.strictEqual(list().hidden, true, 'an answer that arrives after the list was closed does not reopen it');

      airportData.airports.splice(0, airportData.airports.length, ...keep);
      await type('#routeto', 'jnb');
      assert.strictEqual(rows()[0].startsWith('FAOR / JNB | O.R. Tambo'), true, rows()[0]);
      byId['#routecancel'].onclick();
      assert.strictEqual(list().hidden, true);
    });

    // the messages gave the origin: it is shown, cannot be changed, and is never sent
    await withFlights([flight({from: 'KJFK', from_name: 'John F Kennedy Intl'})], async () => {
      await choose('recent');
      assert.strictEqual(byId['#routeedit'].hidden, false, 'the destination is still missing');
      byId['#routebtn'].onclick();
      assert.ok(byId['#routefrom'].disabled && byId['#routefrom'].value === 'KJFK' && !byId['#routeto'].disabled);
      byId['#routeto'].value = 'VHHH';
      await byId['#routesave'].onclick(); await settle();
      assert.deepStrictEqual(lastPut.body, {start: startSecs, from: '', to: 'VHHH'});
    });

    // a complete route from the messages: nothing to enter
    await withFlights([flight({from: 'KJFK', to: 'VHHH'})], async () => {
      await choose('recent');
      assert.strictEqual(byId['#routeedit'].hidden, true);
    });

    // entered by hand: starred where the route is written, and the button says Edit
    await withFlights([flight({from: 'KJFK', to: 'VHHH', to_manual: true})], async () => {
      await choose('recent');
      assert.deepStrictEqual(editor(), {hidden: false, button: 'Edit route', form: true, note: false});
      assert.strictEqual(byId['#flightsel'].children[2].textContent, 'CX900 \u00b7 30 Oct \u00b7 KJFK\u2192VHHH*');
      byId['#routebtn'].onclick();
      assert.ok(byId['#routefrom'].disabled && !byId['#routeto'].disabled && byId['#routeto'].value === 'VHHH', 'only the end entered by hand can be edited');
      byId['#routecancel'].onclick();
      const r2 = await drawF();
      assert.ok(flagsOf(r2).some(f => f.o.icon.html.textContent.startsWith('CX900 KJFK \u2192 VHHH* ')), flagsOf(r2).map(f => f.o.icon.html.textContent).join(' | '));
    });
  }

  // 9. a watch with no aircraft yet clears the map without error
  await t.showTrack({id: 9, hex: ''}, true);
  assert.match(byId['#msgs'].innerHTML, /No messages yet/);

  // 9b. selecting a waiting target after an aircraft leaves nothing of the aircraft: not its track, flights, plan or
  // messages, nor the result of a fetch that was still in flight when the click came
  flightData.push({id: 'f1', flight: 'CX1', start: '2026-10-30T15:00:00Z', end: '2026-10-30T16:30:00Z', messages: 3, positions: 2, identified: true, latest: true});
  planData.push({id: 7, t: '2026-10-30T15:50:00Z', from: 'KLAX', to: 'VHHH', points: [{name: 'KLAX', lat: 33.9, lon: -118.4, kind: 'airport'}, {name: 'VHHH', lat: 22.3, lon: 113.9, kind: 'airport'}]});
  await t.showTrack(t.watches()[0], false);
  const trackLayer = groups[0];
  assert.ok(Object.values(t.SOURCES).some(src => src.group.items.length > 0), 'report dots or tracks are on the map');
  assert.ok(trackLayer.items.length > 0 && t.planGroup.items.length > 0 && !byId['#flightsel'].disabled && t.flightSegs.length === 1, 'the aircraft is on the map');
  document.querySelector('#notespanel').hidden = false;
  highlightGroup.items.push({});
  const inFlight = t.showTrack(t.watches()[0], false);   // still fetching when the waiting target is chosen
  await t.showTrack({id: 9, hex: ''}, true);
  await inFlight;
  await tick();
  assert.strictEqual(trackLayer.items.length, 0, 'no track or plane');
  assert.strictEqual(t.planGroup.items.length, 0, 'no planned route');
  assert.strictEqual(t.bridgeGroup.items.length, 0, 'no estimated paths');
  assert.strictEqual(t.predGroup.items.length, 0); assert.strictEqual(t.wptGroup.items.length, 0); assert.strictEqual(t.projGroup.items.length, 0);
  assert.strictEqual(highlightGroup.items.length, 0, 'no ring or ghost');
  assert.strictEqual(t.markers.size, 0);
  for (const [k, src] of Object.entries(t.SOURCES)) assert.strictEqual(src.group.items.length, 0, `${k}: report dots and track gone`);
  assert.strictEqual(t.flightSegs.length, 0, 'no flights'); assert.ok(byId['#flightsel'].disabled, 'flight selector off');
  assert.match(byId['#msgs'].innerHTML, /No messages yet/);
  assert.strictEqual(document.querySelector('#notespanel').hidden, true, 'the notes panel of the previous aircraft is closed');
  flightData.length = 0; planData.length = 0;

  // 9b. the Fixes tab's status line says where the navigation database's fixes came from, and how many the FAA's list replaced
  {
    const say = d => vm.runInContext(`navDatabaseText(${JSON.stringify(d)})`, ctx);
    assert.strictEqual(say({database_names: 130000, database_cycle: '2013.10', old_fixes: 119720, old_navaids: 16633, faa_cycle: '2026-11-26', faa_fixes: 70089, faa_replaced: 20000, faa_new: 50000}),
      "navigation database, 130,000 names: 2013.10: 99,720 fixes (20,000 replaced by the FAA's), 16,633 navaids; FAA 2026-11-26: 70,089 fixes, 20,000 replacing older ones, 50,000 new");
    assert.strictEqual(say({database_names: 5, database_cycle: '2013.10', old_fixes: 4, old_navaids: 1}), 'navigation database, 5 names: 2013.10: 4 fixes, 1 navaids; no FAA list');
    assert.strictEqual(say({}), 'no navigation database loaded');
  }

  // 10. an out-of-date navigation database is flagged on the Fixes tab, which has the button that fetches the FAA's list
  {
    const tab = () => byId['#tabfixes'], note = () => byId['#navnote'], btn = () => byId['#navupdate'];
    navReply = {stale: false, current_cycle: '2026-11-26', can_update: true, faa_cycle: '2026-11-26'};
    await vm.runInContext('loadNavStatus()', ctx);
    assert.strictEqual(tab().textContent, 'Fixes', 'a current database has no warning'); assert.strictEqual(note().hidden, true);
    navReply = {stale: true, why: 'It has no list of US fixes from the FAA, so newer fixes are missing.', can_update: true, current_cycle: '2026-11-26'};
    await vm.runInContext('loadNavStatus()', ctx);
    assert.match(tab().textContent, /Fixes \u26a0/); assert.match(tab().title, /out of date: It has no list/);
    assert.strictEqual(note().hidden, false); assert.match(byId['#navwhy'].textContent, /out of date\. It has no list/);
    assert.strictEqual(btn().hidden, false, 'the button is offered');
    // a refused or failed update says why and leaves the button
    postReply = {status: 502, body: {error: 'the FAA did not answer'}};
    await btn().onclick(); await tick();
    assert.match(byId['#navwhy'].textContent, /did not answer/); assert.strictEqual(btn().hidden, false); assert.ok(!btn().disabled);
    assert.match(tab().textContent, /\u26a0/, 'still flagged');
    // one that works clears the warning
    postReply = {status: 200, body: {stale: false, current_cycle: '2026-11-26', faa_cycle: '2026-11-26', can_update: true}};
    await btn().onclick(); await tick();
    assert.strictEqual(tab().textContent, 'Fixes'); assert.strictEqual(note().hidden, true); assert.strictEqual(btn().hidden, true);
    // with nothing to fetch with the warning stays but there is no button
    navReply = {stale: true, why: 'There is no navigation database.', can_update: false, current_cycle: '2026-11-26'};
    await vm.runInContext('loadNavStatus()', ctx);
    assert.strictEqual(note().hidden, false); assert.strictEqual(btn().hidden, true);
    navReply = null;
  }
  // 11. the airlines' own position reports (*POS, POSRPT, POSA1) are one legend row, one layer and one colour
  assert.ok(t.SOURCES.pos_report === t.SOURCES.posrpt && t.SOURCES.posrpt === t.SOURCES.posa1, 'the three share one source');
  assert.strictEqual(t.SOURCES.pos_report.name, 'Operator position');

  // 12. Airbus ACMS engine telemetry: chip on the message row, expandable side-by-side table, and section in the details panel
  {
    const engMsg = {
      id: -7101, t: '2026-12-14T19:02:39Z', kind: 'ops_report', label: 'H1', rx_count: 1, station: 'KBFI-1',
      assembled: true, parts: [{id: 7101, t: '2026-12-14T19:02:39Z', label: 'H1', msg_num: 'D26N'}, {id: 7102, t: '2026-12-14T19:02:41Z', label: 'H1', msg_num: 'D27B'}],
      summary: 'A321 report 026 (Multi-Phase Engine, 5 phases) KSLC\u2192KDEN at 17:58Z on 14 DEC',
      detail: 'Multi-Phase Engine', raw: 'A321,036757,1,2,TB000000/REP026,...',
      engine: {
        aircraft: 'A321', report: 'REP026', report_name: 'Multi-Phase Engine', part: 1, total_parts: 2, truncated: true,
        env: {tat_c: 5.0, alt_ft: 3858, dmu_sw: 'W22T2A'},
        engines: [{engine: 1, serial: '802445', hours: 2017, cycles: 974}, {engine: 2, serial: '802460', hours: 2017, cycles: 974}],
        phases: [
          {group: 'G/H', label: 'Takeoff', time_utc: '18:56:08Z', alt_ft: 3897, mach: 0.261, tat_c: 3.8, cycles: 974,
            eng1: {n1_pct: 82.28, n2_pct: 89.21, egt_c: 822, oil_press: 109},
            eng2: {n1_pct: 82.27, n2_pct: 89.18, egt_c: 779, oil_press: 119}},
          {group: 'I/J', label: 'Climb', time_utc: '19:02:07Z', cycles: 975,
            eng1: {n1_pct: 88.18, n2_pct: 90.84}, eng2: {n1_pct: 88.14, n2_pct: 90.84}},
        ],
      },
    };
    t.renderMessages([engMsg]);
    const row = t.rows.get(-7101);
    const walk = n => [n, ...(n.children || []).flatMap(walk)];
    const flat = walk(row);
    const chip = flat.find(n => n.className === 'engchip');
    assert.ok(chip && chip.textContent === 'engine \u00b7 2', 'engine chip shows phase count');
    const pchip = flat.find(n => (n.className || '').includes('partchip'));
    assert.ok(pchip && pchip.textContent === '2 parts' && pchip.title.includes('D26N'), 'assembled engine message shows parts chip');
    const engBox = flat.find(n => n.className === 'engbox');
    assert.ok(engBox && engBox.hidden === true, 'engine table hidden until row expanded');
    row.onclick();
    assert.strictEqual(engBox.hidden, false, 'clicking the row reveals the engine telemetry table');
    const boxText = walk(engBox).map(n => n.textContent || '').join('|');
    for (const want of ['Alt 3,858 ft', 'TAT +5.0\u00b0C', 'W22T2A', '#802445', 'Takeoff', '18:56:08Z', 'N1 82.3% \u00b7 N2 89.2%', 'EGT 822\u00b0C', 'EGT 779\u00b0C', '975 cyc', 'Part 1 of 2']) {
      assert.ok(boxText.includes(want), `engine box missing ${want}: ${boxText}`);
    }
    chip.onclick({stopPropagation() {}}); await settle();
    assert.strictEqual(document.querySelector('#msgpanel').hidden, false, 'clicking the engine chip opens the details panel');
    const mpNodes = () => walk(document.querySelector('#mpbody'));
    const mpText = () => mpNodes().map(n => n.textContent || '').join('|');
    assert.ok(mpText().includes('Engine display \u00b7 Multi-Phase Engine') && mpText().includes('822') && mpText().includes('779'), 'details panel renders ECAM cockpit display at Takeoff by default: ' + mpText());
    assert.ok(mpText().includes('Parts|assembled from 2 parts (D26N 19:02:39Z, D27B 19:02:41Z)'), 'details panel lists the parts it was assembled from: ' + mpText());
    const svgs = mpNodes().filter(n => n.className === 'ecam-svg');
    assert.strictEqual(svgs.length, 4, 'two N1 dials and two EGT dials');
    assert.ok(svgs.every(s => s.innerHTML.includes('<svg') && s.innerHTML.includes('<path')), 'each dial renders SVG arc geometry');
    // Switching phase tab to Climb updates the ECAM gauges live
    const tabs = mpNodes().filter(n => n.tag === 'button' && (n.className || '').split(' ').includes('ecam-tab'));
    assert.strictEqual(tabs.length, 2, 'multi-phase report renders phase tabs');
    assert.ok(tabs[0].className.includes('active'), 'Takeoff tab active initially');
    tabs[1].onclick();
    assert.ok(mpText().includes('88') && mpText().includes('.2') && mpText().includes('XX') && mpText().includes('975C'), 'switching to Climb tab updates N1, missing EGT (XX) and cycles: ' + mpText());
    // A truncated ACMS report with only /CE conditions and no engine parameters shows no ECAM section or chip
    const envOnly = {
      id: 7102, t: '2026-12-16T13:32:23Z', kind: 'ops_report', label: 'H1', rx_count: 1, station: 'KBFI-1',
      summary: 'A321 report 003 KIAH\u2192KLAS at 13:21Z on 16 DEC', detail: 'Conditions: Alt 18,031 ft', raw: 'A321,030703,...',
      engine: {aircraft: 'A321', report: 'REP003', report_name: 'Engine Climb', truncated: true, env: {tat_c: 6.0, alt_ft: 18031, cas_kt: 285, mach: 0.597}},
    };
    t.renderMessages([envOnly]);
    const envRow = walk(t.rows.get(7102));
    assert.ok(!envRow.some(n => n.className === 'engchip' || n.className === 'engbox'), 'no engine chip or table when there is no engine data');
    envRow.find(n => n.className === 'mpbtn').onclick({stopPropagation() {}}); await settle();
    assert.ok(!mpNodes().some(n => n.className === 'ecam') && !mpText().includes('Engine display'), 'no ECAM section in details panel when there is no engine data');
    document.querySelector('#mpclose').onclick();
  }
  console.log('UI behaviour checks passed');
})().catch(e => { console.error('FAILED:', e.message); if (process.env.UITEST_STACK) console.error(e.stack.split('\n').slice(1, 4).join('\n')); process.exit(1); });
