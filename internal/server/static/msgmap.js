// What the map pages draw for a datalink message, so that the map page (index.html) and the Heard page (heard.html) show the same message the
// same way: the colour of each kind of report, its dot and hover, the wind barb a report with wind carries, the diamond for a D-ATIS, METAR or TAF
// request, and the fixes a report named. Plain functions on the page, loaded before its own script. Everything that comes off the radio is put in
// as text, never as HTML. It uses what common.js has (tip, fmt, ago, num ...), which is loaded before it.

// One layer per position source, so each track can be switched on and off from the legend.
// gapMin: a silence longer than this ends a track rather than being bridged by a straight line.
// The airlines' own position reports, in each one's format (*POS, POSRPT, POSA1), are one source on the map: one legend row, one layer, one colour.
const OPERATOR = {name: 'Operator position', color: '#7048e8', dash: '5 3 1 3', weight: 2, gapMin: 60};
const SOURCES = {
  adsb:         {name: 'ADS-B', color: '#0b66d0', dash: null,         weight: 3, gapMin: 20},
  adsc:         {name: 'ADS-C', color: '#e8590c', dash: null,         weight: 2, gapMin: 90},
  cpdlc:        {name: 'CPDLC', color: '#7b2cbf', dash: '10 4 2 4',   weight: 2, gapMin: 150},
  miam:         {name: 'REP081', color: '#0a9396', dash: '8 4',       weight: 2, gapMin: 90},
  fms_position: {name: 'FMS',   color: '#2b9348', dash: '2 5',        weight: 2, gapMin: 60},
  acmf_report:  {name: 'ACMF',  color: '#c2255c', dash: '6 3 1 3',    weight: 2, gapMin: 40},
  aoc_position: {name: 'AOC',   color: '#e8590c', dash: '4 4 1 4',    weight: 2, gapMin: 90},
  pos_report:   OPERATOR,
  posrpt:       OPERATOR,
  posa1:        OPERATOR,
  sbpos:        {name: 'SB',    color: '#087f5b', dash: '7 3 1 3',    weight: 2, gapMin: 60},
  ops_report:   {name: 'Airline', color: '#a16207', dash: '4 2 1 2',   weight: 2, gapMin: 60},
  lookup:       {name: 'AeroDataBox', color: '#6c757d', dash: '1 6', weight: 2, gapMin: 180},
};

// The sources, each once (the three operator position kinds share one): what gets a layer and a legend row.
const SOURCE_LIST = [...new Set(Object.values(SOURCES))];
const SOURCE_ENTRIES = Object.entries(SOURCES).filter(([, src], i, all) => all.findIndex(e => e[1] === src) === i);

// A legend glyph: the report's dot with the line running out of each side, as the unified track draws it. (The by-source
// view dashes the stubs to match that source's line.)
const cssDash = d => !d ? 'solid' : d.split(' ')[0] <= 2 && d.split(' ').length === 2 ? 'dotted' : 'dashed';
const legendGlyph = (src, hollow) => `<span class="lg" style="color:${src.color};--w:${src.weight}px;--dash:${cssDash(src.dash)}"><i class="st"></i><i class="dot${hollow ? ' hollow' : ''}"></i><i class="st"></i></span>`;

// Tooltip content as DOM nodes: message text comes off the radio and must never be parsed as HTML.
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


function wptIcon(exact) {
  return L.divIcon({className: 'wpt-wrap', iconSize: [14, 14], iconAnchor: [7, 7], html: `<div class="wpt${exact ? '' : ' est'}"></div>`});
}
const ROLE_TEXT = {passed: w => `passed${w.t ? ' ' + fmtTime(w.t) : ''}${w.alt_ft ? ' at ' + num(w.alt_ft) + ' ft' : ''}`,
                   next: w => `next fix${w.t ? ', ETA ' + fmtTime(w.t) : ''}`, then: () => 'fix after next',
                   ahead: w => `on its route${w.t ? ', ETA ' + fmtTime(w.t) : ''}`};

const reportTime = m => (m.lat != null && m.pos_t) ? m.pos_t : (m.at || m.t);   // (at: a message delivered late counts from when it was sent)

