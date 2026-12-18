// Behaviour of the heard screen (static/heard.html), run under node against a fake DOM, a recording fake Leaflet and a model of the heard
// API. Run: node scripts/uitest-heard.js
const fs = require('fs'), vm = require('vm'), assert = require('assert'), path = require('path');
const html = fs.readFileSync(path.join(__dirname, '../internal/server/static/heard.html'), 'utf8');
const msgmap = ['common.js', 'notes.js', 'msgmap.js'].map(f => fs.readFileSync(path.join(__dirname, '../internal/server/static', f), 'utf8')).join('\n');   // loaded before the page's script, as the page does
const src = msgmap + '\n' + html.match(/<script>\n(\/\/ ---- the heard page[\s\S]*?)<\/script>/)[1];

class El {
  constructor(tag) { this.tag = tag; this.children = []; this.textContent = ''; this.className = ''; this.hidden = false; this.disabled = false; this.value = ''; this.title = ''; this.style = {}; this.classes = new Set(); this.classList = {toggle: (c, on) => { on ? this.classes.add(c) : this.classes.delete(c); }}; }
  append(...n) { this.children.push(...n); }
  scrollIntoView(o) { this.scrolled = o || true; }
  replaceChildren(...n) { this.children = n; }
}
const text = e => (e.textContent || '') + (e.children || []).map(text).join('');
const vis = e => e.hidden ? '' : (e.textContent || '') + (e.children || []).map(vis).join('');   // what is shown: not what is folded away
const all = (e, out = []) => { for (const c of e.children || []) { out.push(c); all(c, out); } return out; };
const NOW = Date.now();
const iso = ms => new Date(ms).toISOString();

const A = (o) => ({hex: 'A81A4C', tail: 'N621DN', flight: 'DL2915', type: 'B752', country: 'United States', first: iso(NOW - 8 * 60000), last: iso(NOW - 60000), messages: 4, kind: 'ops_report', summary: 'Weather observation', pos: null, ...o});
const P = (lat, lon, ago, source = 'message', o = {}) => ({lat, lon, t: iso(NOW - ago), source, ...o});
// ADS-B has it now; a message put it further back, and its trail runs from the one to the other
const MK = (id, ago, kind, o) => ({id, t: iso(NOW - ago), label: 'H1', kind, summary: kind + ' ' + id, ...o});
const PLACED = A({notes: 2, last_note: 'wing flex', marks: [
  MK(11, 480000, 'adsc', {lat: 40.0, lon: -105.5, alt_ft: 30000, gs: 450, trk: 90, summary: 'ADS-C report', wx: {dir: 270, kt: 80, temp_c: -52}, pos_t: iso(NOW - 480000)}),
  MK(12, 300000, 'cpdlc', {lat: 40.03, lon: -105.3, alt_ft: 31000, summary: 'CPDLC position report', suspect: ''}),
  MK(13, 250000, 'datis_request', {summary: 'D-ATIS arrival request for KDEN', airports: [{code: 'KDEN', name: 'Denver International', lat: 39.86, lon: -104.67, type: 'arrival'}]}),
  MK(14, 100000, 'fms_position', {lat: 40.08, lon: -105.0, summary: 'FMS position', suspect: 'impossible jump'}),
], pos: P(40.1, -104.9, 30000, 'adsb.lol', {alt_ft: 31000, track: 90, gs: 450}), msg_pos: P(40.0, -105.5, 480000, 'message', {alt_ft: 30000}),
  trail: [P(40.0, -105.5, 480000), P(40.05, -105.2, 200000, 'adsb.lol', {alt_ft: 31000, gs: 440, track: 90}), P(40.1, -104.9, 30000, 'adsb.lol')]});
const MSGPOS = A({type: 'B738', type_manual: true, marks: [MK(21, 600000, 'ops_report', {lat: 39.0, lon: -104.0, summary: 'Weather observation'})], hex: 'A6ED3B', tail: 'N123AB', flight: '', last: iso(NOW - 120000), pos: P(39.0, -104.0, 600000, 'message', {alt_ft: 12000}), msg_pos: P(39.0, -104.0, 600000, 'message', {alt_ft: 12000}), trail: [P(39.0, -104.0, 600000)]});
// one message position and an ADS-B one: no trail but the line between them is drawn
const TWO = A({marks: [MK(31, 900000, 'fms_position', {lat: 41, lon: -101, summary: 'FMS position'})], hex: 'A00002', tail: 'N2', flight: '', type: '', pos: P(41, -100, 20000, 'adsb.fi'), msg_pos: P(41, -101, 900000, 'message'), trail: [P(41, -101, 900000), P(41, -100, 20000, 'adsb.fi')]});
const NOPOS = A({hex: '762AD6', tail: '9V-SFQ', flight: '', type: '', country: 'Pakistan', last: iso(NOW - 240000), messages: 1, hex_mismatch: '9V-SFQ is a SG registration, but 762AD6 is in the block allocated to Pakistan (PK)'});
const HEXONLY = A({hex: 'ABCDEF', tail: '', flight: '', type: '', country: '', last: iso(NOW - 300000), messages: 2});
const M = (id, ago, o) => ({id, t: iso(NOW - ago), label: 'H1', kind: 'ops_report', summary: 'report ' + id, raw: 'RAW TEXT ' + id, station: 'OV-KEIK-VDL', source: 'vdl', freq: 136.65, level: -34, msg_num: 'M01A', block_id: '3', rx_count: 2, ...o});

