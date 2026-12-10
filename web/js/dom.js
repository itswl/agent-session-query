// The one way anything reaches the page. Transcript text is other people's text: it
// becomes text nodes and attribute values here, never markup, so nothing it contains
// can turn into an element, a handler or a style.

import * as f from './format.js';

const SVG = 'http://www.w3.org/2000/svg';
const FORBIDDEN = new Set(['style', 'innerHTML', 'outerHTML', 'srcdoc']);

// href/src/action/formaction carry a URL: a caller bug or future caller passing
// transcript text here must not become a javascript: URL. Relative references
// (this site's own pages and API paths) and http(s)/mailto are the whole surface.
const URL_PROPS = new Set(['href', 'src', 'action', 'formaction']);
const URL_OK = /^(https?|mailto):/i;
function urlOK(v) {
  const s = String(v).replace(/^[\s\u0000-\u0020]+/, '');
  return !/^[a-z][a-z0-9+.-]*:/i.test(s) || URL_OK.test(s);
}

export function h(tag, props, ...children) {
  const el = document.createElement(tag);
  if (props) {
    for (const [k, v] of Object.entries(props)) {
      if (v == null || v === false) continue;
      if (FORBIDDEN.has(k)) throw new Error(`h: ${k} is not set this way`);
      if (URL_PROPS.has(k) && !urlOK(v)) continue;
      if (k === 'class') el.className = Array.isArray(v) ? v.filter(Boolean).join(' ') : v;
      else if (k === 'dataset') for (const [dk, dv] of Object.entries(v)) { if (dv != null) el.dataset[dk] = dv; }
      else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
      else if (k.includes('-') || !(k in el)) el.setAttribute(k, v === true ? '' : String(v));
      else el[k] = v;
    }
  }
  return add(el, children);
}

// fill replaces an element's children by the same rules as h(): false, null and '' are skipped.
export const fill = (el, ...children) => { el.replaceChildren(); return add(el, children); };

export function add(el, children) {
  for (const c of children.flat(Infinity)) {
    if (c == null || c === false || c === '') continue;
    el.append(c instanceof Node ? c : String(c));
  }
  return el;
}

// One path each, on a 24-point grid, drawn as a stroke.
const ICONS = {
  search: 'M17 11a6 6 0 1 1-12 0 6 6 0 0 1 12 0zM15.5 15.5 20 20',
  sun: 'M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7zM12 3v2M12 19v2M5.6 5.6 7 7M17 17l1.4 1.4M3 12h2M19 12h2M5.6 18.4 7 17M17 7l1.4-1.4',
  moon: 'M19.5 14.5A7.5 7.5 0 0 1 9.5 4.5a7.5 7.5 0 0 0 10 10z',
  copy: 'M9 9h10v11H9zM15 9V5H5v11h4',
  check: 'm5 12.5 4.5 4.5L19 7.5',
  x: 'M6 6l12 12M18 6 6 18',
  chevron: 'm9.5 6 6 6-6 6',
  down: 'M12 5v14M6 13l6 6 6-6',
  download: 'M12 4v11M7.5 10.5 12 15l4.5-4.5M5 20h14',
  logout: 'M10 4H5v16h5M15 8l4 4-4 4M19 12H9',
  alert: 'M12 4 21 20H3zM12 10v4.5M12 17.5v.01',
  help: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9.6 9.4a2.5 2.5 0 1 1 3.4 2.4c-.6.3-1 .8-1 1.5v.5M12 16.8v.01',
  filter: 'M4 6h16M7 12h10M10 18h4',
  arrow: 'M5 12h14M13 6l6 6-6 6',
  doc: 'M7 3h7l5 5v13H7zM14 3v5h5M10 13h6M10 17h6',
  star: 'M12 3.8l2.5 5.2 5.7.8-4.1 4 1 5.6-5.1-2.7-5.1 2.7 1-5.6-4.1-4 5.7-.8z',
  up: 'M12 19V5M6 11l6-6 6 6',
  back: 'M19 12H5M11 6l-6 6 6 6',
  prev: 'm6 15 6-6 6 6',
  next: 'm6 9 6 6 6-6',
  // The views
  now: 'M3 12h4l3-8 4 16 3-8h4',
  digest: 'M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01',
  failures: 'M8 3h8l5 5v8l-5 5H8l-5-5V8zM9 9l6 6M15 9l-6 6',
  files: 'M4 5h6l2 2h8v12H4zM4 9h16',
  usage: 'M5 20v-8M12 20V4M19 20v-6M3 20h18',
  // What a session offers
  brief: 'M14 4h6v6M20 4l-9 9M10 5H5v14h14v-5',
  keep: 'M6 3h12v18l-6-4-6 4z',
  clock: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2',
  reply: 'M9 10 4 15l5 5M4 15h9a7 7 0 0 0 7-7V5',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  menu: 'M4 7h16M4 12h16M4 17h16',
  expand: 'M8 4H4v4M16 4h4v4M8 20H4v-4M16 20h4v-4',
  external: 'M14 5h5v5M19 5l-8 8M17 14v5H5V7h5',
  folder: 'M3 6h6l2 2h10v11H3z',
  branch: 'M6 4v12M6 16a2 2 0 1 0 0 4 2 2 0 0 0 0-4zM18 4a2 2 0 1 0 0 4 2 2 0 0 0 0-4zM18 8v4a4 4 0 0 1-4 4H6',
  // What a tool call was for
  exec: 'M5 8l4 4-4 4M12 16h7',
  write: 'M4 20h4L19 9l-4-4L4 16zM13.5 6.5l4 4',
  read: 'M2.5 12s3.5-6 9.5-6 9.5 6 9.5 6-3.5 6-9.5 6-9.5-6-9.5-6zM12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z',
  net: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18',
  agent: 'M6 5v4a5 5 0 0 0 5 5h2a5 5 0 0 0 5-5V5M12 14v6M9 20h6',
  tool: 'M15 3a5 5 0 0 0-4.6 7L4 16.4A2 2 0 0 0 6.8 19.2l6.4-6.4A5 5 0 0 0 20 8l-2.8 2.8-2.8-2.8z',
};