// ---- one message in a list --------------------------------------------------------------------------------
// The names a report gives for the fixes ahead (ADS-C and CPDLC), for the end of its row.
function routeNames(m) {
  const named = (m.route || []).filter(p => p.kind !== 'fixed' && p.name);
  return named.length ? ' \u00b7 ' + named.map(p => (p.kind === 'next' ? 'next ' : 'then ') + p.name).join(', ') : '';
}
// One row of a message list, the same on the map page and the Heard page: the time (the report's own, with a dotted underline when it is not the
// arrival), the kind, a "route" chip when it carries one, the summary, the chips and warnings that apply, the button for the details panel and the
// text a click opens. `o` says what the page does with it: selected (is it the chosen one), expanded (the Set of ids that are open, which the row
// keeps), onSelect(m) after a click has opened or closed it, and onInfo(m) for the button. A chip shows only for what the message has: one that
// is another flight's (`elsewhere`) or is made of blocks (`parts`) only on the map page, whose history can say so.
function messageRow(m, o) {
  const d = el('div', 'msg' + (m.lat != null ? ' hasloc' : '') + (m.elsewhere ? ' elsewhere' : '') + (o.selected ? ' sel' : ''));
  const t = el('time');
  const rt = reportTime(m);
  t.textContent = fmtDay(rt, true);
  if (rt !== m.t) t.className = 'rt';   // dotted underline: this is the report time, not the arrival time
  t.onmouseenter = () => {              // computed on hover so it is never stale
    if (rt === m.t) { t.title = ago(m.t); return; }
    const lag = Math.round((new Date(rt) - new Date(m.t)) / 1000);
    t.title = [ago(rt), `report time ${fmtTime(rt)}`, `arrived ${fmtTime(m.t)}` +
      (Math.abs(lag) >= 60 ? ` (report is ${dur(Math.abs(lag))} ${lag > 0 ? 'after' : 'before'} arrival)` : '')].join('\n');
  };
  d.append(t, el('span', 'kind', (m.kind || m.label || '?').replace('_', ' ')));
  if (m.route_info) {   // it holds a route (a plan, a clearance, a request for winds, the fixes ahead): selecting it draws it. Beside the kind, so the two bubbles are together
    const c = el('span', 'routechip', 'route');
    c.title = 'This message carries a route: select it to draw it on the map';
    d.append(c);
  }
  const ec = engineChip(m, o.onInfo);
  if (ec) d.append(ec);
  d.append(document.createTextNode((m.summary || m.kind || '') + routeNames(m)));
  if (m.elsewhere) {
    const c = el('span', 'elsechip', `\u2192 ${m.elsewhere.flight}`);
    c.title = `airframes.io tagged this message with ${m.elsewhere.flight}, an earlier flight of this aircraft, so it probably belongs there: delivered late by a ground station, or sent before the flight number was changed`;
    d.append(c);
  }
  const pc = partChip(m);
  if (pc) d.append(pc);
  for (const [flag, why] of [['\u26a0', m.mismatch], ['?', m.suspect], ['\u23f1', m.time_unverified && m.time_note]]) {
    if (!why) continue;
    const w = el('span', 'warn', flag);
    w.title = why;
    d.append(w);
  }
  const info = el('button', 'mpbtn', '\u24d8');   // in the top right corner of the row, whatever the text does
  info.type = 'button'; info.title = 'How this message was received';
  info.onclick = e => { e.stopPropagation(); o.onInfo(m); };
  d.append(info);
  const engBox = hasEngineData(m.engine) ? engineView(m.engine) : null;
  if (engBox) { engBox.hidden = !o.expanded.has(m.id); d.append(engBox); }
  const pre = el('pre');
  pre.hidden = !o.expanded.has(m.id);
  pre.textContent = [m.detail && m.detail !== m.summary ? m.detail : '',
    m.mismatch ? 'airframes.io disagrees: ' + m.mismatch : '', m.suspect ? 'position suspect: ' + m.suspect : '',
    m.time_note ? 'time: ' + m.time_note : '',
    m.lat != null ? `position ${latlonText(m.lat, m.lon)}${m.alt_ft != null ? ', ' + num(m.alt_ft) + ' ft' : ''}` : '',
    `label ${m.label}${m.dir ? ', ' + m.dir : ''}${m.station ? ', ' + m.station : ''}${m.rx_count > 1 ? `, heard ${m.rx_count}x` : ''}`,
    m.assembled && m.parts && m.parts.length ? `put together here from the ${m.parts.length} blocks it arrived in: ${m.parts.map(x => fmtTime(x.t)).join(', ')}`
      : m.parts && m.parts.length ? `also received as ${m.parts.length} shorter ${m.parts.length === 1 ? 'copy or block' : 'copies or blocks'}: ${m.parts.map(x => fmtTime(x.t)).join(', ')}` : '',
    'raw: ' + m.raw].filter(Boolean).join('\n\n');
  d.append(pre);
  d.onclick = () => {
    pre.hidden = !pre.hidden;
    if (engBox) engBox.hidden = pre.hidden;
    pre.hidden ? o.expanded.delete(m.id) : o.expanded.add(m.id);
    o.onSelect(m);
  };
  return d;
}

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
  mk.bindTooltip(tip(m.summary, fmtAgo(m.pos_t || m.t), motionLine(m), wxLine(m), m.suspect ? '\u26a0 ' + m.suspect : '', m.time_unverified ? '\u23f1 time unverified' : ''));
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

// ---- multi-part messages --------------------------------------------------------------------------------
// Shared by Map, Heard and the details panel: a chip on the message row and a short summary of the blocks/parts.
function partLabel(p) {
  return [p.msg_num || '', fmtTime(p.t)].filter(Boolean).join(' ');
}
function partChip(m) {
  if (!m || !m.parts || !m.parts.length) return null;
  const n = m.parts.length;
  const c = el('span', 'partchip' + (m.assembled ? ' assembled' : ''), m.assembled ? `${n} parts` : `+${n} part${n === 1 ? '' : 's'}`);
  c.title = (m.assembled ? `put together here from ${n} parts: ` : 'also received as ') +
    m.parts.map(x => `${x.msg_num ? x.msg_num + ' ' : ''}${fmtTime(x.t)} (label ${x.label}${x.station ? ', ' + x.station : ''})`).join(', ');
  return c;
}
function partsSummary(m) {
  if (!m || !m.parts || !m.parts.length) return '';
  const ps = m.parts, n = ps.length;
  const list = n <= 4 ? ps.map(partLabel).join(', ') : `${partLabel(ps[0])} \u2026 ${partLabel(ps[n - 1])}`;
  return m.assembled ? `assembled from ${n} parts (${list})` : `${n} folded ${n === 1 ? 'part' : 'parts'} (${list})`;
}

// ---- Airbus ACMS engine telemetry ------------------------------------------------------------------------
// Shared by the Map and Heard pages: a chip on the message row and a structured summary + phase table
// (Eng 1 vs Eng 2 side by side). Everything comes off the radio, so every string is placed as text, never HTML.
function hasEngineData(eng) {
  const any = e => Boolean(e && (e.n1_pct != null || e.n2_pct != null || e.egt_c != null || e.fuel_flow != null || e.oil_press != null));
  return Boolean(eng && eng.phases && eng.phases.some(p => any(p.eng1) || any(p.eng2)));
}

