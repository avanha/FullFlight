// Behaviour of the settings screen (static/settings.html) and the tracker links it controls (common.js), run under node against a fake DOM.
// Run: node scripts/uitest-settings.js
const fs = require('fs'), vm = require('vm'), assert = require('assert'), path = require('path');
const dir = path.join(__dirname, '../internal/server/static');
const html = fs.readFileSync(path.join(dir, 'settings.html'), 'utf8');
const common = fs.readFileSync(path.join(dir, 'common.js'), 'utf8');
const src = common + '\n' + html.match(/<script>\n(\/\/ ---- the settings[\s\S]*?)<\/script>/)[1];

class El {
  constructor(tag) { this.tag = tag; this.children = []; this.textContent = ''; this.className = ''; this.hidden = true; this.style = {}; }
  append(...n) { this.children.push(...n); }
  replaceChildren(...n) { this.children = n; }
}
const all = n => [n, ...(n.children || []).flatMap(all)];
function world(stored = {}, broken = false) {
  const w = {byId: {}, stored};
  w.document = {querySelector: s => w.byId[s] ||= new El(s), createElement: t => new El(t), createTextNode: t => ({text: t})};
  const ls = broken ? {getItem() { throw new Error('no'); }, setItem() { throw new Error('no'); }}
    : {getItem: k => (k in stored ? stored[k] : null), setItem: (k, v) => { stored[k] = String(v); }};
  w.ctx = vm.createContext({document: w.document, localStorage: ls, console, Date, Math, JSON, Object, String, Number, Promise, Array, encodeURIComponent});
  vm.runInContext(src, w.ctx);
  return w;
}

// the default is FlightAware, by call sign, falling back to the registration; nothing to link without either
let w = world();
const url = (ids, which) => vm.runInContext(`trackerUrl(${JSON.stringify(ids)}${which ? `, '${which}'` : ''})`, w.ctx);
assert.strictEqual(url({callsign: 'CPA134', tail: 'B-LRM'}), 'https://www.flightaware.com/live/flight/CPA134');
assert.strictEqual(url({callsign: ' cpa 134 '}), 'https://www.flightaware.com/live/flight/CPA134', 'spaces and case do not matter');
assert.strictEqual(url({tail: 'N743SK'}), 'https://www.flightaware.com/live/flight/N743SK');
assert.strictEqual(url({}), null); assert.strictEqual(url({callsign: '', tail: undefined}), null);
// Flightradar24 the same way
assert.strictEqual(url({callsign: 'CPA134', tail: 'B-LRM'}, 'flightradar24'), 'https://www.flightradar24.com/CPA134', 'by call sign on both');
assert.strictEqual(url({tail: 'B-LRM'}, 'flightradar24'), 'https://www.flightradar24.com/B-LRM', 'by registration with no call sign');
assert.strictEqual(url({tail: 'N743SK'}, 'nonsense'), 'https://www.flightaware.com/live/flight/N743SK', 'an unknown site is the default');
assert.strictEqual(vm.runInContext("trackerLink({}, 'x')", w.ctx).tag, 'span', 'nothing to link: the text alone');

// the page: two choices, FlightAware chosen; choosing the other keeps it
let radios = () => all(w.byId['#trackers']).filter(e => e.tag === 'input');
assert.deepStrictEqual(radios().map(r => [r.value, r.checked]), [['flightaware', true], ['flightradar24', false]]);
assert.strictEqual(w.document.querySelector('#saved').hidden, true);
radios()[1].onchange();
assert.strictEqual(w.stored.tracker, 'flightradar24'); assert.strictEqual(w.document.querySelector('#saved').hidden, false);
assert.deepStrictEqual(radios().map(r => r.checked), [false, true]);
assert.strictEqual(url({callsign: 'CPA134', tail: 'B-LRM'}), 'https://www.flightradar24.com/CPA134', 'links follow the choice');
const l = vm.runInContext("trackerLink({callsign: 'CPA134', tail: 'B-LRM'}, 'CX134')", w.ctx);
assert.strictEqual(l.textContent, 'CX134'); assert.strictEqual(l.target, '_blank'); assert.match(l.title, /Flightradar24/);

// remembered on the next visit; a bad value, or no storage at all, is the default
assert.strictEqual(radios().length, 2);
w = world({tracker: 'flightradar24'}); assert.deepStrictEqual(radios().map(r => r.checked), [false, true]);
w = world({tracker: 'junk'}); assert.deepStrictEqual(radios().map(r => r.checked), [true, false]);
w = world({}, true); assert.deepStrictEqual(radios().map(r => r.checked), [true, false]); radios()[1].onchange();
console.log('settings page checks passed');