const KIND_ICON = { exec: 'exec', write: 'write', read: 'read', search: 'search', net: 'net', agent: 'agent' };
export const kindIcon = (kind) => KIND_ICON[kind] || 'tool';

export function icon(name, cls = '') {
  const svg = document.createElementNS(SVG, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('class', 'icon ' + cls);
  const p = document.createElementNS(SVG, 'path');
  p.setAttribute('d', ICONS[name] || ICONS.tool);
  svg.append(p);
  return svg;
}

// A labelled store: instances such as "claude@box2" take the colour of their CLI. state, for
// a session whose agent stands somewhere, rings the mark in that state's colour (see lamp).
export const agentOf = (source, agent) => agent || String(source).split('@')[0];
export const mark = (source, agent, state) => h('span', { class: 'mark', dataset: { store: agentOf(source, agent), state } });
export const store = (source, agent) => h('span', { class: 'store' }, mark(source, agent), source);

// Where a session's agent stands, as a mark the eye tells apart without reading it — and by
// its shape as well as its colour. said is the words for a reader that does not see it; a
// mark with none (beside words that say it already) is decoration and nothing to read.
const LAMPED = new Set(['working', 'waiting', 'yours', 'live', 'bad', 'interrupted']);
export function lamp(state, said = '') {
  const known = LAMPED.has(state) ? state : 'fine';
  return h('span', { class: 'lamp', dataset: { state: known }, ...(said ? { role: 'img', 'aria-label': said } : { 'aria-hidden': 'true' }) });
}

// A time that says how long ago, kept current by tick(); the exact moment is its title.
export function time(at, as = 'rel') {
  const t = typeof at === 'number' ? at : f.when(at);
  if (!t) return null;
  const text = as === 'clock' ? f.clock(t) : as === 'stamp' ? f.stamp(t) : f.rel(t);
  return h('time', { dateTime: new Date(t).toISOString(), title: f.full(t), dataset: { rel: as === 'rel' ? t : null } }, text);
}

export function tick() {
  const now = Date.now();
  for (const el of document.querySelectorAll('time[data-rel]')) el.textContent = f.rel(+el.dataset.rel, now);
}

async function writeClipboard(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // Outside a secure context (a token-protected server reached over plain http) the
    // clipboard API is absent; the old selection route still works there
    const ta = h('textarea', { value: text, readOnly: true, class: 'offscreen', 'aria-hidden': 'true' });
    document.body.append(ta);
    ta.select();
    let ok = false;
    try { ok = document.execCommand('copy'); } catch { ok = false; }
    ta.remove();
    return ok;
  }
}