function engineChip(m, onOpen) {
  if (!m || !hasEngineData(m.engine)) return null;
  const e = m.engine;
  const c = el('span', 'engchip', e.phases && e.phases.length > 1 ? `engine · ${e.phases.length}` : 'engine');
  c.title = `${e.report_name || e.report || 'Airbus ACMS engine telemetry'}: click to inspect`;
  if (onOpen) c.onclick = ev => { ev.stopPropagation(); onOpen(m); };
  return c;
}

function fmtSigned(v, dec) {
  const n = Number(v);
  return (n >= 0 ? '+' : '') + n.toFixed(dec);
}

function engineCell(ed) {
  const td = el('td');
  if (!ed) { td.append(el('span', 'engval dim', '—')); return td; }
  const r1 = [ed.n1_pct != null ? `N1 ${ed.n1_pct.toFixed(1)}%` : '', ed.n2_pct != null ? `N2 ${ed.n2_pct.toFixed(1)}%` : ''].filter(Boolean).join(' · ');
  const r2 = [ed.egt_c != null ? `EGT ${ed.egt_c}°C` : '', ed.fuel_flow != null ? `FF ${num(ed.fuel_flow)}` : '', ed.oil_press != null ? `Oil ${ed.oil_press} psi` : ''].filter(Boolean).join(' · ');
  if (r1) td.append(el('span', 'engval', r1));
  if (r2) td.append(el('span', 'engval dim', r2));
  if (!r1 && !r2) td.append(el('span', 'engval dim', '—'));
  return td;
}

function engineView(eng) {
  const box = el('div', 'engbox');
  if (eng.env) {
    const e = eng.env;
    const pills = [
      e.alt_ft != null ? `Alt ${e.alt_ft < 0 ? '-' + num(-e.alt_ft) : num(e.alt_ft)} ft` : '',
      e.cas_kt != null ? `CAS ${e.cas_kt} kt` : '',
      e.mach != null ? `M${e.mach.toFixed(3)}` : '',
      e.tat_c != null ? `TAT ${fmtSigned(e.tat_c, 1)}°C` : '',
      e.gw_raw != null ? `GW ${num(e.gw_raw)}` : '',
      e.cg_pct != null ? `CG ${e.cg_pct.toFixed(1)}%` : '',
      e.dmu_sw || '',
    ].filter(Boolean);
    if (pills.length) {
      const strip = el('div', 'engenv');
      strip.append(...pills.map(p => el('span', '', p)));
      box.append(strip);
    }
  }
  if (eng.engines && eng.engines.length) {
    const ids = el('div', 'engids');
    for (const x of eng.engines) {
      const item = el('div');
      item.append(el('b', '', `Eng ${x.engine}`), el('span', '',
        [x.serial ? ` #${x.serial}` : '', x.hours != null ? ` · ${num(x.hours)} h` : '', x.cycles != null ? ` · ${num(x.cycles)} cyc` : ''].join('')
      ));
      ids.append(item);
    }
    box.append(ids);
  }
  if (eng.phases && eng.phases.length) {
    const wrap = el('div', 'engwrap'), tbl = el('table', 'engtbl'), thead = el('thead'), hr = el('tr'), tbody = el('tbody');
    hr.append(el('th', '', 'Phase'), el('th', '', 'Eng 1'), el('th', '', 'Eng 2'));
    thead.append(hr);
    let prevCyc = null;
    for (const ph of eng.phases) {
      const tr = el('tr'), ptd = el('td');
      ptd.append(el('span', 'engph', ph.label || ph.group));
      if (ph.time_utc) ptd.append(el('span', 'engtm', ph.time_utc));
      const sub = [
        ph.alt_ft != null ? `${ph.alt_ft < 0 ? '-' + num(-ph.alt_ft) : num(ph.alt_ft)} ft` : '',
        ph.mach != null ? `M${ph.mach.toFixed(3)}` : '',
        ph.tat_c != null ? `${fmtSigned(ph.tat_c, 1)}°C` : '',
        ph.cycles != null && prevCyc != null && ph.cycles !== prevCyc ? `${num(ph.cycles)} cyc` : '',
      ].filter(Boolean).join(' · ');
      if (ph.cycles != null) prevCyc = ph.cycles;
      if (sub) ptd.append(el('span', 'engsub', sub));
      tr.append(ptd, engineCell(ph.eng1), engineCell(ph.eng2));
      tbody.append(tr);
    }
    tbl.append(thead, tbody);
    wrap.append(tbl);
    box.append(wrap);
  }
  if (eng.truncated) {
    const msg = eng.total_parts > 1 && eng.part < eng.total_parts
      ? `Part ${eng.part} of ${eng.total_parts} — remaining blocks not in this message.`
      : 'Truncated message — trailing blocks not received.';
    box.append(el('div', 'engnote', msg));
  }
  return box;
}