function newWorld(setup) {
  const w = {byId: {}, calls: [], markers: [], intervals: [], cleared: [], timers: []};
  w.document = {querySelector: s => w.byId[s] ||= new El(s), createElement: t => new El(t), createTextNode: t => ({textContent: t, children: []}), hidden: false};
  w.body = {station: {ident: 'OV-KEIK-VDL', id: 237407385, lat: 39.97, lon: -105.09, airport: 'KEIK'}, minutes: 15, default_minutes: 15, options: [5, 10, 15, 30],
    asof: iso(NOW - 10000), aircraft: [PLACED, MSGPOS, NOPOS, HEXONLY, TWO].map(a => ({...a}))};
  w.msgs = {A81A4C: [M(1, 300000), M(2, 60000, {lat: 40.1, lon: -104.9, alt_ft: 31000, detail: 'DETAIL TWO', route_info: true})]};
  w.all = {A81A4C: [M(3, 3600000, {station: 'EB-LZIB'}), M(1, 300000), M(2, 60000)]};
  w.fail = null;
  w.fetch = async (url, opts = {}) => {
    const method = opts.method || 'GET';
    w.calls.push([method, url, opts.body ? JSON.parse(opts.body) : undefined]);
    const reply = (status, body) => ({status, ok: status < 400, statusText: 'x', json: async () => JSON.parse(JSON.stringify(body ?? null))});
    if (w.hang && (url === '/api/heard' || url.startsWith('/api/heard?'))) return new Promise(() => {});   // the server has not answered yet
    if (w.fail && url.startsWith('/api/heard') && !url.includes('/messages')) return reply(w.fail.code, {error: w.fail.error});
    let m;
    if (url.startsWith('/api/heard?') || url === '/api/heard') {
      const q = Number((url.match(/minutes=(\d+)/) || [])[1] || w.body.default_minutes);
      return reply(200, {...w.body, minutes: q});
    }
    if ((m = url.match(/^\/api\/heard\/([0-9A-F]{6})\/messages(\?all=1)?$/))) return reply(200, (m[2] ? w.all : w.msgs)[m[1]] || []);
    if (url === '/api/watches' && method === 'POST') {
      if (w.refuse) return reply(400, {error: w.refuse});
      const a = w.body.aircraft.find(x => x.hex === JSON.parse(opts.body).hex);
      if (a) a.watched = true;
      return reply(201, {id: 9});
    }
    return reply(404, {error: 'nf'});
  };
  const Layer = class { constructor(kind, ll, o) { this.kind = kind; this.ll = ll; this.o = o; this.h = {}; }
    addTo(g) { g.items.push(this); w.markers.push(this); return this; } bindTooltip(t) { this.tip = t; return this; } on(ev, fn) { this.h[ev] = fn; return this; } };
  const map = {hasLayer: g => !(w.off && w.off.has(g)), fits: [], views: [], pans: [], offscreen: false, getBounds() { return {pad: () => ({contains: () => !map.offscreen})}; }, panTo(ll) { this.pans.push(ll); }, setView(ll, z) { this.views.push([ll, z]); return this; }, fitBounds(b, o) { this.fits.push([b, o]); }};
  const L = {map: () => map, tileLayer: () => ({addTo() { return this; }}), divIcon: o => ({divIcon: true, ...o}),
    layerGroup: () => { const g = {items: [], addTo() { return this; }, clearLayers() { w.markers = w.markers.filter(m => !g.items.includes(m)); this.items = []; }}; return g; },
    marker: (ll, o) => new Layer('marker', ll, o), circleMarker: (ll, o) => new Layer('circle', ll, o), polyline: (ll, o) => new Layer('line', ll, o),
    control: {layers: (b, o) => { w.legend = o; return {addTo() { return this; }}; }}};
  w.map = map;
  if (setup) setup(w);
  const ctx = {document: w.document, fetch: (...a) => w.fetch(...a), L, console, Date, Math, Set, Map, JSON, Object, String, Number, Promise, Array,
    setInterval: (f, ms) => { w.intervals.push([f, ms]); return w.intervals.length; }, clearInterval: id => w.cleared.push(id),
    setTimeout: (f, ms) => { w.timers.push([f, ms]); return w.timers.length; }, clearTimeout: id => { if (id) w.timers[id - 1] = null; }, ...(w.ls ? {localStorage: w.ls} : {}), ...(w.location ? {location: w.location} : {})};
  vm.createContext(ctx);
  vm.runInContext(src, ctx);
  w.ctx = ctx;
  w.settle = async () => { for (let i = 0; i < 6; i++) await new Promise(r => setImmediate(r)); };
  return w;
}
const q = (w, id) => w.byId[id] ||= new El(id);
const rowsOf = (w, id) => q(w, id).children;
const planes = w => w.markers.filter(m => m.kind === 'marker' && m.o.icon.className === 'plane');
const icons = (w, cls) => w.markers.filter(m => m.kind === 'marker' && m.o.icon.className === cls);
const lines = w => w.markers.filter(m => m.kind === 'line');
const js = v => JSON.parse(JSON.stringify(v));   // the page runs in its own realm: compare by value
const tl = m => m.tip.children.map(c => c.textContent);
const btn = (w, id, label) => all(q(w, id)).find(e => e.tag === 'button' && (label instanceof RegExp ? label.test(e.textContent) : e.textContent === label));