// toast says a thing for a moment — "Copied" — where the whole page's eye falls, and
// takes no click and no room.
function toast(said, tone = '') {
  document.querySelector('.toast')?.remove();
  const el = h('div', { class: ['toast', tone], role: 'status' }, icon(tone === 'bad' ? 'alert' : 'check'), said);
  document.body.append(el);
  setTimeout(() => el.remove(), 1800);
}

// copyText puts text on the clipboard and says so, for a menu item that folds away as it
// runs: a copy button says it beside itself, and has nowhere to once its menu is gone.
export async function copyText(text, what = 'Copied') {
  if (!text) return toast('Nothing to copy', 'bad');
  toast((await writeClipboard(text)) ? what : 'Copy failed', '');
}

export function copyButton(text, label = 'Copy') {
  const b = h('button', { type: 'button', class: 'copy', title: label, 'aria-label': label }, icon('copy'));
  let timer = 0;
  b.addEventListener('click', async () => {
    const ok = await writeClipboard(typeof text === 'function' ? text() : text);
    clearTimeout(timer);
    b.replaceChildren(icon(ok ? 'check' : 'x'), h('span', { class: 'copy-said', role: 'status' }, ok ? 'Copied' : 'Copy failed'));
    b.classList.toggle('failed', !ok);
    timer = setTimeout(() => { b.replaceChildren(icon('copy')); b.classList.remove('failed'); }, 1500);
  });
  return b;
}

// A button that shows and hides what it labels. The body is built on first opening: a
// turn holds hundreds of steps, and most are never opened.
export function disclosure({ cls, label, body, open = false }) {
  const panel = h('div', { class: 'disc-body', hidden: true });
  const btn = h('button', { type: 'button', class: 'disc', 'aria-expanded': 'false' }, icon('chevron', 'chev'), label);
  let built = false;
  btn.addEventListener('click', () => {
    const now = btn.getAttribute('aria-expanded') !== 'true';
    if (now && !built) { add(panel, [body()]); built = true; }
    btn.setAttribute('aria-expanded', String(now));
    panel.hidden = !now;
  });
  if (open) btn.click();
  return h('div', { class: ['disclosure', cls] }, btn, panel);
}

// Long text is cut to a number of lines with a way to read the rest. The estimate is
// from the text, not from layout, so nothing is measured.
export function clamp(content, text, lines) {
  let n = 0;
  for (const line of String(text).split('\n')) n += Math.max(1, Math.ceil(line.length / 90));
  if (n <= lines + 3) return content;
  content.classList.add('clamped');
  content.style.setProperty('--lines', lines);
  const btn = h('button', { type: 'button', class: 'more', 'aria-expanded': 'false' }, 'Show more');
  btn.addEventListener('click', () => {
    const open = content.classList.toggle('clamped') === false;
    btn.setAttribute('aria-expanded', String(open));
    btn.textContent = open ? 'Show less' : 'Show more';
  });
  return h('div', { class: 'clamp' }, content, btn);
}

// A panel keeps this far from the edges of the room it has, and opens this far from its
// button, as app.css draws it (top: calc(100% + 6px)).
const EDGE = 8;
const GAP = 6;

// fit says where a panel that drops from a button goes, so that it stays on screen. b is the
// button's box and natural the panel's size as the stylesheet draws it, both in pixels from
// the window's edges. room is where the panel may be: from lo to hi across, under roof and
// over floor — the window's edges, less what scrolls or clips around the panel, and the bars
// that stay put over the page. The panel stands by the edge of its button that align draws it
// by where it can, and is moved in from an edge of the room where it cannot; it goes under the
// button where there is room for it, and over the button where the room is above; and it is
// made no wider than the room, and no taller than the part of it it took — but never shorter
// than a few rows. most is the tallest the stylesheet draws it. A 0 is no cap of the panel's
// own: the stylesheet's stands. Nothing here is asked of the page, so it runs as it is in node.
export function fit(b, natural, room, { align = 'left', most = 520 } = {}) {
  const width = Math.min(natural.width, Math.max(0, room.hi - room.lo));
  const left = Math.min(Math.max(align === 'right' ? b.right - width : b.left, room.lo), room.hi - width);
  const height = Math.min(natural.height, most);
  const under = room.floor - b.bottom - GAP;
  const over = b.top - room.roof - GAP;
  const up = height > under && over > under;
  const tall = up ? over : under;
  return { left, up, maxWidth: width < natural.width ? width : 0, maxHeight: height > tall ? Math.max(96, tall) : 0 };
}

