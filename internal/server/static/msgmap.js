// What the map pages draw for a datalink message, so that the map page (index.html) and the Heard page (heard.html) show the same message the
// same way: the colour of each kind of report, its dot and hover, the wind barb a report with wind carries, the diamond for a D-ATIS, METAR or TAF
// request, and the fixes a report named. Plain functions on the page, loaded before its own script. Everything that comes off the radio is put in
// as text, never as HTML.

// One layer per position source, so each track can be switched on and off from the legend.
// gapMin: a silence longer than this ends a track rather than being bridged by a straight line.
const SOURCES = {
  adsb:         {name: 'ADS-B', color: '#0b66d0', dash: null,         weight: 3, gapMin: 20},
  adsc:         {name: 'ADS-C', color: '#e8590c', dash: null,         weight: 2, gapMin: 90},
  cpdlc:        {name: 'CPDLC', color: '#7b2cbf', dash: '10 4 2 4',   weight: 2, gapMin: 150},
  miam:         {name: 'REP081', color: '#0a9396', dash: '8 4',       weight: 2, gapMin: 90},
  fms_position: {name: 'FMS',   color: '#2b9348', dash: '2 5',        weight: 2, gapMin: 60},
  acmf_report:  {name: 'ACMF',  color: '#c2255c', dash: '6 3 1 3',    weight: 2, gapMin: 40},
  aoc_position: {name: 'AOC',   color: '#e8590c', dash: '4 4 1 4',    weight: 2, gapMin: 90},
  pos_report:   {name: 'POS',   color: '#7048e8', dash: '5 3 1 3',    weight: 2, gapMin: 40},
  posrpt:       {name: 'POSRPT', color: '#364fc7', dash: '6 2 1 2',    weight: 2, gapMin: 60},
  posa1:        {name: 'POSA1', color: '#d9480f', dash: '3 3 1 3',    weight: 2, gapMin: 60},
  sbpos:        {name: 'SB',    color: '#087f5b', dash: '7 3 1 3',    weight: 2, gapMin: 60},
  ops_report:   {name: 'Airline', color: '#a16207', dash: '4 2 1 2',   weight: 2, gapMin: 60},
  lookup:       {name: 'AeroDataBox', color: '#6c757d', dash: '1 6', weight: 2, gapMin: 180},
};

// A legend glyph: the report's dot with the line running out of each side, as the unified track draws it. (The by-source
// view dashes the stubs to match that source's line.)
const cssDash = d => !d ? 'solid' : d.split(' ')[0] <= 2 && d.split(' ').length === 2 ? 'dotted' : 'dashed';
const legendGlyph = (src, hollow) => `<span class="lg" style="color:${src.color};--w:${src.weight}px;--dash:${cssDash(src.dash)}"><i class="st"></i><i class="dot${hollow ? ' hollow' : ''}"></i><i class="st"></i></span>`;

const fmt = t => new Date(t).toISOString().slice(0, 16).replace('T', ' ') + 'Z';
const fmtTime = t => new Date(t).toISOString().slice(11, 19) + 'Z';
function ago(t) {
  const s = Math.max(0, Math.round((Date.now() - new Date(t)) / 1000));
  if (s < 90) return s + 's ago';
  if (s < 7200) return Math.round(s / 60) + 'm ago';
  if (s < 48 * 3600) return (s / 3600).toFixed(1).replace(/\.0$/, '') + 'h ago';
  return Math.round(s / 86400) + 'd ago';
}
// A time with how long ago it was, for a hover: "2026-10-30 18:48Z · 31m ago".
const fmtAgo = t => `${fmt(t)} · ${ago(t)}`;

