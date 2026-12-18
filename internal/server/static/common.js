// What every page uses, so that the pages read and look the same: the small helpers (finding an element, building one, asking the API, telling a
// time or a number), the buttons that copy, the links between the pages, a table heading that sorts, and the action of watching an aircraft.
// Plain functions on the page, loaded before its own script. Whatever comes off the radio or the network is put in as text, never as HTML.

const $ = s => document.querySelector(s);
const el = (tag, cls, text) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text != null) e.textContent = text;
  return e;
};

// The API: JSON in and out; an error is thrown with what the server said. A 204 has no body.
async function api(path, opts) {
  const r = await fetch(path, opts);
  if (r.status === 204) return null;
  const j = await r.json().catch(() => null);
  if (!r.ok) throw new Error((j && j.error) || r.statusText);
  return j;
}
const send = (method, body) => ({method, headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});

// ---- times and numbers: always UTC, always written the same way ----------------------------------------
const fmt = t => new Date(t).toISOString().slice(0, 16).replace('T', ' ') + 'Z';          // 2026-10-30 18:48Z
const fmtTime = t => new Date(t).toISOString().slice(11, 19) + 'Z';                        // 18:48:05Z
const fmtDay = (t, secs, year) => new Date(t).toISOString().slice(year ? 0 : 5, secs ? 19 : 16).replace('T', ' ') + 'Z';   // 10-30 18:48Z, with seconds if asked, and the year (2026-10-30 18:48:05Z)
function ago(t) {
  const s = Math.max(0, Math.round((Date.now() - new Date(t)) / 1000));
  if (s < 90) return s + 's ago';
  if (s < 7200) return Math.round(s / 60) + 'm ago';
  if (s < 48 * 3600) return (s / 3600).toFixed(1).replace(/\.0$/, '') + 'h ago';
  return Math.round(s / 86400) + 'd ago';
}
// A time with how long ago it was, for a hover: "2026-10-30 18:48Z · 31m ago".
const fmtAgo = t => `${fmt(t)} · ${ago(t)}`;
const num = v => Math.round(Number(v || 0)).toLocaleString('en-US');
function bytes(n) {
  if (n < 1024) return `${n} B`;
  const u = ['KiB', 'MiB', 'GiB', 'TiB'];
  let v = n / 1024, i = 0;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return `${v.toFixed(v < 10 ? 1 : 0)} ${u[i]}`;
}
function dur(sec) {   // 1h05m, 4m09s
  if (sec >= 3600) return `${Math.floor(sec / 3600)}h${String(Math.floor(sec % 3600 / 60)).padStart(2, '0')}m`;
  return `${Math.floor(sec / 60)}m${String(sec % 60).padStart(2, '0')}s`;
}
const latlonText = (lat, lon) => `${Math.abs(lat).toFixed(2)}°${lat >= 0 ? 'N' : 'S'} ${Math.abs(lon).toFixed(2)}°${lon >= 0 ? 'E' : 'W'}`;
const altText = ft => (ft == null ? '' : 'FL' + String(Math.round(ft / 100)).padStart(3, '0'));

// Tooltip content as DOM nodes: one short line for each fact (lines that are empty are left out), and nothing parsed as HTML.
function tip(...lines) {
  const d = document.createElement('div');
  d.append(...lines.filter(Boolean).map(l => { const r = document.createElement('div'); r.textContent = l; return r; }));
  return d;
}

// ---- copying ------------------------------------------------------------------------------------------------
// The async clipboard API only exists on secure pages (https or localhost), so fall back to the old select-and-copy trick over plain http.
async function copyText(text) {
  try {
    if (navigator.clipboard && window.isSecureContext) { await navigator.clipboard.writeText(text); return true; }
  } catch (e) { /* fall through to the fallback */ }
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.style.position = 'fixed'; ta.style.opacity = '0';
  document.body.append(ta);
  ta.select();
  let ok = false;
  try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
  ta.remove();
  return ok;
}

function copyButton(text, what = text) {   // what: how the tooltip names it, for text too long to show
  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'copy';
  const reset = () => { b.textContent = '\u{1F4CB}'; b.title = `Copy ${what}`; };
  reset();
  b.onclick = async e => {
    e.stopPropagation();           // do not also select the row it is in
    const ok = await copyText(text);
    b.textContent = ok ? '✓' : '!';
    b.title = ok ? 'Copied' : 'Could not copy';
    setTimeout(reset, 1200);
  };
  return b;
}