// ---- Airbus ECAM Engine/Warning Display (E/WD) for the right message details panel ------------------------
// SVG geometry uses only numeric values (never raw radio strings); every label and readout is built with el().
function ecamPt(cx, cy, r, deg) {
  const rad = (deg - 90) * Math.PI / 180;
  return [cx + r * Math.cos(rad), cy + r * Math.sin(rad)];
}
function ecamArcPath(cx, cy, r, a0, a1) {
  const [x0, y0] = ecamPt(cx, cy, r, a0), [x1, y1] = ecamPt(cx, cy, r, a1);
  const large = Math.abs(a1 - a0) > 180 ? 1 : 0;
  return `M${x0.toFixed(1)},${y0.toFixed(1)} A${r},${r} 0 ${large} 1 ${x1.toFixed(1)},${y1.toFixed(1)}`;
}
function ecamDialSvg({val, min, max, startDeg, sweepDeg, h, cx, cy, r, ticks, labels, warnFrom, redFrom, cmdVal, maxVal}) {
  const ang = v => startDeg + (Math.max(min, Math.min(max, Number(v))) - min) / (max - min) * sweepDeg;
  const endDeg = startDeg + sweepDeg;
  const hasVal = val != null && Number.isFinite(Number(val));
  const vNum = hasVal ? Number(val) : 0;
  const needleColor = !hasVal ? '#556' : redFrom != null && vNum >= redFrom ? '#ff3b30' : warnFrom != null && vNum >= warnFrom ? '#f5a623' : '#2ee86c';
  let g = `<path d="${ecamArcPath(cx, cy, r, startDeg, endDeg)}" fill="none" stroke="${hasVal ? '#d8e0ea' : '#4a5565'}" stroke-width="1.8" stroke-linecap="round"/>`;
  if (redFrom != null && redFrom < max) {
    g += `<path d="${ecamArcPath(cx, cy, r, ang(redFrom), endDeg)}" fill="none" stroke="#ff3b30" stroke-width="3.2" stroke-linecap="butt"/>`;
  }
  if (warnFrom != null) {
    const a = ang(warnFrom), [x0, y0] = ecamPt(cx, cy, r - 4, a), [x1, y1] = ecamPt(cx, cy, r + 3, a);
    g += `<line x1="${x0.toFixed(1)}" y1="${y0.toFixed(1)}" x2="${x1.toFixed(1)}" y2="${y1.toFixed(1)}" stroke="#f5a623" stroke-width="1.8"/>`;
  }
  for (const tk of ticks || []) {
    const a = ang(tk), [x0, y0] = ecamPt(cx, cy, r - 4.5, a), [x1, y1] = ecamPt(cx, cy, r, a);
    g += `<line x1="${x0.toFixed(1)}" y1="${y0.toFixed(1)}" x2="${x1.toFixed(1)}" y2="${y1.toFixed(1)}" stroke="#c9d4e0" stroke-width="1.2"/>`;
    if (labels && labels[tk] != null) {
      const [lx, ly] = ecamPt(cx, cy, r - 11.5, a);
      g += `<text x="${lx.toFixed(1)}" y="${(ly + 3).toFixed(1)}" fill="#c9d4e0" font-size="8.5" text-anchor="middle" font-family="ui-monospace,monospace">${Number(labels[tk])}</text>`;
    }
  }
  if (maxVal != null && Number.isFinite(Number(maxVal))) {
    const a = ang(maxVal), [x0, y0] = ecamPt(cx, cy, r + 0.5, a), [x1, y1] = ecamPt(cx, cy, r + 5.5, a);
    g += `<line x1="${x0.toFixed(1)}" y1="${y0.toFixed(1)}" x2="${x1.toFixed(1)}" y2="${y1.toFixed(1)}" stroke="#f5a623" stroke-width="2"/>`;
  }
  if (cmdVal != null && Number.isFinite(Number(cmdVal))) {
    const [bx, by] = ecamPt(cx, cy, r + 3.5, ang(cmdVal));
    g += `<circle cx="${bx.toFixed(1)}" cy="${by.toFixed(1)}" r="2.4" fill="none" stroke="#28d7f5" stroke-width="1.5"/>`;
  }
  if (hasVal) {
    const a = ang(vNum), [nx0, ny0] = ecamPt(cx, cy, 5, a), [nx1, ny1] = ecamPt(cx, cy, r - 1.5, a);
    g += `<line x1="${nx0.toFixed(1)}" y1="${ny0.toFixed(1)}" x2="${nx1.toFixed(1)}" y2="${ny1.toFixed(1)}" stroke="${needleColor}" stroke-width="2.4" stroke-linecap="round"/>`;
    g += `<circle cx="${cx}" cy="${cy}" r="3" fill="#0a0e14" stroke="${needleColor}" stroke-width="1.5"/>`;
  }
  return `<svg viewBox="0 0 112 ${h}" width="112" height="${h}" aria-hidden="true">${g}</svg>`;
}

function ecamSplitNum(v, dec) {
  const s = Number(v).toFixed(dec);
  const dot = s.indexOf('.');
  if (dot < 0) return [el('span', '', s)];
  return [el('span', '', s.slice(0, dot)), el('span', 'dec', s.slice(dot))];
}

function ecamKv(k, v, u) {
  const s = el('span', 'ecam-kv');
  if (k) s.append(el('span', 'ek', k));
  s.append(el('span', 'ev', v));
  if (u) s.append(el('span', 'eu', u));
  return s;
}

function ecamLabel(name, unit) {
  const d = el('div', 'ecam-lbl');
  d.append(el('span', 'en', name));
  if (unit) d.append(el('span', 'eu', unit));
  return d;
}

function ecamDialCell(spec, val, dec, boxCls, warnFrom, redFrom) {
  const wrap = el('div', 'ecam-dial');
  const svgWrap = el('div', 'ecam-svg');
  svgWrap.innerHTML = ecamDialSvg({...spec, val, warnFrom, redFrom});
  const cls = val == null ? 'miss' : redFrom != null && val >= redFrom ? 'red' : warnFrom != null && val >= warnFrom ? 'amber' : '';
  const box = el('div', `ecam-box${boxCls ? ' ' + boxCls : ''}${cls ? ' ' + cls : ''}`);
  if (val == null) box.textContent = 'XX';
  else box.append(...(dec > 0 ? ecamSplitNum(val, dec) : [el('span', '', String(Math.round(val)))]));
  wrap.append(svgWrap, box);
  return wrap;
}