// A button and a panel that drops from it, kept on screen by fit: a click elsewhere or
// Escape closes it.
export function dropdown(button, panel, cls) {
  const wrap = h('div', { class: ['dropdown', cls] }, button, panel);
  panel.hidden = true;
  button.setAttribute('aria-expanded', 'false');
  const outside = (e) => { if (!wrap.contains(e.target)) set(false); };
  // Escape closes it wherever the focus is, before any view hears the key
  const escape = (e) => { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); set(false); button.focus(); } };
  // natural is the panel's size as the stylesheet draws it, and most the tallest the
  // stylesheet draws it: taken when the panel opens and when what it lists arrives or the
  // window changes shape — never on a scroll, since the taking could make the panel let go
  // of the place it was scrolled to
  let natural = null;
  let most = 520;
  let frame = 0;
  function measure() {
    // Read with what the last placing set taken off — the width and the height it was capped
    // to, the second of which would be read for the stylesheet's own limit — and that put
    // back at once, with the place the panel was scrolled to
    const had = [panel.style.maxWidth, panel.style.maxHeight];
    const at = panel.scrollTop;
    panel.style.maxWidth = '';
    panel.style.maxHeight = '';
    const r = panel.getBoundingClientRect();
    natural = { width: r.width, height: Math.max(r.height, panel.scrollHeight) };
    most = parseFloat(getComputedStyle(panel).maxHeight) || most;
    [panel.style.maxWidth, panel.style.maxHeight] = had;
    if (at) panel.scrollTop = at;
  }
  function place() {
    frame = 0;
    if (panel.hidden || !natural) return;
    const box = (el) => el.getBoundingClientRect();
    const b = box(wrap);
    const room = { lo: EDGE, hi: document.documentElement.clientWidth - EDGE, roof: EDGE, floor: innerHeight - EDGE };
    // Less what scrolls or clips around the panel — the rail on a desk, a sheet's body —
    // where the panel is cut off past the edge
    for (let el = wrap.parentElement; el && el !== document.body; el = el.parentElement) {
      const style = getComputedStyle(el);
      if (style.overflowX === 'visible' && style.overflowY === 'visible') continue;
      const r = box(el);
      room.lo = Math.max(room.lo, r.left + 2);
      room.hi = Math.min(room.hi, r.right - 2);
      room.roof = Math.max(room.roof, r.top + 2);
      room.floor = Math.min(room.floor, r.bottom - 2);
    }
    // Less the bars that stay put over the page, which a panel goes under and never over: one
    // below the button lowers the floor, one above it raises the roof
    for (const bar of document.querySelectorAll('.appbar, .tabbar')) {
      if (!bar.getClientRects().length) continue;
      const r = box(bar);
      if (r.top >= b.bottom) room.floor = Math.min(room.floor, r.top - EDGE);
      else if (r.bottom <= b.top) room.roof = Math.max(room.roof, r.bottom + GAP);
    }
    const style = getComputedStyle(panel);
    const where = fit(b, natural, room, { align: style.right === 'auto' ? 'left' : 'right', most });
    Object.assign(panel.style, {
      left: (where.left - b.left) + 'px', right: 'auto',
      maxWidth: where.maxWidth ? where.maxWidth + 'px' : '', minWidth: where.maxWidth ? '0' : '',
      maxHeight: where.maxHeight ? where.maxHeight + 'px' : '',
      top: where.up ? 'auto' : '', bottom: where.up ? `calc(100% + ${GAP}px)` : '',
    });
  }
  // What was placed is placed again as anything it was placed by moves: in the next frame,
  // so that a scroll under a finger places it once for a frame and not for every event
  const settle = () => { frame = 0; measure(); place(); };
  const moved = (e) => { if (!frame && !panel.contains(e.target)) frame = requestAnimationFrame(place); };
  const arrived = typeof ResizeObserver === 'function' ? new ResizeObserver(() => { if (!panel.hidden && !frame) frame = requestAnimationFrame(settle); }) : null;
  function set(open) {
    panel.hidden = !open;
    button.setAttribute('aria-expanded', String(open));
    const how = open ? 'addEventListener' : 'removeEventListener';
    document[how]('pointerdown', outside);
    document[how]('keydown', escape, true);
    window[how]('resize', settle);
    window[how]('scroll', moved, true);
    arrived?.[open ? 'observe' : 'unobserve'](panel);
    if (open) settle();
    else { cancelAnimationFrame(frame); frame = 0; natural = null; }
  }
  button.addEventListener('click', () => set(panel.hidden));
  panel.addEventListener('click', (e) => { if (e.target.closest('a')) set(false); });
  wrap.close = () => set(false);
  return wrap;
}