// Tooltip content as DOM nodes: message text comes off the radio and must never be parsed as HTML.
// A REP081 summary already carries the weather ("REP081 VHHH\u2192YSSY 12.345N 150.000E FL380, OAT -52.0\u00b0C, wind
// 270\u00b0/80kt"): in a hover it is broken at the OAT, and the weather line is not repeated underneath.
function hoverSummary(m) {
  const i = m.summary.indexOf(', OAT ');
  return i < 0 ? {lines: [m.summary], hasWx: false} : {lines: [m.summary.slice(0, i), m.summary.slice(i + 2)], hasWx: true};
}
function wxLine(m) {
  const w = m.wx;
  if (!w) return '';
  const parts = [];
  const dir = w.dir != null ? `${String(Math.round(w.dir) % 360).padStart(3, '0')}°` : null;   // the direction it blows from
  if (dir && w.kt != null) parts.push(`wind ${dir}/${Math.round(w.kt)}kt`);
  else if (w.kt != null) parts.push(`wind ${Math.round(w.kt)}kt`);
  else if (dir) parts.push(`wind ${dir}`);
  if (w.temp_c != null) parts.push(`${Math.round(w.temp_c * 10) / 10}°C`);
  return parts.join(' · ');
}

// ---- wind barbs --------------------------------------------------------------------------------
// A wind barb as drawn for winds aloft: a staff pointing the way the wind comes FROM, with a half barb for each
// 5 kt, a full barb for 10 and a pennant for 50 (the speed is rounded to 5 kt), the barbs on the clockwise side.
// Under 5 kt nothing is drawn: there is no calm circle.
const BARB = {size: 96, gap: 5, pennant: 5, full: 11, half: 5.5, minStaff: 18, maxStaff: 44};
function windBarbSvg(fromDeg, kt, color, opacity = 1) {
  const n = Math.round(kt / 5) * 5;
  if (!(n >= 5) || !Number.isFinite(Number(fromDeg))) return '';
  const pennants = Math.floor(n / 50), fulls = Math.floor((n % 50) / 10), half = n % 10 >= 5 ? 1 : 0;
  const c = BARB.size / 2;
  const staff = Math.min(BARB.maxStaff, Math.max(BARB.minStaff, 8 + pennants * (BARB.pennant + 1) + (fulls + half) * BARB.gap + (!pennants && !fulls ? BARB.gap : 0)));
  let y = c - staff, shapes = `<line x1="${c}" y1="${c}" x2="${c}" y2="${c - staff}"/>`;
  for (let i = 0; i < pennants; i++) { shapes += `<polygon points="${c},${y} ${c},${y + BARB.pennant} ${c + BARB.full},${y + BARB.pennant / 2 - 1.8}"/>`; y += BARB.pennant + 1; }
  for (let i = 0; i < fulls; i++) { shapes += `<line x1="${c}" y1="${y}" x2="${c + BARB.full}" y2="${y - 4.2}"/>`; y += BARB.gap; }
  if (half) {
    if (!pennants && !fulls) y += BARB.gap;   // a lone half barb sits one step in from the tip, as it is read
    shapes += `<line x1="${c}" y1="${y}" x2="${c + BARB.half}" y2="${y - 2.1}"/>`;
  }
  return `<svg width="${BARB.size}" height="${BARB.size}" viewBox="0 0 ${BARB.size} ${BARB.size}" style="opacity: ${opacity}">` +
    `<g transform="rotate(${Math.round(fromDeg)} ${c} ${c})" stroke-linecap="round" stroke-linejoin="round">` +
    `<g stroke="#fff" stroke-width="3.5" fill="#fff">${shapes}</g><g stroke="${color}" stroke-width="1.5" fill="${color}">${shapes}</g></g></svg>`;
}

const motionLine = m => [m.gs != null ? `${Math.round(m.gs)} kt` : '', m.trk != null ? `track ${Math.round(m.trk)}°` : ''].filter(Boolean).join(' · ');

function tip(...lines) {
  const d = document.createElement('div');
  d.append(...lines.filter(Boolean).map(l => { const r = document.createElement('div'); r.textContent = l; return r; }));
  return d;
}

const num = v => Math.round(v).toLocaleString('en-US');