function ecamDigCell(val, {dec = 0, barMax = 0, warnBelow = null, running = false} = {}) {
  const cell = el('div', 'ecam-digrow');
  const cls = val == null ? 'miss' : (warnBelow != null && running && val < warnBelow) ? 'amber' : '';
  const d = el('span', `ecam-dig${cls ? ' ' + cls : ''}`);
  if (val == null) d.textContent = '---';
  else if (dec > 0) d.append(...ecamSplitNum(val, dec));
  else d.textContent = num(val);
  cell.append(d);
  if (barMax > 0) {
    const bar = el('div', 'ecam-bar'), fill = el('i');
    const pct = val == null ? 0 : Math.max(0, Math.min(100, Number(val) / barMax * 100));
    fill.style.width = pct.toFixed(1) + '%';
    bar.append(fill);
    cell.append(bar);
  }
  return cell;
}

function ecamDefaultPhase(phases) {
  if (!phases || !phases.length) return -1;
  // Prefer Takeoff, else the highest-N1 phase with EGT, else the last phase.
  const to = phases.findIndex(p => /takeoff/i.test(p.label || ''));
  if (to >= 0) return to;
  let best = phases.length - 1, bestN1 = -1;
  phases.forEach((p, i) => {
    const n1 = Math.max(p.eng1 && p.eng1.n1_pct != null ? p.eng1.n1_pct : -1, p.eng2 && p.eng2.n1_pct != null ? p.eng2.n1_pct : -1);
    const hasEgt = (p.eng1 && p.eng1.egt_c != null) || (p.eng2 && p.eng2.egt_c != null);
    if (hasEgt && n1 > bestN1) { bestN1 = n1; best = i; }
  });
  return best;
}

function ecamView(eng) {
  const root = el('div', 'ecam');
  const phases = eng.phases || [];
  let active = ecamDefaultPhase(phases);
  const anyFF = phases.some(p => (p.eng1 && p.eng1.fuel_flow != null) || (p.eng2 && p.eng2.fuel_flow != null));
  const anyOil = phases.some(p => (p.eng1 && p.eng1.oil_press != null) || (p.eng2 && p.eng2.oil_press != null));
  const baseCyc = eng.engines && eng.engines[0] ? eng.engines[0].cycles : null;

  const top = el('div', 'ecam-top');
  const tabs = phases.length > 1 ? el('div', 'ecam-tabs') : null;
  if (tabs && tabs.setAttribute) tabs.setAttribute('role', 'tablist');
  const grid = el('div', 'ecam-grid');
  const foot = el('div', 'ecam-foot');

  const N1_SPEC = {min: 0, max: 100, startDeg: -135, sweepDeg: 215, h: 92, cx: 56, cy: 50, r: 38, ticks: [0, 20, 40, 60, 80, 100], labels: {20: 2, 40: 4, 60: 6, 80: 8, 100: 10}};
  const EGT_SPEC = {min: 0, max: 1000, startDeg: -115, sweepDeg: 200, h: 78, cx: 56, cy: 48, r: 36, ticks: [0, 400, 600, 800, 960, 1000]};

  function render() {
    const ph = active >= 0 ? phases[active] : null;
    const e1 = ph ? ph.eng1 : null, e2 = ph ? ph.eng2 : null;
    const env = eng.env || {};
    const alt = ph && ph.alt_ft != null ? ph.alt_ft : env.alt_ft;
    const tat = ph && ph.tat_c != null ? ph.tat_c : env.tat_c;
    const mach = ph && ph.mach != null ? ph.mach : env.mach;
    const cas = env.cas_kt;
    const timeStr = (ph && ph.time_utc) || eng.time_utc || '';

    const left = el('div');
    left.append(el('span', 'ecam-title', `${eng.aircraft || 'A320'} · ${eng.report_name || eng.report || 'ENGINE'}`));
    if (timeStr) left.append(el('span', 'ecam-time', timeStr));
    const cond = el('div', 'ecam-cond');
    if (alt != null) cond.append(ecamKv('ALT', alt < 0 ? '-' + num(-alt) : num(alt), 'FT'));
    if (cas != null) cond.append(ecamKv('CAS', String(cas), 'KT'));
    if (mach != null) cond.append(ecamKv('M', mach.toFixed(3).replace(/^0/, ''), ''));
    if (tat != null) cond.append(ecamKv('TAT', fmtSigned(tat, 1), '°C'));
    top.replaceChildren(left, cond);

    if (tabs) {
      tabs.replaceChildren(...phases.map((p, i) => {
        const b = el('button', 'ecam-tab' + (i === active ? ' active' : ''));
        b.type = 'button';
        if (b.setAttribute) {
          b.setAttribute('role', 'tab');
          b.setAttribute('aria-selected', String(i === active));
        }
        b.append(el('span', '', p.label || p.group));
        if (p.time_utc) b.append(el('span', 'et', p.time_utc.slice(0, 5) + 'Z'));
        b.onclick = () => { active = i; render(); };
        return b;
      }));
    }

    const cells = [
      el('div', 'ecam-colhd', 'ENG 1'), el('div', 'ecam-colhd', ''), el('div', 'ecam-colhd', 'ENG 2'),
      ecamDialCell({...N1_SPEC, cmdVal: e1 && e1.n1_cmd_pct, maxVal: e1 && e1.n1_max_pct}, e1 && e1.n1_pct, 1, '', 95, 100),
      ecamLabel('N1', '%'),
      ecamDialCell({...N1_SPEC, cmdVal: e2 && e2.n1_cmd_pct, maxVal: e2 && e2.n1_max_pct}, e2 && e2.n1_pct, 1, '', 95, 100),
      ecamDialCell(EGT_SPEC, e1 && e1.egt_c, 0, 'egt', 900, 960),
      ecamLabel('EGT', '°C'),
      ecamDialCell(EGT_SPEC, e2 && e2.egt_c, 0, 'egt', 900, 960),
      ecamDigCell(e1 && e1.n2_pct, {dec: 1, barMax: 100}),
      ecamLabel('N2', '%'),
      ecamDigCell(e2 && e2.n2_pct, {dec: 1, barMax: 100}),
    ];
    if (anyFF) {
      cells.push(ecamDigCell(e1 && e1.fuel_flow), ecamLabel('FF', 'PPH'), ecamDigCell(e2 && e2.fuel_flow));
    }
    if (anyOil) {
      cells.push(
        ecamDigCell(e1 && e1.oil_press, {warnBelow: 15, running: Boolean(e1 && e1.n2_pct != null && e1.n2_pct > 50)}),
        ecamLabel('OIL', 'PSI'),
        ecamDigCell(e2 && e2.oil_press, {warnBelow: 15, running: Boolean(e2 && e2.n2_pct != null && e2.n2_pct > 50)}),
      );
    }
    grid.replaceChildren(...cells);

    const fNodes = [];
    if (eng.engines && eng.engines.length) {
      const ids = el('div', 'ecam-ids');
      for (const x of eng.engines) {
        const hrs = ph && ph.hours != null ? ph.hours : x.hours;
        const cyc = ph && ph.cycles != null ? ph.cycles : x.cycles;
        const cycChanged = baseCyc != null && cyc != null && cyc !== baseCyc;
        const row = el('div');
        row.append(el('b', '', `ENG ${x.engine}`), el('span', '', [x.serial ? ` #${x.serial}` : '', hrs != null ? ` · ${num(hrs)}H` : ''].join('')));
        if (cyc != null) row.append(el('span', cycChanged ? 'cyc' : '', ` · ${num(cyc)}C`));
        ids.append(row);
      }
      fNodes.push(ids);
    }
    const meta = el('div', 'ecam-meta');
    if (env.gw_raw != null) meta.append(ecamKv('GW', num(env.gw_raw), ''));
    if (env.cg_pct != null) meta.append(ecamKv('CG', env.cg_pct.toFixed(1), '%'));
    if (env.dmu_sw) meta.append(ecamKv('DMU', env.dmu_sw, ''));
    if (meta.children.length) fNodes.push(meta);
    if (eng.truncated) {
      const memo = eng.total_parts > 1 && eng.part < eng.total_parts
        ? `PART ${eng.part}/${eng.total_parts} — REMAINING BLOCKS NOT IN THIS MESSAGE`
        : !phases.length
          ? 'TRUNCATED — ENGINE PARAMETER BLOCKS NOT RECEIVED'
          : 'TRUNCATED — TRAILING BLOCKS NOT RECEIVED';
      fNodes.push(el('div', 'ecam-memo', memo));
    }
    foot.replaceChildren(...fNodes);
    foot.hidden = !fNodes.length;
  }

  render();
  root.append(top, ...(tabs ? [tabs] : []), grid, foot);
  return root;
}