(async () => {
  let w = newWorld(); await w.settle();

  // 1. the first load asks for the configured window; every aircraft is in the one list, newest first, placed or not
  assert.deepStrictEqual(w.calls[0], ['GET', '/api/heard', undefined]);
  assert.strictEqual(q(w, '#title').textContent, 'Heard by OV-KEIK-VDL');
  assert.deepStrictEqual(q(w, '#minutes').children.map(o => o.value), ['5', '10', '15', '30']);
  assert.strictEqual(q(w, '#minutes').value, '15');
  assert.strictEqual(q(w, '#count').textContent, '5 aircraft · 3 placed');
  assert.strictEqual(q(w, '#aircount').textContent, '(5)');
  const list = rowsOf(w, '#list');
  assert.strictEqual(list.length, 5);
  assert.ok(text(list[0]).includes('N621DN📋 · DL2915') && text(list[0]).includes('FL310'), text(list[0]));
  assert.ok(text(list[0]).includes('heard at 8m ago'), 'and where it was last heard, apart from where it is now: ' + text(list[0]));
  { const l = all(list[0]).find(e => e.className === 'tracker'); assert.ok(l && l.href.startsWith('https://www.flightaware.com/live/flight/'), 'the aircraft opens on the chosen tracker'); assert.strictEqual(l.target, '_blank'); }
  assert.ok(text(list[1]).includes('message'), 'where a position came from');
  assert.ok(text(list[2]).includes('position unknown'), 'an aircraft with no position stays in the list');
  assert.ok(text(list[3]).startsWith('ABCDEF'), 'an aircraft with no registration is shown by its address');
  const warn = all(list[2]).find(e => /wrong address/.test(e.textContent));
  assert.ok(warn && warn.title.includes('Pakistan'), 'an address that cannot be the registration\u2019s is flagged, as on the Airframes page');

  // the map: a plane for each placed aircraft, in the colour of where its position came from, and the station
  assert.strictEqual(planes(w).length, 3);
  assert.ok(planes(w)[0].o.icon.html.includes('#0a58ca') && planes(w)[1].o.icon.html.includes('#d9822b'), 'ADS-B blue, from a message orange');
  assert.ok(planes(w)[0].o.icon.html.includes('rotate(90deg)'), 'turned to its track');
  assert.ok(planes(w)[1].o.icon.html.includes('opacity: 0.55'), 'a position ten minutes old is faded');
  // the hover: one short line for each fact, as on the map page, and none long enough to run off the screen
  assert.deepStrictEqual(tl(planes(w)[0]).slice(0, 4), ['N621DN · DL2915', 'A81A4C · B752', 'United States', '31,000 ft  450 kt · track 90°']);
  assert.ok(tl(planes(w)[0]).some(l => /^position \d+s ago \(adsb.lol\)$/.test(l)), tl(planes(w)[0]).join('|'));
  assert.ok(tl(planes(w)[0]).some(l => /^last heard position 8m ago$/.test(l)), 'the plane says so when your station last heard it somewhere else');
  assert.ok(tl(planes(w)[0]).some(l => /^heard \d+[sm] ago · 4 messages$/.test(l)));
  assert.ok(tl(planes(w)[1]).some(l => /\(from a message\)$/.test(l)));
  assert.ok(!tl(planes(w)[1]).some(l => /last heard position/.test(l)), 'not when the plane is at it');
  for (const m of planes(w)) { assert.ok(!m.tip.textContent.includes('\n')); for (const l of tl(m)) assert.ok(l.length <= 60, `a hover line of ${l.length}: ${l}`); }
  assert.ok(tl(planes(w)[1]).every(l => l !== ''), 'no empty lines (an aircraft with no type or flight)');
  assert.ok(w.markers.some(m => m.kind === 'circle' && tl(m).join('|') === 'OV-KEIK-VDL|your station near KEIK'), 'the station');
  // every position a message gave, as the map page draws that message: a dot in its kind's colour, its hover, its wind barb
  const dots = w.markers.filter(m => m.kind === 'circle' && m.o.radius === 4);
  assert.deepStrictEqual(dots.map(m => m.o.color).sort(), ['#2b9348', '#888', '#a16207', '#7b2cbf', '#e8590c'].sort(), 'ADS-C, CPDLC, FMS and airline in their colours, and the impossible one grey');
  const adsc = dots.find(m => m.o.color === '#e8590c');
  assert.deepStrictEqual(js(adsc.ll), [40.0, -105.5]);
  assert.ok(tl(adsc)[0] === 'ADS-C report' && tl(adsc).includes('450 kt \u00b7 track 90\u00b0') && tl(adsc).includes('wind 270\u00b0/80kt \u00b7 -52\u00b0C'), tl(adsc).join('|'));
  assert.ok(tl(dots.find(m => m.o.color === '#888')).some(l => l.includes('impossible jump')), 'a suspect position says so');
  const barbs = icons(w, 'windbarb-wrap');
  assert.strictEqual(barbs.length, 1, 'a wind barb for the report that gave wind');
  assert.deepStrictEqual(js(barbs[0].ll), [40.0, -105.5]);
  assert.ok(barbs[0].o.icon.html.includes('<svg') && barbs[0].o.interactive === false);
  const hollow = w.markers.filter(m => m.kind === 'circle' && m.o.radius === 3);
  assert.deepStrictEqual(js(hollow.map(m => m.ll)).sort(), [[40.05, -105.2], [40.1, -104.9], [41, -100]], 'the places ADS-B gave, as small hollow dots');
  assert.ok(tl(hollow.find(m => m.ll[0] === 40.05)).some(l => l === '31,000 ft') && tl(hollow.find(m => m.ll[0] === 40.05)).some(l => /^[\d-]+ [\d:]+Z \u00b7 .* \(adsb.lol\)$/.test(l)), tl(hollow[0]).join('|'));
  // an ATIS request has no position: its diamond is where the aircraft was, worked out between the points either side
  const atis = icons(w, 'atis-dot-wrap');
  assert.strictEqual(atis.length, 1);
  assert.ok(Math.abs(atis[0].ll[0] - 40.0411) < 0.001 && Math.abs(atis[0].ll[1] - -105.2536) < 0.001, atis[0].ll.join());
  assert.ok(tl(atis[0])[0].startsWith('D-ATIS arrival request: KDEN') && tl(atis[0]).includes('position estimated between the fixes either side'), tl(atis[0]).join('|'));
  assert.ok(w.legend && Object.keys(w.legend).some(k => k.includes('ADS-C')) && Object.keys(w.legend).some(k => k.includes('CPDLC')), 'the map page\u2019s legend');
  const ln = js(lines(w).map(l => l.ll));
  assert.deepStrictEqual(ln[0], [[40.0, -105.5], [40.05, -105.2], [40.1, -104.9]], 'the track, where there are several points');
  assert.deepStrictEqual(ln[1], [[41, -101], [41, -100]], 'and the line from the last message position to the plane when there are two');
  assert.strictEqual(ln.length, 2, 'none for an aircraft with a single point');
  assert.strictEqual(w.map.fits.length, 1, 'fitted once');
  w.map.fits.length = 0;
  await w.intervals[0][0](); await w.settle();   // the page polls
  assert.strictEqual(w.map.fits.length, 0, 'not refitted on a refresh: the view is the reader’s');
  assert.strictEqual(w.intervals[0][1], 20000);

  // switching a kind of report off in the legend takes its wind barb away with its dot, as on the map page
  w.off = new Set([vm.runInContext('SOURCES.adsc.group', w.ctx)]);
  await w.intervals[0][0](); await w.settle();
  assert.strictEqual(icons(w, 'windbarb-wrap').length, 0, 'the barb goes with the dot');
  w.off = null;
  await w.intervals[0][0](); await w.settle();
  assert.strictEqual(icons(w, 'windbarb-wrap').length, 1);

  // clicking a dot chooses its aircraft and that message, ringed on the map; the diamond of an ATIS request shows its airports and takes them in
  const dot = () => w.markers.find(m => m.kind === 'circle' && m.o.radius === 4 && m.o.color === '#e8590c');
  const savedMsgs = w.msgs.A81A4C;
  w.msgs.A81A4C = [M(11, 480000, {kind: 'adsc', lat: 40.0, lon: -105.5, summary: 'ADS-C report', waypoints: [{name: 'BRONC', role: 'next', lat: 40.2, lon: -104.0, exact: true, how: 'ADS-C', t: iso(NOW + 600000)}]}),
    M(14, 200000, {kind: 'wind_forecast', summary: 'Wind request FL410', route_info: true, plan: {id: 14, ids: [14], t: iso(NOW - 200000), kind: 'winds', detail: 'route of a request for winds at FL410', missing: ['RW16L'],
      points: [{name: 'KAMPR', lat: 40.7, lon: -109, kind: 'fix'}, {name: 'SIGNE', lat: 39.5, lon: -104.9, kind: 'fix'}]}}),
    M(13, 250000, {kind: 'datis_request', summary: 'D-ATIS arrival request for KDEN', airports: [{code: 'KDEN', name: 'Denver International', lat: 39.86, lon: -104.67, type: 'arrival'}]})];
  dot().h.click(); await w.settle();
  assert.ok(w.calls.at(-1)[1] === '/api/heard/A81A4C/messages' && rowsOf(w, '#list')[0].className === 'sel', 'the aircraft is chosen');
  assert.ok(w.markers.some(m => m.kind === 'circle' && m.o.radius === 13 && m.ll[0] === 40.0), 'and the message ringed');
  assert.ok(q(w, '#msgs').children.some(m => m.className.includes('sel')), 'and marked in the list');
  const wp = icons(w, 'wpt-wrap');
  assert.ok(wp.length === 1 && tl(wp[0])[0].startsWith('BRONC \u2014 next fix'), 'the fix it named: ' + wp.map(x => tl(x)));
  // what the report predicted is drawn as the map page draws it: the line from its position through the fixes still ahead, each ringed
  assert.ok(lines(w).some(l => l.o.color === '#7b2cbf' && l.ll.length === 2 && l.ll[0][0] === 40.0 && l.ll[1][0] === 40.2), 'the line to the next fix');
  assert.ok(w.markers.some(m => m.kind === 'circle' && m.o.radius === 9 && m.ll[0] === 40.2), 'with a ring at the fix');
  // a message that carries a route draws it, as the map page does (the server sent it resolved, in the message), and says what is not placed
  const windRow = q(w, '#msgs').children.find(r => text(r).includes('Wind request FL410'));
  assert.ok(windRow && text(windRow).includes('route'), 'marked as carrying a route');
  windRow.onclick(); await w.settle();
  assert.ok(lines(w).some(l => l.o.color === '#1971c2' && l.ll.length === 2 && l.o.dashArray === '3 6'), 'the route is drawn in the colour of a request for winds');
  assert.ok(w.markers.some(m => m.kind === 'circle' && m.ll[0] === 39.5 && tl(m).includes('not placed: RW16L') === false && tl(m)[0] === 'SIGNE'), 'with a hover for each point');
  assert.ok(w.markers.some(m => m.kind === 'circle' && m.ll[0] === 40.7 && tl(m).includes('not placed: RW16L')), 'the first says what was not placed');
  w.map.offscreen = true;
  icons(w, 'atis-dot-wrap')[0].h.click(); await w.settle();
  const airport = w.markers.find(m => m.kind === 'circle' && m.o.radius === 6 && m.o.color === '#7c3aed' && m.ll[0] === 39.86);
  assert.ok(airport && tl(airport)[0] === 'D-ATIS: KDEN' && tl(airport).includes('arrival request'), 'the airport it asked about');
  assert.strictEqual(w.map.fits.length, 1, 'zoomed out to take it in');
  assert.ok(icons(w, 'wpt-wrap').length === 0, 'the fixes of the message before are gone');
  w.map.offscreen = false; w.map.fits.length = 0;
  rowsOf(w, '#list')[0].onclick(); await w.settle();   // let go of it
  w.msgs.A81A4C = savedMsgs;

  // 1b. the server answers with what it has and goes on fetching: the page shows that, says what is happening, and asks again soon
  w = newWorld(x => { x.body.loading = true; x.body.status = 'fetching what the station heard (page 2)'; }); await w.settle();
  assert.strictEqual(q(w, '#busy').hidden, false);
  assert.strictEqual(q(w, '#busytext').textContent, 'Fetching what the station heard (page 2)\u2026');
  assert.strictEqual(rowsOf(w, '#list').length, 5, 'what has come is drawn');
  assert.deepStrictEqual(w.timers.filter(Boolean).map(t => t[1]), [2000], 'and it asks again in two seconds, not twenty');
  w.body.loading = false; w.body.status = '';
  await w.timers.find(Boolean)[0](); await w.settle();
  assert.strictEqual(q(w, '#busy').hidden, true, 'nothing more to wait for');
  assert.ok(!w.timers.slice(1).some(Boolean), 'and no more asking soon');
  // with nothing yet, it says it is fetching and not that nothing was heard
  w = newWorld(x => { x.body.loading = true; x.body.aircraft = []; }); await w.settle();
  assert.ok(text(q(w, '#empty')).includes('Fetching what the station heard'), text(q(w, '#empty')));
  // before the first answer there is something to say
  w = newWorld(x => { x.hang = true; }); await w.settle();
  assert.ok(q(w, '#busy').hidden === false && q(w, '#busytext').textContent.startsWith('Loading what the station heard'));

  // 1c. what was shown last time is shown at once when the page is opened again, while the server is asked
  const ls = {data: {}, getItem(k) { return k in this.data ? this.data[k] : null; }, setItem(k, v) { this.data[k] = v; }, removeItem(k) { delete this.data[k]; }};
  w = newWorld(x => { x.ls = ls; }); await w.settle();
  assert.ok(ls.data['heard:last'], 'the view is kept');
  q(w, '#minutes').value = '10'; await q(w, '#minutes').onchange(); await w.settle();
  assert.strictEqual(JSON.parse(ls.data['heard:last']).minutes, 10);
  w = newWorld(x => { x.ls = ls; x.hang = true; });   // no waiting: the server has not answered
  assert.strictEqual(rowsOf(w, '#list').length, 5, 'drawn before the server has said anything');
  assert.ok(planes(w).length === 3, 'and the map');
  assert.ok(/^Showing what was heard \d+s ago, updating/.test(q(w, '#busytext').textContent), q(w, '#busytext').textContent);
  assert.strictEqual(q(w, '#minutes').value, '10', 'with the window chosen last time');
  // an old view is not shown, nor one the browser cannot read, nor one with aircraft that have left the window
  const old = JSON.parse(ls.data['heard:last']); old.at = Date.now() - 3600000;
  w = newWorld(x => { x.hang = true; x.ls = {getItem: () => JSON.stringify(old), setItem() {}, removeItem() {}}; });
  assert.strictEqual(rowsOf(w, '#list').length, 0, 'an hour old: not shown');
  assert.ok(q(w, '#busytext').textContent.startsWith('Loading'));
  w = newWorld(x => { x.hang = true; x.ls = {getItem: () => 'not json', setItem() {}, removeItem() {}}; });
  assert.strictEqual(rowsOf(w, '#list').length, 0);
  const stale = JSON.parse(ls.data['heard:last']); stale.data.aircraft[0].last = iso(NOW - 3 * 3600000);
  w = newWorld(x => { x.hang = true; x.ls = {getItem: () => JSON.stringify(stale), setItem() {}, removeItem() {}}; });
  assert.strictEqual(rowsOf(w, '#list').length, 4, 'an aircraft that has left the window is dropped');
  w = newWorld(x => { x.ls = {getItem() { throw new Error('blocked'); }, setItem() { throw new Error('full'); }, removeItem() {}}; }); await w.settle();
  assert.strictEqual(rowsOf(w, '#list').length, 5, 'storage that throws changes nothing');
  w = newWorld(); await w.settle();   // the world the rest goes on in

  // choosing an aircraft by its plane on the map brings its entry into view in the list, and a refresh does not scroll it again
  const planeOf = hex => planes(w).find(m => m.tip.children[1].textContent.startsWith(hex));
  planeOf('A6ED3B').h.click(); await w.settle();
  const entry = rowsOf(w, '#list').find(r => r.className === 'sel');
  assert.ok(entry && text(entry).startsWith('N123AB') && entry.scrolled && entry.scrolled.block === 'nearest', 'scrolled into view');
  rowsOf(w, '#list').forEach(r => { r.scrolled = null; });
  await w.intervals[0][0](); await w.settle();
  assert.ok(!rowsOf(w, '#list').some(r => r.scrolled), 'not again at a refresh: the reader may have scrolled away');
  rowsOf(w, '#list')[1].onclick(); await w.settle();   // let go of it

  // an aircraft with nothing to mark on the map (the server leaves `marks` out) can be chosen
  rowsOf(w, '#list')[3].onclick(); await w.settle();   // ABCDEF: heard, no position, no marks
  assert.ok(!q(w, '#err').textContent, q(w, '#err').textContent);
  assert.ok(text(q(w, '#msgcontrols')).includes('ABCDEF') && rowsOf(w, '#list')[3].className === 'sel');
  rowsOf(w, '#list')[3].onclick(); await w.settle();

  // 2. another window
  q(w, '#minutes').value = '5';
  await q(w, '#minutes').onchange(); await w.settle();
  assert.deepStrictEqual(w.calls.at(-1), ['GET', '/api/heard?minutes=5', undefined]);
  assert.strictEqual(q(w, '#minutes').value, '5', 'the choice sticks across refreshes');
  await w.intervals[0][0](); await w.settle();
  assert.deepStrictEqual(w.calls.at(-1), ['GET', '/api/heard?minutes=5', undefined]);

  // 3. an aircraft's messages, newest first, under the list
  assert.ok(text(q(w, '#msgs')).includes('Select an aircraft'));
  rowsOf(w, '#list')[0].onclick(); await w.settle();
  assert.deepStrictEqual(w.calls.at(-1), ['GET', '/api/heard/A81A4C/messages', undefined]);
  assert.ok(text(q(w, '#msgcontrols')).includes('N621DN · DL2915'));
  assert.strictEqual(q(w, '#msgcount').textContent, '(2)');
  let ms = q(w, '#msgs').children;
  assert.deepStrictEqual(ms.map(m => text(m).match(/report \d/)[0]), ['report 2', 'report 1'], 'newest first');
  assert.ok(ms[0].className.includes('hasloc') && !ms[1].className.includes('hasloc'), 'a message with a position is marked');
  // a row is the one the map page has (they are made by the same function): the kind, not the label, and the chip for a message that carries a route
  { const kids = ms[0].children, ki = kids.findIndex(c => c.className === 'kind');
    assert.strictEqual(kids[ki].textContent, 'ops report', 'the kind is named, not the label');
    assert.strictEqual(kids[ki + 1].className, 'routechip', 'a message that carries a route is marked, right after the kind');
    assert.ok(!ms[1].children.some(c => c.className === 'routechip'), 'one that does not is not'); }
  assert.ok(!vis(ms[0]).includes('RAW TEXT'), 'the raw text waits to be asked for');
  ms[0].onclick();
  ms = q(w, '#msgs').children;
  assert.ok(vis(ms[0]).includes('RAW TEXT 2') && vis(ms[0]).includes('DETAIL TWO'), 'click to read it');
  assert.ok(w.markers.some(m => m.kind === 'circle' && m.o.radius === 13 && m.ll[0] === 40.1), 'and its position is ringed on the map');
  assert.ok(planes(w).some(m => m.o.icon.iconSize[0] === 30), 'the selected aircraft’s plane is bigger');
  assert.ok(lines(w).some(l => l.o.weight === 3), 'and its track is thicker');
  assert.ok(q(w, '#msgpanel').hidden !== false, 'a click does not open the details panel');
  ms[0].onclick();
  assert.ok(!vis(q(w, '#msgs').children[0]).includes('RAW TEXT 2'), 'and again to fold it');
  rowsOf(w, '#list')[0].onclick(); await w.settle();   // choosing it again lets go of it
  assert.ok(text(q(w, '#msgs')).includes('Select an aircraft') && q(w, '#msgcount').textContent === '');
  rowsOf(w, '#list')[0].onclick(); await w.settle();

  // the (i) opens how it was received, in the panel on the right
  w.byId['/api/stations'] = null;
  const prevFetch = w.fetch;
  w.fetch = async (url, o) => url === '/api/stations' ? {ok: true, json: async () => ({stations: [{ident: 'OV-KEIK-VDL', known: true, lat: 39.97, lon: -105.09, nearest_airport: 'KEIK', country: 'United States', application: 'dumpvdl2'}]})} : prevFetch(url, o);
  const i1 = all(q(w, '#msgs').children[0]).find(e => e.className === 'mpbtn');
  assert.ok(i1 && i1.textContent === 'ⓘ', 'an (i) on each message');
  let stopped = false;
  await i1.onclick({stopPropagation() { stopped = true; }}); await w.settle();
  assert.ok(stopped, 'it does not also fold the row');
  assert.strictEqual(q(w, '#msgpanel').hidden, false);
  assert.strictEqual(q(w, '#mptitle').textContent, 'Message · ops report · label H1');
  const panel = text(q(w, '#mpbody'));
  for (const bit of ['136.650 MHz', '-34 dB', 'OV-KEIK-VDL', '39.97°N 105.09°W, near KEIK, United States', 'dumpvdl2', 'M01A', 'vdl', '2 times', 'report 2', 'DETAIL TWO', 'RAW TEXT 2']) assert.ok(panel.includes(bit), bit + ' in ' + panel);
  const copies = all(q(w, '#mpbody')).filter(e => e.className === 'copy');
  assert.deepStrictEqual(copies.map(b => b.title), ['Copy the decoded text', 'Copy the raw text'], 'the panel has the copy buttons the map page\u2019s has');
  assert.ok(text(q(w, '#mpbody')).includes('Signal') && text(q(w, '#mpbody')).includes('-34 dB'));
  q(w, '#msgs').children[1].onclick(); await w.settle();   // another message while it is open: the panel follows
  assert.ok(text(q(w, '#mpbody')).includes('RAW TEXT 1'), 'the panel follows the message chosen');
  await q(w, '#mpclose').onclick();
  assert.strictEqual(q(w, '#msgpanel').hidden, true);

  // the flight as the messages call it, and as ADS-B does where that differs
  assert.strictEqual(vm.runInContext('flightText(' + JSON.stringify({flight: 'NW0912', callsign: 'DAL912'}) + ')', w.ctx), 'NW0912 (DAL912)');
  assert.strictEqual(vm.runInContext('flightText(' + JSON.stringify({flight: 'DL2915', callsign: 'DL2915'}) + ')', w.ctx), 'DL2915');
  assert.strictEqual(vm.runInContext('flightText(' + JSON.stringify({callsign: 'DAL1'}) + ')', w.ctx), 'DAL1');

  // the rows and the bar over the messages share what the other pages have: notes, a type with its star, the address and registration to copy
  assert.ok(text(rowsOf(w, '#list')[1]).includes('B738*'), 'a type entered by hand has its star');
  const nb = all(rowsOf(w, '#list')[0]).find(e => e.className === 'notebtn');
  assert.ok(nb && nb.textContent.includes('2') && /wing flex/.test(nb.title), 'a row has its notes button, with the count');
  let stopped2 = false;
  w.byId['/api/airframes/A81A4C/notes'] = null;
  nb.onclick({stopPropagation() { stopped2 = true; }}); await w.settle();
  assert.ok(stopped2, 'and it does not also choose the aircraft');
  assert.strictEqual(q(w, '#notespanel').hidden, false);
  assert.strictEqual(q(w, '#notestitle').textContent, 'Notes \u00b7 N621DN \u00b7 B752');
  assert.strictEqual(q(w, '#msgpanel').hidden, true, 'one panel at a time');
  assert.deepStrictEqual(all(q(w, '#msgcontrols')).filter(e => e.className === 'copy'), [], 'no copy buttons over the messages');
  const row0 = all(rowsOf(w, '#list')[0]);
  assert.deepStrictEqual(row0.filter(e => e.className === 'copy').map(b => b.title), ['Copy the registration'], 'the row has the button for the registration only');
  assert.deepStrictEqual(row0.filter(e => e.title === 'Double-click to copy').map(e => e.textContent), ['N621DN', 'A81A4C'], 'the registration and address copy with a double click (the flight, here the call sign too, is the link)');
  q(w, '#notesclose').onclick();
  assert.strictEqual(q(w, '#notespanel').hidden, true);

  // 4. every station's messages
  const allBtn = btn(w, '#msgcontrols', /Every station/);
  await allBtn.onclick(); await w.settle();
  assert.deepStrictEqual(w.calls.at(-1), ['GET', '/api/heard/A81A4C/messages?all=1', undefined]);
  assert.strictEqual(q(w, '#msgs').children.length, 3);
  assert.strictEqual(q(w, '#msgcount').textContent, '(3)');
  await w.intervals[0][0](); await w.settle();
  assert.ok(w.calls.slice(-1)[0][1].startsWith('/api/heard?') && !w.calls.slice(-1)[0][1].includes('/messages'), 'a refresh leaves the long history alone');

  // 5. watching it
  await btn(w, '#msgcontrols', 'Watch').onclick(); await w.settle();
  assert.deepStrictEqual(w.calls.find(c => c[0] === 'POST').slice(1), ['/api/watches', {input: 'tail:N621DN', hex: 'A81A4C'}]);
  assert.ok(!btn(w, '#msgcontrols', 'Watch') && text(q(w, '#msgcontrols')).includes('watching'), 'now watching');

  // 6. an aircraft off the screen is brought into view when chosen; the folds
  w.map.offscreen = true;
  rowsOf(w, '#list')[1].onclick(); await w.settle();
  assert.deepStrictEqual(js(w.map.pans.at(-1)), [39.0, -104.0]);
  q(w, '#acchead-air').onclick();
  assert.ok(!q(w, '#acc-air').classes.has('open'));
  q(w, '#acchead-air').onclick();
  assert.ok(q(w, '#acc-air').classes.has('open'));

  // an aircraft no longer in the window
  w.body.aircraft = [];
  await w.intervals[0][0](); await w.settle();
  assert.ok(text(q(w, '#empty')).includes('Nothing heard in the last 5 minutes'), text(q(w, '#empty')));
  assert.strictEqual(q(w, '#empty').hidden, false);
  assert.ok(text(q(w, '#msgcontrols')).includes('not heard in this window'), 'the chosen one is still shown, as not in the window');

  // 7. no station set up: say so and stop asking
  w = newWorld(x => { x.fail = {code: 404, error: 'no station is set up: put station: {ident: <your station’s name on airframes.io>} in config.yaml and restart'}; }); await w.settle();
  assert.ok(q(w, '#err').textContent.includes('no station is set up'), q(w, '#err').textContent);
  assert.deepStrictEqual(w.cleared, [1], 'stopped polling');

  // a failure to reach airframes.io is shown over the last list; the page keeps asking
  w = newWorld(); await w.settle();
  w.body.error = 'airframes.io: HTTP 502';
  await w.intervals[0][0](); await w.settle();
  assert.ok(q(w, '#err').textContent === 'airframes.io: HTTP 502' && rowsOf(w, '#list').length === 5);

  // a refusal to watch is shown
  w = newWorld(x => { x.refuse = 'does not look like a registration'; }); await w.settle();
  rowsOf(w, '#list')[0].onclick(); await w.settle();
  await btn(w, '#msgcontrols', 'Watch').onclick(); await w.settle();
  assert.ok(q(w, '#err').textContent.includes('Could not watch N621DN'), q(w, '#err').textContent);

  // 8. Airbus ACMS engine telemetry on the Heard page: chip, parts badge, expandable table, and details panel
  w = newWorld(x => {
    x.msgs['A81A4C'] = [
      {id: 900, part_of: 901, t: '2026-12-14T18:56:40Z', label: 'H1', kind: 'ops_report', summary: 'part 1', raw: 'part1'},
      {
        id: 901, t: '2026-12-14T18:56:45Z', label: 'H1', kind: 'ops_report', station: 'OV-KEIK-VDL', source: 'vdl', rx_count: 1,
        parts: [{id: 900, t: '2026-12-14T18:56:40Z', label: 'H1', msg_num: 'D52A'}],
        summary: 'A321 report 004 (Engine Take-Off) KSLC\u2192KDEN at 18:56Z on 14 DEC', detail: 'Engine Take-Off', raw: 'A321,...',
        engine: {
          aircraft: 'A321', report: 'REP004', report_name: 'Engine Take-Off',
          env: {tat_c: 2.8, alt_ft: 5163, cas_kt: 166, mach: 0.278, gw_raw: 1556, cg_pct: 18.7, dmu_sw: 'W22T2A'},
          engines: [{engine: 1, serial: '802445', hours: 2028, cycles: 980}, {engine: 2, serial: '802460', hours: 2028, cycles: 980}],
          phases: [{group: 'TO', label: 'Takeoff', time_utc: '18:56:45Z', eng1: {n1_pct: 84.70, n2_pct: 89.84, egt_c: 840, fuel_flow: 7547}, eng2: {n1_pct: 84.60, n2_pct: 89.81, egt_c: 836, fuel_flow: 7437}}],
        },
      },
    ];
  });
  await w.settle();
  rowsOf(w, '#list')[0].onclick(); await w.settle();
  assert.strictEqual(q(w, '#msgs').children.length, 1, 'folded parts are hidden on the Heard page');
  const erow = q(w, '#msgs').children[0];
  const echip = all(erow).find(e => e.className === 'engchip');
  assert.ok(echip && echip.textContent === 'engine', 'heard message shows engine chip');
  const epchip = all(erow).find(e => (e.className || '').includes('partchip'));
  assert.ok(epchip && epchip.textContent === '+1 part', 'heard message shows folded parts chip');
  erow.onclick();
  assert.ok(vis(q(w, '#msgs').children[0]).includes('Alt 5,163 ft') && vis(q(w, '#msgs').children[0]).includes('EGT 840\u00b0C'), 'expanded heard message shows engine telemetry');
  await all(q(w, '#msgs').children[0]).find(e => e.className === 'engchip').onclick({stopPropagation() {}}); await w.settle();
  assert.strictEqual(q(w, '#msgpanel').hidden, false);
  const mp = text(q(w, '#mpbody'));
  assert.ok(mp.includes('Engine display \u00b7 Engine Take-Off') && mp.includes('840') && mp.includes('7,547') && mp.includes('PPH') && mp.includes('1 folded part (D52A'), 'heard details panel shows ECAM cockpit display and parts: ' + mp);
  assert.strictEqual(all(q(w, '#mpbody')).filter(e => e.className === 'ecam-svg').length, 4, 'heard panel renders 4 SVG dials');

  console.log('heard page checks passed');

  // another station, named in the address: every request carries it (so a refresh keeps it), the cache is its own, and there is a way back
  w = newWorld(x => { x.location = {search: '?station=OV-OTHER%201'}; }); await w.settle();
  assert.deepStrictEqual(w.calls[0], ['GET', '/api/heard?station=OV-OTHER%201', undefined]);
  assert.strictEqual(w.intervals[0][1], 30000, 'another station is asked about less often than your own');
  assert.ok(all(q(w, '#pagenav')).some(e => e.tag === 'a' && e.href === '/stations.html'), 'a link back to the stations');
  q(w, '#minutes').value = '5'; await q(w, '#minutes').onchange(); await w.settle();
  assert.deepStrictEqual(w.calls.at(-1), ['GET', '/api/heard?minutes=5&station=OV-OTHER%201', undefined]);
  rowsOf(w, '#list')[0].onclick(); await w.settle();
  assert.deepStrictEqual(w.calls.at(-1), ['GET', '/api/heard/A81A4C/messages?station=OV-OTHER%201', undefined]);
  await btn(w, '#msgcontrols', /Every station/).onclick(); await w.settle();
  assert.deepStrictEqual(w.calls.at(-1), ['GET', '/api/heard/A81A4C/messages?all=1&station=OV-OTHER%201', undefined]);
  assert.ok(tl(w.markers.find(m => m.kind === 'circle' && /station/.test(m.tip ? tl(m).join(' ') : ''))).join(' ').includes('the station'), 'it is not called yours');
})().catch(e => { console.error('FAILED:', e.message); if (process.env.UITEST_STACK) console.error(e.stack.split('\n').filter(l => l.includes('uitest-heard.js')).slice(0, 3).join('\n')); process.exit(1); });