// menu is a dropdown of things to do or go to, from one button: each item is a link (href)
// or an action (run), with a heading (head) or a rule where one is asked for. An item with
// key is one of a set of choices — the themes: its mark (check) is where the choice is put.
export function menu(button, items, { cls = '', align = 'left', label } = {}) {
  if (label) button.setAttribute('aria-label', label);
  button.setAttribute('aria-haspopup', 'true');
  const panel = h('div', { class: ['menu', align === 'right' ? 'menu-right' : ''] },
    items.map((it) => !it ? h('hr') : it.head ? h('p', { class: 'menu-head' }, it.head)
      : h(it.href ? 'a' : 'button', { type: it.href ? null : 'button', href: it.href, download: it.download || null, class: 'menu-item', onclick: it.run, dataset: { key: it.key } },
        it.check && h('span', { class: 'menu-check' }), it.icon && icon(it.icon), h('span', { class: 'menu-text' }, it.label), it.more != null && h('span', { class: 'menu-more dim' }, it.more))));
  const drop = dropdown(button, panel, cls);
  // A thing done from the menu is done: the menu folds away, as it does for a link followed
  panel.addEventListener('click', (e) => { if (e.target.closest('.menu-item')) drop.close(); });
  return drop;
}

export const skeleton = (n, cls = 'row') =>
  h('div', { class: 'skeleton', 'aria-busy': 'true', 'aria-label': 'Loading' },
    Array.from({ length: n }, () => h('div', { class: 'skel skel-' + cls }, h('i'), h('i'), h('i'))));

export const errorBox = (err, retry) =>
  h('div', { class: 'error-box', role: 'alert' }, icon('alert'),
    h('p', null, err?.message || String(err)),
    retry && h('button', { type: 'button', class: 'btn', onclick: retry }, 'Retry'));

// stale is the line above a view drawn from an earlier answer that says a fresh one could
// not be had. What is drawn stays — a failure should not take away what was there — but is
// not passed off as current. say(err, retry) puts the line up; say() takes it down, as the
// next answer that arrives does. It is redrawn only when what it says changes, so that a
// failure repeated on every change is not announced on every change.
export function stale() {
  const el = h('p', { class: 'stale', role: 'status' });
  let said = '';
  const say = (err, retry) => {
    const text = err ? err.message || String(err) : '';
    if (text === said) return;
    said = text;
    fill(el, text && [icon('alert'), h('span', { class: 'dots' }, h('span', null, 'Could not refresh: ', text),
      h('button', { type: 'button', class: 'link-btn', onclick() { say(); retry(); } }, 'Retry'))]);
  };
  return { el, say };
}

export const empty = (title, ...hints) =>
  h('div', { class: 'empty' }, h('p', { class: 'empty-title' }, title), hints.filter(Boolean).map((x) => h('p', null, x)));

export const fact = (label, value, props) => h('div', { class: 'fact', ...props }, h('dt', null, label), h('dd', null, value));

export const reducedMotion = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

// choices is a row of links of which one is the current: a window, a filter.
export const choices = (label, opts) =>
  h('nav', { class: 'seg-group', 'aria-label': label },
    opts.map(([href, text, on]) => h('a', { class: 'seg-btn', href, 'aria-current': on ? 'true' : null }, text)));