// ---- the routes a message draws --------------------------------------------------------------------------------
// Both maps draw what a chosen message says is ahead, the same way. The colours of the routes by kind:
const CLEARANCE_COLOR = '#0f766e', PDC_COLOR = '#b45309', WINDS_COLOR = '#1971c2', PLAN_COLOR = '#5c6b8a';
// What a report predicted: an ADS-C report lists the waypoints it expects to reach (with ETAs) and where the flight computer expects to be after a fixed
// time; a CPDLC or FMS position report names the next fixes. Drawn into `group` from the report's own position (a report with none draws nothing);
// `ll` puts a position on the map (the map page lets longitudes run past the date line).
const etaText = (m, secs) => secs == null ? '' : `ETA ${fmtTime(new Date(m.pos_t || m.t).getTime() + secs * 1000)} (+${Math.round(secs / 60)} min)`;
function drawPrediction(m, group, ll = (lat, lon) => [lat, lon]) {
  if (!m || m.lat == null) return;
  const here = ll(m.lat, m.lon);
  const route = (m.route || []).filter(p => p.kind !== 'fixed');
  if (route.length) {
    const c = SOURCES.adsc.color;
    L.polyline([here, ...route.map(p => ll(p.lat, p.lon))], {color: c, weight: 2, dashArray: '6 6', interactive: false}).addTo(group);
    for (const p of route) {
      L.circleMarker(ll(p.lat, p.lon), {radius: 5, color: c, weight: 2, fillColor: '#fff', fillOpacity: 1}).addTo(group).bindTooltip(tip(
        `${p.name ? p.name + ' \u2014 ' : ''}predicted ${p.kind === 'next' ? 'next waypoint' : 'waypoint after next'}`, etaText(m, p.eta_sec),
        p.name ? (p.name_src === 'learned' ? 'name from nav db (learned)' : 'name from nav db (2013 src)') : '(coordinates only)',
        `predicted by the report of ${fmtAgo(m.pos_t || m.t)}`));
    }
  }
  const proj = (m.route || []).find(p => p.kind === 'fixed');
  if (proj) {
    L.circleMarker(ll(proj.lat, proj.lon), {radius: 5, color: SOURCES.adsc.color, weight: 2, fillColor: SOURCES.adsc.color, fillOpacity: .35}).addTo(group).bindTooltip(tip(
      `FMS forecast${proj.eta_sec != null ? ' in ' + Math.round(proj.eta_sec / 60) + ' min' : ''}`, etaText(m, proj.eta_sec),
      `predicted by the report of ${fmtAgo(m.pos_t || m.t)}`));
  }
  const ahead = (m.waypoints || []).filter(w => w.role !== 'passed');
  if (ahead.length) {
    const c = SOURCES.cpdlc.color;
    L.polyline([here, ...ahead.map(w => ll(w.lat, w.lon))], {color: c, weight: 2, dashArray: '6 6', interactive: false}).addTo(group);
    for (const w of ahead) {
      L.circleMarker(ll(w.lat, w.lon), {radius: 9, color: c, weight: 2, fillOpacity: 0}).addTo(group).bindTooltip(tip(
        `${w.name} \u2014 ${(ROLE_TEXT[w.role] || (() => w.role))(w)}`, w.exact ? w.how : '\u26a0 ' + w.how, `${m.kind} report of ${fmtAgo(m.pos_t || m.t)}`));
    }
  }
}