// An identifier that a double click copies. Selecting it by hand does not last when the list is redrawn every few seconds and takes the
// selection with it, so the answer is a toast.
function copyable(text) {
  const e = document.createElement('span');
  e.textContent = text;
  e.title = 'Double-click to copy';
  e.ondblclick = async ev => {
    if (ev && ev.stopPropagation) ev.stopPropagation();
    const ok = await copyText(text);
    const t = document.createElement('div');
    t.className = 'toast';
    t.textContent = ok ? `Copied ${text}` : `Could not copy ${text}`;
    document.body.append(t);
    setTimeout(() => t.remove(), 1500);
  };
  return e;
}

// ---- links to a commercial flight tracker -------------------------------------------------------------------
// Which site a flight's link opens is the viewer's choice (the Settings page), kept in this browser. Both sites are opened by the airline's
// ICAO call sign (CPA134, as the aircraft broadcasts it), or by the registration when there is no call sign. A hex is not linked: neither
// site has a page address by hex that we could rely on.
const TRACKERS = {
  flightaware: {label: 'FlightAware', url: id => 'https://www.flightaware.com/live/flight/' + id},
  flightradar24: {label: 'Flightradar24', url: id => 'https://www.flightradar24.com/' + id},
};
const TRACKER_KEY = 'tracker';
function trackerPref() {
  try { const v = localStorage.getItem(TRACKER_KEY); if (v in TRACKERS) return v; } catch (e) { /* no storage: the default */ }
  return 'flightaware';
}
function setTrackerPref(v) {
  try { localStorage.setItem(TRACKER_KEY, v); } catch (e) { /* kept for this visit only */ }
}
// The address of the flight on the chosen site: {callsign, tail} as known, or null when neither is.
function trackerUrl(ids, which = trackerPref()) {
  const t = TRACKERS[which] || TRACKERS.flightaware;
  const clean = v => (v || '').replace(/\s+/g, '').toUpperCase();
  const id = clean(ids && ids.callsign) || clean(ids && ids.tail);
  return id ? t.url(encodeURIComponent(id)) : null;
}
// The text as a link that opens the flight in a new tab, or just the text (a span) when there is nothing to link. It does not take the
// click on a row with it. A link cannot also be double-clicked to copy, so a call sign written this way is not copyable.
function trackerLink(ids, text, which = trackerPref()) {
  const href = trackerUrl(ids, which);
  if (!href) return el('span', '', text);
  const a = document.createElement('a');
  a.className = 'tracker'; a.textContent = text; a.href = href; a.target = '_blank'; a.rel = 'noopener noreferrer';
  a.title = `Open on ${(TRACKERS[which] || TRACKERS.flightaware).label} in a new tab`;
  a.onclick = e => { if (e && e.stopPropagation) e.stopPropagation(); };
  return a;
}

// ---- the pages and the way between them ---------------------------------------------------------------------
// The map is the home page; every other page is in this list, which is what the map page's menu and every page's links are made from.
const PAGES = [
  {id: 'airframes', href: '/airframes.html', label: 'Airframes', title: 'Every aircraft we know of, with your notes'},
  {id: 'heard', href: '/heard.html', label: 'My station', short: 'Heard', title: 'The aircraft your own receiving station has heard in the last few minutes, and where they are (needs station: in config.yaml)'},
  {id: 'stations', href: '/stations.html', label: 'Stations', title: 'The receiving stations our messages came through: where they are, and how late they deliver'},
  {id: 'stats', href: '/stats.html', label: 'Stats', title: 'What we hold, how many requests we have made to other services, and how big things are'},
  {id: 'backfill', href: '/backfill.html', label: 'Position backfill', short: 'Backfill', title: "Fill in an aircraft's track from before we followed it, from adsb.lol's daily archives"},
  {id: 'settings', href: '/settings.html', label: 'Settings', title: 'Choices kept in this browser, such as which flight tracker the links open'},
];
// Fills the element #pagenav with the way back to the map, the home page (the map's menu has the other pages).
function mountNav() {
  const nav = $('#pagenav');
  if (!nav) return;
  const a = el('a', '', '← Map'); a.href = '/'; a.title = 'The map of the aircraft you are following';
  nav.replaceChildren(a);
}