// modal puts something over the page. What is beneath is made inert, so neither the pointer
// nor the keyboard reaches it; Escape and the scrim close it, the focus comes back to what
// opened it, and the tab stays inside. It is one way for the brief, the pack, the search and
// the help, so that all of them behave alike.
export function modal(content, { cls = '', label, opener, onClose, scrim = true } = {}) {
  const wrap = h('div', { class: ['modal', cls] });
  const box = h('div', { class: 'modal-box', role: 'dialog', 'aria-modal': 'true', 'aria-label': label, tabindex: -1 });
  const was = document.activeElement;
  const inerted = [];
  let closed = false;
  const close = () => {
    if (closed) return;
    closed = true;
    wrap.remove();
    for (const el of inerted) el.inert = false;
    document.removeEventListener('keydown', onKey, true);
    const back = was?.isConnected ? was : opener;
    back?.focus?.({ preventScroll: true });
    onClose?.();
  };
  // What the keyboard can reach in the box: what is on screen and not turned off
  const able = () => [...box.querySelectorAll('a[href], button:not([disabled]), input, [tabindex]:not([tabindex="-1"])')].filter((el) => !el.hidden && el.getClientRects().length);
  // The keys that scroll scroll the dialog, not the page beneath it: that page is inert,
  // and would be found somewhere else once the dialog is closed. Where the focus is,
  // something may scroll by itself — a list, the text of an input — and then the key is
  // left to it.
  const step = { ArrowDown: 48, ArrowUp: -48, PageDown: 0.9, PageUp: -0.9, End: Infinity, Home: 0 }; // a page is a share of the scroller's height
  const scrollable = (el) => /auto|scroll/.test(getComputedStyle(el).overflowY) && el.scrollHeight > el.clientHeight + 1;
  const room = (el, down) => (down ? el.scrollTop + el.clientHeight < el.scrollHeight - 1 : el.scrollTop > 0);
  const scrollsItself = (el, key) => {
    for (let at = el; at && at !== box; at = at.parentElement) {
      if (scrollable(at) && (key === 'Home' || key === 'End' || room(at, key === 'ArrowDown' || key === 'PageDown'))) return true;
    }
    return false;
  };
  // scrollKey takes a scrolling key when nothing between the focus and the box scrolls by
  // itself, and moves the dialog's own scroller: the box, or the first in it that can go that
  // way. The page beneath stays where it was.
  const scrollKey = (e) => {
    if (!(e.key in step) || e.ctrlKey || e.metaKey || e.altKey) return;
    const t = e.target;
    if (!(t instanceof Element) || t.closest('input, textarea, select') || t.isContentEditable || scrollsItself(t, e.key)) return;
    e.preventDefault();
    const by = step[e.key];
    const down = by > 0;
    for (const el of [box, ...box.querySelectorAll('*')]) {
      if (!scrollable(el) || (by !== Infinity && by !== 0 && !room(el, down))) continue;
      el.scrollTop = by === Infinity ? el.scrollHeight : by === 0 ? 0 : el.scrollTop + (Math.abs(by) < 1 ? Math.round(el.clientHeight * by) : by);
      break;
    }
  };
  const onKey = (e) => {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(); return; }
    if (e.key !== 'Tab') { scrollKey(e); return; }
    const inBox = able();
    if (!inBox.length) { e.preventDefault(); return; }
    const first = inBox[0];
    const last = inBox.at(-1);
    if (e.shiftKey && (document.activeElement === first || !box.contains(document.activeElement))) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && (document.activeElement === last || !box.contains(document.activeElement))) { e.preventDefault(); first.focus(); }
  };
  if (scrim) wrap.append(h('div', { class: 'scrim', onclick: close }));
  wrap.append(box);
  box.append(content);
  for (const el of document.body.children) {
    if (el === wrap || el.inert) continue;
    el.inert = true;
    inerted.push(el);
  }
  document.addEventListener('keydown', onKey, true);
  document.body.append(wrap);
  // The focus goes in with it — to the first thing in it that can hold it, or to the box —
  // so that what is over the page is what is read and keyed. What opened the modal may put
  // it somewhere of its own first, as the search does its box: then it is left there.
  queueMicrotask(() => {
    if (closed || box.contains(document.activeElement)) return;
    const first = able()[0];
    (first || box).focus({ preventScroll: true });
  });
  return { el: wrap, box, close };
}

// panel is what a modal is usually made of: a heading with what else is said of it and its
// actions at the top, and a body that scrolls. Wide screens draw it at the side.
//
// The body that scrolls is the one made here, and what is given as body sits in it: it must
// not be a .panel-body of its own. That would be a second scroll container with nothing of
// its own to scroll, and its overscroll-behavior keeps a wheel and a finger from reaching
// the one around it, so that the panel cannot be scrolled at all. The class is taken off.
export function panel({ title, sub, actions, body, cls = '', id = 'panel-title' }) {
  body.classList?.remove('panel-body');
  const head = h('header', { class: 'panel-head' },
    h('h2', { id }, title),
    sub && h('span', { class: 'panel-sub dim' }, sub),
    actions && h('div', { class: 'panel-actions' }, actions));
  const content = h('div', { class: 'panel-body' }, body);
  return { head, body: content, el: h('div', { class: ['panel', cls], role: 'group', 'aria-labelledby': id }, head, content) };
}