// The route a message carries (the plan, clearance, request for winds, route sent to the aircraft or predicted route it sent, which the page gets as `p`:
// from the plans of the aircraft on the map page, in the message itself on the Heard page), in the colour of its kind, drawn apart from the flight's own
// plan so that it shows only while the message is selected. A message with no position still draws it.
function drawMessageRoute(p, m, group, ll = (lat, lon) => [lat, lon]) {
  if (!p || !p.points || p.points.length < 2) return;
  const named = p.kind === 'winds' || p.kind === 'route' || p.kind === 'profile';   // the route a request for winds names, one sent to the aircraft, or its predicted route: never the filed plan
  const color = p.kind === 'clearance' ? CLEARANCE_COLOR : p.kind === 'pdc' ? PDC_COLOR : named ? WINDS_COLOR : PLAN_COLOR;
  L.polyline(p.points.map(q => ll(q.lat, q.lon)), {color, weight: 3, dashArray: named ? '3 6' : '8 6', opacity: .85, interactive: false}).addTo(group);
  const what = named ? p.detail : p.kind === 'clearance' ? 'oceanic clearance' : p.kind === 'pdc' ? 'pre-departure clearance' : `planned route ${p.from || ''} \u2192 ${p.to || ''}`;
  p.points.forEach((q, i) => L.circleMarker(ll(q.lat, q.lon), {radius: q.kind === 'airport' ? 5 : 3.5, color, weight: 1.5, fillColor: '#fff', fillOpacity: 1}).addTo(group)
    .bindTooltip(tip(q.name, q.via && i < p.points.length - 1 ? `then ${q.via}` : '', what, `sent ${fmtAgo(m.t)}`,
      q.kind === 'fix' ? 'position from nav db' : q.kind === 'learned' ? 'position from nav db (learned)' : '',
      p.missing && p.missing.length && i === 0 ? `not placed: ${p.missing.join(', ')}` : '')));
}

// ---- the message details panel ---------------------------------------------------------------------------
// An icon on a message opens a side panel with how it reached us: the station (and where it is, from airframes.io's list, the same one the Stations
// page uses), the link, the frequency and the message and block numbers, then what we made of it and the raw text, each with a button to copy it.
// The page has the panel's markup (#msgpanel with #mptitle, #mpbody and #mpclose; the style is in common.css). Everything comes off the radio or the
// network, so it is put in as text, never as HTML. Returns {open(m), close(), isOpen()}: open again with another message to show that one.
const VERDICTS = {prompt: 'delivers promptly', sometimes: 'sometimes delivers late', late: 'often delivers late', unknown: 'too few timed messages to say how late'};
function mpSection(title, rows) {
  const h = el('h4', '', title), dl = el('dl', 'mpbox');   // each group reads as one block
  for (const [k, v] of rows.filter(r => r[1] != null && r[1] !== '')) {
    const dt = el('dt', '', k), dd = el('dd');
    if (v && v.href) {   // a link to another page: the Stations page selects the station named in the address
      const a = el('a', '', v.text);
      a.href = v.href; a.target = '_blank'; a.rel = 'noopener';
      dd.append(a);
    } else if (v && v.copy) {   // identifiers, side by side with a dot between: a double click copies one, unless it is not known (???)
      v.copy.forEach((id, i) => {
        if (i) dd.append(el('span', '', ' \u00b7 '));
        dd.append(id ? copyable(id) : el('span', '', '???'));
      });
      if (v.after) dd.append(document.createTextNode(v.after));
    } else dd.textContent = v;
    dl.append(dt, dd);
  }
  return [h, dl];
}