function wptIcon(exact) {
  return L.divIcon({className: 'wpt-wrap', iconSize: [14, 14], iconAnchor: [7, 7], html: `<div class="wpt${exact ? '' : ' est'}"></div>`});
}
const ROLE_TEXT = {passed: w => `passed${w.t ? ' ' + fmtTime(w.t) : ''}${w.alt_ft ? ' at ' + num(w.alt_ft) + ' ft' : ''}`,
                   next: w => `next fix${w.t ? ', ETA ' + fmtTime(w.t) : ''}`, then: () => 'fix after next',
                   ahead: w => `on its route${w.t ? ', ETA ' + fmtTime(w.t) : ''}`};

const reportTime = m => (m.lat != null && m.pos_t) ? m.pos_t : (m.at || m.t);   // (at: a message delivered late counts from when it was sent)

const atisNames = m => m.airports.map(a => a.code).join(', ');
const atisWhat = m => m.airports[0].wx || 'D-ATIS';   // a METAR or TAF request is marked like a D-ATIS one

// ---- what a message looks like on the map --------------------------------------------------------------
// The dot a report with a position is drawn as: in its kind's colour (grey if the position is impossible, faint and dotted if its time is
// unverified, faint if `faded`), with the hover. `at` is where to put it. The caller adds it to a layer.
function messageDot(m, at, faded) {
  const src = SOURCES[m.kind];
  const mk = L.circleMarker(at, {
    radius: 4, weight: 1, color: m.suspect ? '#888' : (src ? src.color : '#e8590c'),
    opacity: faded ? .4 : 1,
    fillOpacity: m.time_unverified ? .2 : faded ? .3 : .8, dashArray: m.time_unverified ? '2 2' : null,
  });
  const hs = hoverSummary(m);
  mk.bindTooltip(tip(...hs.lines, fmtAgo(m.pos_t || m.t), motionLine(m), hs.hasWx ? '' : wxLine(m), m.suspect ? '\u26a0 ' + m.suspect : '', m.time_unverified ? '\u23f1 time unverified' : ''));
  return mk;
}
// The wind barb for a report that gives the wind's direction and speed, centred on `at`; null when it gives none. Not clickable.
function windBarbMarker(m, at, color, faded) {
  const w = m.wx;
  if (!w || w.dir == null || w.kt == null) return null;
  const html = windBarbSvg(w.dir, w.kt, color, faded ? .4 : 1);
  if (!html) return null;
  return L.marker(at, {icon: L.divIcon({className: 'windbarb-wrap', iconSize: [BARB.size, BARB.size], iconAnchor: [BARB.size / 2, BARB.size / 2], html}),
                       interactive: false, keyboard: false, zIndexOffset: -100});
}
// The diamond for a D-ATIS (or METAR or TAF) request or reply, where the aircraft probably was; `est` says the place is worked out, not reported.
function atisDot(m, at, est) {
  const el = document.createElement('div');
  el.className = 'atis-dot';
  return L.marker(at, {icon: L.divIcon({className: 'atis-dot-wrap', iconSize: [14, 14], iconAnchor: [7, 7], html: el}), zIndexOffset: 500})
    .bindTooltip(tip(`${atisWhat(m)} ${m.airports[0].type || ''} ${m.kind === 'weather_report' ? 'information' : 'request'}: ${atisNames(m)}`.replace(/\s+/g, ' '), fmtTime(reportTime(m)),
      est ? 'position estimated between the fixes either side' : '', 'click to show the airports'));
}
// A fix a report named (a waypoint of a CPDLC position report), shown while that report is the chosen one.
function waypointMarker(m, wp, at) {
  return L.marker(at, {icon: wptIcon(wp.exact), zIndexOffset: 500})
    .bindTooltip(tip(`${wp.name} \u2014 ${(ROLE_TEXT[wp.role] || (() => wp.role))(wp)}`, wp.exact ? wp.how : '\u26a0 ' + wp.how, `${m.kind} report of ${fmtAgo(m.pos_t || m.t)}`));
}