// Run fn every ms, but not while the page is in a tab nobody is looking at.
function every(ms, fn) {
  return setInterval(() => { if (!(typeof document.hidden === 'boolean' && document.hidden)) fn(); }, ms);
}

// ---- how an airframe is written ---------------------------------------------------------------------------
const typeText = a => (a.type || '') + (a.type_manual ? '*' : '');   // a star: entered by hand
// The warning where an address is not the registration's (airframes.io once gave 9V-SFQ Pakistan's); nothing is polled by such an address.
function wrongAddress(a) {
  if (!a.hex_mismatch) return null;
  const w = el('small', 'warn', '\u26A0 wrong address?');
  w.title = a.hex_mismatch;
  return w;
}

// ---- tables -------------------------------------------------------------------------------------------------
// The heading row of a table that sorts. columns: {key, label, sortable (default true), down (a click on it first sorts the biggest first), cls}; state:
// {key, down}. A click on the heading of the column sorted by turns the order round; on another, sorts by that column. onSort is called after.
function sortHeads(row, columns, state, onSort) {
  row.replaceChildren(...columns.map(({key, label, sortable = true, down, cls}) => {
    const th = el('th', [sortable ? 'sortable' + (key === state.key ? ' on' + (state.down ? '' : ' up') : '') : '', cls].filter(Boolean).join(' '), label);
    if (sortable) th.onclick = () => {
      if (state.key === key) state.down = !state.down; else { state.key = key; state.down = !!down; }
      onSort();
    };
    return th;
  }));
}

// ---- watching ----------------------------------------------------------------------------------------------
// Start a watch on an aircraft: by its registration where we know one, since that is what people read; the hex goes along so nothing has to
// be looked up, and it is the watch's identity if the registration is one the watch list would not accept. It appears on the map page.
// Throws what the server said.
async function watchAircraft(a) {
  const post = input => fetch('/api/watches', send('POST', {input, hex: a.hex}));
  let r = a.tail ? await post('tail:' + a.tail) : null;
  if (!r || !r.ok) r = await post('hex:' + a.hex);   // no registration, or one the watch list will not take
  if (!r.ok) {
    const j = await r.json().catch(() => ({}));
    throw new Error((j && j.error) || r.statusText);
  }
}
// The Watch button of a row or a panel: disables itself while it asks, says why not on the page's #err, and calls done when the watch is made.
function watchButton(a, done, err = '#err') {
  const b = el('button', 'watchbtn', 'Watch');
  b.title = 'Start tracking this aircraft (by its registration, for the usual 36 hours)';
  b.onclick = async e => {
    if (e && e.stopPropagation) e.stopPropagation();
    b.disabled = true;
    $(err).textContent = '';
    try {
      await watchAircraft(a);
      await done();
    } catch (x) {
      $(err).textContent = `Could not watch ${a.tail || a.hex}: ${x.message}`;
      b.disabled = false;
    }
  };
  return b;
}

// ---- folding sections -----------------------------------------------------------------------------------------
// The sections of a side column (.acc, with a heading button #acchead-NAME and a chevron #chev-NAME) that fold away, as the map page's and the
// Heard page's do. Returns setAcc(name, open). onChange(name, open) is called after each, and the choice is kept (unless save is false).
function accordion(names, onChange, save = true) {
  const open = {};
  const setAcc = (name, on, keep = true) => {
    open[name] = on;
    $('#acc-' + name).classList.toggle('open', on);
    $('#chev-' + name).textContent = on ? '▾' : '▸';
    if (save && keep) { try { localStorage.setItem('acc-' + name, on ? '1' : '0'); } catch (e) { /* not kept: fine */ } }
    if (onChange) onChange(name, on, open);
  };
  for (const name of names) {
    let on = true;
    try { on = localStorage.getItem('acc-' + name) !== '0'; } catch (e) { /* default: open */ }
    setAcc(name, on, false);
    $('#acchead-' + name).onclick = () => setAcc(name, !open[name]);
  }
  setAcc.open = open;
  return setAcc;
}