function mountMessagePanel() {
  let current = null, stations = {at: 0, by: new Map()};
  async function stationFor(ident) {
    if (!ident) return null;
    if (Date.now() - stations.at > 5 * 60000) {   // the list changes slowly: asked for at most every five minutes
      try {
        const d = await api('/api/stations');
        stations = {at: Date.now(), by: new Map((d.stations || []).map(x => [x.ident, x]))};
      } catch (e) { stations = {at: Date.now() - 4 * 60000, by: stations.by}; }   // not again for a minute
    }
    return stations.by.get(ident) || null;
  }
  async function open(m) {
    current = m.id;
    const notes = $('#notespanel');
    if (notes) notes.hidden = true;   // (the notes panel is on the same side, and one at a time)
    $('#mptitle').textContent = `Message \u00b7 ${(m.kind || '').replace('_', ' ')}${m.label ? ' \u00b7 label ' + m.label : ''}`;
    $('#msgpanel').hidden = false;
    const rt = reportTime(m);
    const station = await stationFor(m.station);
    if (current !== m.id) return;   // another message was opened while the list was fetched
    const place = station && station.known ? [station.lat != null ? `${latlonText(station.lat, station.lon)}${station.fuzzed ? ' (approximate)' : ''}` : '',
      station.nearest_airport ? `near ${station.nearest_airport}` : '', station.country].filter(Boolean).join(', ') : '';
    const reception = [
      ['Received', {copy: [fmtDay(m.t, true, true)], after: ` (${ago(m.t)})`}],   // a double click copies the time, to the second, as written
      rt !== m.t ? ['Report time', {copy: [fmtDay(rt, true, true)], after: m.time_note ? ' \u2014 ' + m.time_note : ''}] : null,
      ['Link', m.source],
      ['Frequency', m.freq != null ? `${m.freq.toFixed(3)} MHz` : ''],
      ['Signal', m.level != null ? `${m.level} dB` : ''],
      ['Heard', m.rx_count > 1 ? `${m.rx_count} times (stored once)` : m.rx_count === 1 ? 'once' : ''],
      ['Parts', partsSummary(m)],
    ].filter(Boolean);
    const stationRows = [
      ['Name', m.station ? {text: m.station, href: '/stations.html#' + encodeURIComponent(m.station)} : 'not recorded'],
      ['Location', place || (m.station ? (stations.by.size ? 'not in airframes.io\'s list' : 'unknown: the list of stations has not been fetched (the Stations page does that)') : '')],
      ['Receiver', station && station.known ? [station.application, station.source_type].filter(Boolean).join(', ') : ''],
      ['Timeliness', station && VERDICTS[station.verdict] ? VERDICTS[station.verdict] + (station.verdict === 'late' || station.verdict === 'sometimes' ? ` (median ${dur(station.median_s)} after the aircraft's own time)` : '') : ''],
    ];
    const ident = [
      ['Direction', m.dir === 'up' ? 'to the aircraft' : m.dir === 'down' ? 'from the aircraft' : m.dir],
      ['Label', m.label], ['Message number', m.msg_num], ['Block', m.block_id],
      ['Flight', [m.flight, m.callsign].filter(Boolean).join(' \u00b7 ')],
      // the aircraft the message was fetched for, always: the registration the message names, else the one airframes.io gave, and the address
      ['Aircraft', {copy: [m.tail || m.af_tail, m.hex]}],   // as the target list has them, the registration first, then the address: ??? for one we do not have
      ['Position', m.lat != null ? `${latlonText(m.lat, m.lon)}${m.alt_ft != null ? ', ' + num(m.alt_ft) + ' ft' : ''}` : ''],
    ];
    const decHead = document.createElement('h4'), kind = document.createElement('span'), decBox = document.createElement('div'), dec = document.createElement('div');
    decHead.textContent = 'Decoded';
    kind.className = 'mpkind';   // the kind, as the list shows it in grey
    kind.textContent = (m.kind || '').replace('_', ' ');
    decHead.className = 'mphead';
    decHead.append(kind, copyButton([m.summary, m.detail && m.detail !== m.summary ? m.detail : ''].filter(Boolean).join('\n'), 'the decoded text'));
    decBox.className = 'mpplain';
    dec.className = 'mpdec';
    dec.textContent = m.summary;
    decBox.append(dec);
    if (m.detail && m.detail !== m.summary) {   // the longer text the row shows when it is opened
      const more = document.createElement('pre');
      more.textContent = m.detail;
      decBox.append(more);
    }
    const rawHead = document.createElement('h4'), rawBox = document.createElement('div'), raw = document.createElement('pre');
    rawHead.className = 'mphead';   // the copy icon sits at the right of the heading
    rawHead.textContent = 'Raw text';
    rawHead.append(copyButton(m.raw, 'the raw text'));
    rawBox.className = 'mpplain';
    raw.textContent = m.raw;
    rawBox.append(raw);
    const engNodes = hasEngineData(m.engine) ? [el('h4', '', `Engine display${m.engine.report_name ? ' \u00b7 ' + m.engine.report_name : ''}`), ecamView(m.engine)] : [];
    const note = document.createElement('div');
    note.className = 'mpnote';
    note.textContent = 'Station details are airframes.io\'s; the Stations page has them for every station.';
    $('#mpbody').replaceChildren(...engNodes, ...mpSection('Reception', reception), ...mpSection('Station', stationRows), ...mpSection('Message', ident), decHead, decBox, rawHead, rawBox, note);
  }
  const close = () => { current = null; $('#msgpanel').hidden = true; };
  $('#mpclose').onclick = close;
  if (document.addEventListener) document.addEventListener('keydown', e => { if (e.key === 'Escape' && !$('#msgpanel').hidden) close(); });
  return {open, close, isOpen: () => !$('#msgpanel').hidden};
}

// ---- the aeroplane ------------------------------------------------------------------------------------------------
// The silhouette the maps draw an aircraft as, turned to its track: the markup for an icon of any size, colour and clarity.
const PLANE_PATH = 'M21 16v-2l-8-5V3.5c0-.83-.67-1.5-1.5-1.5S10 2.67 10 3.5V9l-8 5v2l8-2.5V19l-2 1.5V22l3.5-1 3.5 1v-1.5L13 19v-5.5l8 2.5z';
function planeSvg(track, {fill = '#c00', opacity = 1, size = 30, stroke = '#fff'} = {}) {
  const deg = Number.isFinite(Number(track)) ? Number(track) : 0;
  return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" style="transform: rotate(${deg}deg); opacity: ${Number(opacity)}">` +
    `<path d="${PLANE_PATH}" fill="${fill}" stroke="${stroke}" stroke-width="1.2" stroke-linejoin="round"/></svg>`;
}

// ---- the map under everything ----------------------------------------------------------------------------------------
// OpenStreetMap's tiles, from this server (which keeps them, if it is set to), to the zoom the map page goes to, on every map; and a hover that
// sits a little way from its point instead of touching it, so the point and the track around it stay in view.
function baseMap(id, options) {
  const map = L.map(id, options);
  L.tileLayer('/tiles/osm/{z}/{x}/{y}.png', {maxZoom: 18, attribution: '&copy; OpenStreetMap'}).addTo(map);
  if (L.Tooltip && L.Tooltip.mergeOptions) L.Tooltip.mergeOptions({offset: [16, 0]});
  return map;
}
