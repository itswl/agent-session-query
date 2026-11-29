// Now: the board — which sessions wait on the person, which are the person's move, which
// have an agent at work — what a window added up to, and beneath them the log of sessions,
// newest first. And the turns a search found, which share the list's filters: those live in
// the address, so a filtered view can be linked, and Back undoes a filter.

import { h, icon, mark, time, skeleton, errorBox, empty, fill, stale, dropdown, lamp } from '../dom.js';
import { api, qs, sessionHref, isAbort, onForget } from '../api.js';
import { go, savedY } from '../router.js';
import { health, coalesce, onStatus, status } from '../live.js';
import { needles, highlight, formsIn, placeOf } from '../md.js';
import * as f from '../format.js';
import { WINDOWS, span } from '../windows.js';
import * as seen from '../seen.js';
import * as projects from '../projects.js';
import { standing } from '../standing.js';
import { LANES, laneOf, lanes, apart, since, says, pulse, pulseWindow } from '../board.js';
import { openPack } from '../pack.js';

const PAGE = 50;
const HITS = 20;
// The windows every view offers (see windows.js); all time is no filter at all
const WHEN = WINDOWS.map(([k, name]) => [k === 'all' ? '' : k, name]);
// The board is an accordion wherever the shell has no rail (app.css, the phone): a lane's
// heading opens its rows and folds those of the others, and a lane shows fewer rows before
// it offers the rest
const narrow = matchMedia('(max-width: 899px)');
const most = () => (narrow.matches ? 2 : 4);

// Each list as it was left, by its address. Coming back to one — by Back from a session,
// by its link in the shell, by taking a filter off again — shows it at once, and then asks
// what has changed since. A search is kept for Back only: see start().
const KEPT = 12;
const kept = new Map();
const keyOf = (route) => (route.name === 'search' ? '/search?' : '/?') + route.query.toString();
onForget(() => { kept.clear(); });

function apiFilters(q) {
  const raw = q.get('since');
  return {
    source: q.get('source'), project: q.get('project'), branch: q.get('branch'),
    since: raw === 'today' ? f.localDate() : raw,
    archived: q.get('archived') === '1',
  };
}

// listFilters are the filters of the list alone, which a search does not take.
const listFilters = (q) => ({ agents: q.get('agents') === '1', state: q.get('state') });

// first is what the view asks for when it opens, so that it can be asked for ahead.
export const first = (query) => '/api/sessions' + qs({ ...apiFilters(query), ...listFilters(query), limit: PAGE });

// hrefWith is the current view's address with some parameters changed.
function hrefWith(route, changes) {
  const q = new URLSearchParams(route.query);
  for (const [k, v] of Object.entries(changes)) { if (v) q.set(k, v); else q.delete(k); }
  const s = q.toString();
  return (route.name === 'search' ? '/search' : '/') + (s ? '?' + s : '');
}

export function mount(main, route, ctx) {
  const v = {
    route, items: [], total: 0, sessions: 0, partial: null, missing: [], outside: null, end: false, sel: null, busy: null,
    rows: new Map(), renew: false, failed: false, base: 0, lists: null, board: null, boardFailed: false, pulse: [], pulseSince: '24h', openLane: '',
  };
  const searching = () => v.route.name === 'search';
  const narrowed = () => v.route.query.get('state'); // the list narrowed to where the agents stand: the board's place is then the list's
  const boarded = () => !searching() && !narrowed();

  const title = h('h1', { tabIndex: -1, id: 'list-title' }, 'Now');
  const count = h('span', { class: 'count' });
  const searchInput = h('input', { type: 'search', placeholder: 'Search every turn', 'aria-label': 'Search every turn', autocomplete: 'off', spellcheck: false, enterKeyHint: 'search' });
  const searchBox = h('form', { class: 'search-page', role: 'search' }, icon('search'), searchInput, h('kbd', { 'aria-hidden': 'true' }, '/'));
  const scopeBar = h('div', { class: 'scope' });
  const note = stale();
  const boardEl = h('section', { class: 'board', 'aria-label': 'Where the agents stand' });
  const pulseEl = h('p', { class: 'pulse' });
  const list = h('div', { class: 'list' });
  const more = h('div', { class: 'more-row' });
  main.append(h('div', { class: 'page now' },
    h('header', { class: 'view-head' }, h('div', { class: 'view-title' }, title, searchBox, count), scopeBar),
    note.el, boardEl, pulseEl,
    h('section', { class: 'log', 'aria-labelledby': 'list-title' }, list, more)));

  // A row is selected by its own link; its facts that are filters are links of their own
  list.addEventListener('focusin', (e) => {
    const row = e.target.closest('.row');
    if (row && !e.target.matches('.row-facts a')) select(row, false);
  });
  boardEl.addEventListener('focusin', (e) => {
    const row = e.target.closest('.b-row');
    if (row) select(row, false);
  });
  // A fact raised above a session's row link, so that its title shows on hover, opens the
  // session when clicked, as the rest of the row does
  list.addEventListener('click', (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.target.closest('a, button')) return;
    e.target.closest('.row')?.querySelector('.row-link')?.click();
  });
  const io = new IntersectionObserver((es) => { if (es.some((e) => e.isIntersecting) && !v.busy && !v.end && v.items.length) load(false); }, { rootMargin: '600px' });
  io.observe(more);
  // A phone's board is an accordion: a lane's heading opens its rows and folds those of the
  // others; a desk shows all three side by side
  boardEl.addEventListener('click', (e) => {
    const head = e.target.closest('.lane-head');
    if (!head || !narrow.matches) return;
    const lane = head.closest('.lane');
    v.openLane = lane.classList.contains('open') ? '' : lane.dataset.lane;
    renderBoard();
  });
  // Crossing from a phone to a desk asks again: a lane shows more rows there
  const onNarrow = () => { if (v.board) loadBoard(); };
  narrow.addEventListener('change', onNarrow);
  ctx.signal.addEventListener('abort', () => narrow.removeEventListener('change', onNarrow));

  // The filters list the stores health reports; they are drawn again when it changes. So
  // is a list that came back empty, which says when a store could not be read: the list
  // does not wait for the report, and is often answered first. A list that came back empty
  // says too, once nothing is being read, when no store held a session at all.
  let seenHealth = status.health;
  let seenReading = !!status.sync?.running;
  let saidEmpty = false;
  const offStatus = onStatus((st) => {
    const reading = !!st.sync?.running;
    const moved = reading !== seenReading;
    seenReading = reading;
    if (st.health && st.health !== seenHealth) {
      seenHealth = st.health;
      renderFilters();
    } else if (!moved) {
      return;
    }
    if (saidEmpty && !v.busy) renderList();
  });
  // A new visit marks the list against the last look of the one before
  const offVisit = seen.onVisit(() => { if (!v.busy && v.items.length) renderList(); });

  const words = () => needles(v.route.query.get('q') || '');

  function renderHead() {
    const q = v.route.query.get('q') || '';
    const s = searching();
    title.textContent = s ? 'Search' : 'Now';
    // In a search the box is the title; the heading stays for a reader that goes by them
    title.classList.toggle('sr', s);
    searchBox.hidden = !s;
    document.title = (s && q ? q + ' · ' : '') + title.textContent + ' · asq';
    const said = !v.items.length && !v.total ? '' : s ? `${f.plural(v.total, 'turn')} in ${f.plural(v.sessions, 'session')}` : f.plural(v.total, 'session');
    count.textContent = said;
  }

  // The search box keeps the address current as it is typed in: a search can be linked to
  let typing = 0;
  searchInput.addEventListener('input', () => {
    clearTimeout(typing);
    typing = setTimeout(() => {
      const q = searchInput.value.trim();
      const cur = v.route.query.get('q') || '';
      if (q === cur) return;
      if (!q && cur) return go(hrefWith(v.route, { q: '' }), { replace: true });
      go(hrefWith(v.route, { q }), { replace: true });
    }, 200);
  });
  searchInput.addEventListener('keydown', (e) => {
    // Out of the box and into what it found
    if (e.key === 'ArrowDown' && v.items.length) { e.preventDefault(); searchInput.blur(); key({ key: 'j', target: document.body }); }
  });

  // ---- the scope: the window, the project, the filters, and the way to hand the list on
  const filterPanel = h('div', { class: 'menu filters-menu' });
  const filterBtn = h('button', { type: 'button', class: 'btn' }, icon('filter'), 'Filters');
  const filterDrop = dropdown(filterBtn, filterPanel);
  const handOff = h('button', { type: 'button', class: 'btn', title: 'A pack of these sessions, as Markdown, for another agent' }, icon('brief'), 'Hand off');
  handOff.addEventListener('click', (e) => openPack({ filters: apiFilters(v.route.query), since: v.route.query.get('since') || '', label: 'this list', opener: e.currentTarget }));

  function renderScope() {
    const q = v.route.query;
    const sinceNow = q.get('since') || '';
    const odd = sinceNow && sinceNow !== 'all' && !WHEN.some(([k]) => k === sinceNow) ? sinceNow : '';
    const state = narrowed();
    const active = ['source', 'branch', 'archived', 'agents'].filter((k) => q.get(k)).length;
    filterBtn.replaceChildren(icon('filter'), active ? `Filters · ${active}` : 'Filters');
    fill(scopeBar,
      // a window the address names that is none of these — an older link's "today", a
      // date — is shown as the one in force, until another is chosen
      h('nav', { class: 'seg-group', 'aria-label': 'Window' },
        WHEN.map(([k, label]) => h('a', { class: 'seg-btn', href: hrefWith(v.route, { since: k }), 'aria-current': (sinceNow === 'all' ? '' : sinceNow) === k ? 'true' : null }, label)),
        odd && h('a', { class: 'seg-btn', href: hrefWith(v.route, { since: odd }), 'aria-current': 'true' }, odd === 'today' ? 'Today' : odd)),
      projects.picker(q.get('project') || '', (p) => hrefWith(v.route, { project: p })),
      filterDrop,
      state && h('a', { class: 'chip chip-on', href: hrefWith(v.route, { state: '' }), title: 'Every session, whatever its agent is doing' },
        lamp(state.split(',').includes('working') ? 'working' : 'yours', ''), stateName(state), icon('x')),
      !searching() && handOff);
  }

  const stateName = (state) => (state === 'working' ? 'At work' : state === 'waiting' ? 'Waiting on a call' : state === 'idle' ? 'Your turn' : 'Needs you');

  async function renderFilters() {
    const q = v.route.query;
    const hl = await health().catch(() => null);
    const on = (key, value) => (q.get(key) || '') === value;
    const item = (key, value, label, extra) => h('a', { class: 'menu-item', href: hrefWith(v.route, { [key]: on(key, value) && value ? '' : value }), 'aria-current': on(key, value) ? 'true' : null, title: extra?.title },
      h('span', { class: 'menu-check' }, on(key, value) && icon('check')), label, extra?.n != null && h('span', { class: 'menu-more dim' }, f.num(extra.n)));
    const flag = (key, label) => {
      const set = q.get(key) === '1';
      return h('a', { class: 'menu-item', href: hrefWith(v.route, { [key]: set ? '' : '1' }), 'aria-current': set ? 'true' : null },
        h('span', { class: 'menu-check' }, set && icon('check')), label);
    };
    const stores = (hl?.stores || []).filter((s) => s.found);
    // A store with a title is named by it — and where it is one of several under one title,
    // as a copy kept by asq or another instance is (claude@kept), it says its own name beside
    const one = (s) => s.title && s.source.includes('@') && h('span', { class: 'dim mono store-of' }, s.source);
    const branch = q.get('branch');
    fill(filterPanel,
      h('p', { class: 'menu-head' }, 'Store'),
      item('source', '', 'All stores'),
      stores.map((s) => item('source', s.source, [mark(s.source), s.title || s.source, one(s)], { n: s.sessions, title: `${f.plural(s.sessions, 'session')}, ${f.plural(s.transcripts, 'transcript')} with subagents and archived ones · ${s.location}` })),
      h('hr'),
      h('p', { class: 'menu-head' }, 'Include'),
      flag('archived', 'Archived sessions'),
      !searching() && flag('agents', 'Subagent transcripts'),
      branch && [h('hr'), h('p', { class: 'menu-head' }, 'Branch'), item('branch', '', 'All branches'), item('branch', branch, h('span', { class: 'branch' }, branch))]);
  }

  // ---- the board
  function renderBoard() {
    const show = boarded();
    boardEl.hidden = !show;
    if (!show) return;
    if (!v.board) {
      fill(boardEl, v.boardFailed
        ? h('p', { class: 'board-note', role: 'status' }, icon('alert'), 'Where the agents stand could not be had. ', h('button', { type: 'button', class: 'link-btn', onclick: loadBoard }, 'Try again'))
        : skeleton(3, 'lane'));
      return;
    }
    // A phone opens one lane at a time: the one opened, or the first that has anything in it
    const open = v.openLane || v.board.find((lane) => lane.total)?.key || '';
    fill(boardEl, v.board.map((lane) => {
      const isOpen = lane.key === open && lane.total > 0;
      const head = h(narrow.matches ? 'button' : 'div', { type: narrow.matches ? 'button' : null, class: 'lane-head', ...(narrow.matches ? { 'aria-expanded': String(isOpen) } : {}) },
        lamp(lane.key, lane.label), h('span', { class: 'lane-label' }, lane.label), h('span', { class: 'lane-n' }, f.num(lane.total)),
        narrow.matches && icon('chevron', 'chev lane-chev'));
      return h('section', { class: ['lane', 'lane-' + lane.key, narrow.matches && isOpen ? 'open' : ''], dataset: { lane: lane.key }, 'aria-labelledby': 'lane-' + lane.key },
        h('h2', { class: 'lane-h', id: 'lane-' + lane.key }, head),
        h('ul', { class: 'lane-rows' },
          lane.rows.map((s) => h('li', null, boardRow(s, lane.key))),
          lane.more > 0 && h('li', { class: 'lane-more-row' }, h('a', { class: 'lane-more', href: hrefWith(v.route, { state: lane.state }) },
            `${f.num(lane.more)} more`, icon('arrow')))),
        lane.total === 0 && h('p', { class: 'lane-none' }, lane.none));
    }));
    for (const a of boardEl.querySelectorAll('.b-row')) a.classList.toggle('selected', a.dataset.key === v.sel);
  }

  async function loadBoard() {
    if (!boarded()) return;
    const base = apiFilters(v.route.query);
    const signal = ctx.signal;
    const ask = (state) => api('/api/sessions' + qs({ ...base, state, limit: most() }), { signal });
    v.boardFailed = false;
    try {
      const [waiting, idle, working, day] = await Promise.all([
        ask('waiting'), ask('idle'), ask('working'),
        api('/api/digest' + qs({ since: pulseWindow(base.since), project: base.project }), { signal }),
      ]);
      v.lists = { waiting, yours: idle, working };
      v.board = lanes(v.lists, most());
      v.pulse = pulse(day.total);
      v.pulseSince = pulseWindow(base.since);
      renderBoard();
      renderPulse();
      renderList();
    } catch (e) {
      if (isAbort(e)) return;
      // What was drawn stays; said, when there is nothing
      v.boardFailed = true;
      if (!v.board) renderBoard();
    }
  }

  // The pulse is what the window added up to, figure by figure, each opening the view that
  // says more of it — in the same window, so that it goes with the reader
  function renderPulse() {
    const show = boarded() && v.pulse.length > 0;
    pulseEl.hidden = !show;
    if (!show) return;
    const w = v.pulseSince;
    const to = (path, extra) => path + qs({ since: w, project: v.route.query.get('project'), ...extra });
    fill(pulseEl, h('span', { class: 'pulse-window' }, `${span(w).replace(/^./, (c) => c.toUpperCase())}: `),
      v.pulse.map((p, i) => [i ? h('span', { class: 'pulse-sep', 'aria-hidden': 'true' }, '·') : null,
        p.to
          ? h('a', { class: ['pulse-item', p.open ? 'bad' : ''], href: p.to === 'sessions' ? hrefWith(v.route, { since: w }) : to(p.to, p.to === 'failures' && p.open ? { open: true } : null), title: p.title || null }, p.text)
          : h('span', { class: 'pulse-item' }, p.text)]));
  }

  // ---- the log
  function rowOf(item) {
    const key = item.ref;
    const sig = JSON.stringify(item);
    const had = v.rows.get(key);
    if (had?.sig === sig) return had.el;
    const el = searching() ? hitRow(item, words()) : sessionRow(item, v.base, v.route);
    v.rows.set(key, { sig, el });
    return el;
  }

  function renderList() {
    renderHead();
    const focused = list.contains(document.activeElement) ? document.activeElement : null;
    saidEmpty = !v.items.length;
    if (!v.items.length) {
      list.replaceChildren(emptyState());
    } else if (searching()) {
      list.replaceChildren(v.partial ? partialNote(v) : '', h('ol', { class: 'rows' }, v.items.map(rowOf)));
    } else {
      // What is on the board is not on the page twice. What changed since the last look is
      // marked, and a line runs above the first row older than it: at the foot of its day
      // when that row begins the next
      const base = seen.since('sessions');
      if (base !== v.base) { v.base = base; v.rows.clear(); }
      const rows = v.board ? apart(v.items, v.board) : v.items;
      const days = [];
      let lined = !base;
      for (const s of rows) {
        const at = f.when(s.updatedAt);
        if (!lined && at <= base) {
          lined = true;
          days.at(-1)?.rows.push(seenLine(base, () => { seen.markSeen('sessions'); renderList(); }));
        }
        const label = f.day(at || Date.now());
        if (days.at(-1)?.label !== label) days.push({ label, rows: [] });
        days.at(-1).rows.push(rowOf(s));
      }
      list.replaceChildren(...days.map((d) => h('section', { class: 'day' }, h('h2', { class: 'day-head' }, d.label), h('ol', { class: 'rows' }, d.rows))));
    }
    for (const row of list.querySelectorAll('.row')) row.classList.toggle('selected', row.dataset.key === v.sel);
    if (focused && list.contains(focused)) focused.focus({ preventScroll: true });
    more.replaceChildren(v.end || !v.items.length ? '' : h('button', { type: 'button', class: 'btn', onclick: () => load(false) }, 'Load more'));
  }

  function emptyState() {
    const q = v.route.query.get('q') || '';
    const filtered = ['source', 'project', 'branch', 'since', 'state'].some((k) => v.route.query.get(k));
    const warned = (status.health?.warnings || []).length;
    const clear = filtered && h('a', { href: hrefWith(v.route, { source: '', project: '', branch: '', since: '', state: '' }) }, 'Clear the filters');
    const none = !filtered && nothingFound();
    if (searching() && !q.trim()) {
      return empty('Search every turn of every session.', 'Words match what they begin, and other forms of an English word: "deploy" finds "deployment", "retries" finds "retried".',
        'Use "a phrase" in quotes, -word to exclude, and ask: reply: thinking: tool: output: title: to search one part of a turn.');
    }
    if (none) return none;
    if (searching() && v.outside) {
      // The filters, or archived sessions being left out, are what kept the search from
      // matching: said, and undone in one link
      const o = v.outside;
      const show = o.turns > 0 && h('a', { href: hrefWith(v.route, { source: '', project: '', branch: '', since: '', archived: o.archived ? '1' : v.route.query.get('archived') }) },
        o.filters?.length ? (o.archived ? 'Clear the filters and include archived sessions' : 'Clear the filters') : 'Include archived sessions');
      return empty(`${noTurn(o)} ${v.missing.length ? `holds ${quoted(v.missing)}` : `matches “${q}”`}.`, beyond(o), show || clear);
    }
    if (searching() && v.missing.length) {
      return empty(`No turn holds ${quoted(v.missing)}.`, 'Check the spelling, or try another word for it.', clear);
    }
    if (searching()) {
      return empty(`No turns match “${q}”.`, 'Try fewer words, a shorter word (words match what they begin), or drop a column prefix.', clear);
    }
    const state = v.route.query.get('state');
    if (state) {
      return empty(state === 'working' ? 'No agent is at work.' : state === 'waiting' ? 'Nothing is waiting on you.' : state === 'idle' ? 'No answer is waiting for you.' : 'Nothing is waiting on you.',
        'Where an agent stands is said for Claude Code, Codex, Gemini CLI, OpenCode and DeepSeek Harness, by what their transcripts say: at work for ten minutes after they were last written, waiting or done for a day.', clear);
    }
    return empty(filtered ? 'No sessions match these filters.' : 'No sessions yet.',
      warned ? `${f.plural(warned, 'store')} could not be read — see the notice above. This list may be incomplete.` : null,
      filtered ? clear : 'Sessions appear here as soon as an agent CLI on this machine writes one.');
  }

  // nothingFound says where asq looked, when no store it reads held a session and nothing
  // is being read: a service started without the variable that moves a CLI's store, or a
  // container with one mounted in the wrong place, finds none, and "No sessions yet" would
  // be all it said.
  function nothingFound() {
    const stores = f.looked(status.health, status.sync);
    if (!stores) return null;
    return h('div', { class: 'empty' },
      h('p', { class: 'empty-title' }, 'No CLI\'s sessions were found.'),
      h('p', null, 'asq looked in these places, on the machine it runs on:'),
      h('ul', { class: 'looked' }, stores.map((s) => h('li', null, h('span', { class: 'mono' }, s.location), ` — ${s.title || s.source}, ${s.state}`))),
      h('p', null, h('code', null, 'asq doctor'), ' on that machine says more. A store somewhere else is named with ', h('code', null, 'ASQ_PATH'),
        '. A service reads the variables that move a store (', h('code', null, 'CLAUDE_CONFIG_DIR'), ', ', h('code', null, 'CODEX_HOME'), ', …) from its own environment, not from a shell\'s.'));
  }

  async function load(reset) {
    v.busy?.abort();
    v.renew = false; // a list loaded afresh, or read on into, is folded into from now on
    const c = new AbortController();
    v.busy = c;
    const signal = AbortSignal.any([ctx.signal, c.signal]);
    const q = v.route.query.get('q') || '';
    if (reset) {
      v.items = [];
      v.total = 0;
      v.partial = null;
      v.missing = [];
      v.outside = null;
      v.end = false;
      saidEmpty = false;
      note.say();
      list.replaceChildren(skeleton(8, searching() ? 'hit' : 'row'));
      more.replaceChildren();
      renderHead();
    }
    try {
      if (searching() && !q.trim()) {
        v.end = true;
      } else if (searching()) {
        const r = await api('/api/search' + qs({ q, ...apiFilters(v.route.query), limit: HITS, offset: v.items.length }), { signal });
        v.items.push(...r.hits);
        v.total = r.total;
        v.sessions = r.sessions;
        v.partial = r.partial || null;
        v.missing = r.missing || [];
        v.outside = r.outside || null;
        v.end = r.hits.length < HITS;
      } else {
        const r = await api('/api/sessions' + qs({ ...apiFilters(v.route.query), ...listFilters(v.route.query), limit: PAGE, offset: v.items.length }), { signal });
        const have = new Set(v.items.map((s) => s.ref));
        v.items.push(...r.sessions.filter((s) => !have.has(s.ref)));
        v.total = r.total;
        v.end = r.sessions.length < PAGE;
      }
      v.failed = false;
      renderList();
    } catch (e) {
      if (isAbort(e)) return;
      if (reset) v.failed = true;
      (reset ? list : more).replaceChildren(errorBox(e, () => load(reset)));
    } finally {
      if (v.busy === c) v.busy = null;
    }
  }

  // A change refetches the first page and folds it into what is shown: rows already
  // on screen are patched where they stand, so neither the scroll nor the selection moves.
  // It is folded only where it joins what is shown — its last row is one shown already,
  // unchanged — so that nothing can lie unseen between the two. Otherwise the first page
  // replaces the list: a list come back to by a link rather than by Back, where what was
  // kept below may no longer match ("today" was yesterday) or be gone; a page that is the
  // whole list; and one of rows all new, past which there may be more. An empty list is
  // asked again like any other, so that a session appears in it as soon as an agent
  // writes one; and one whose first load failed shows the new error, not two.
  async function refresh() {
    if (searching()) return;
    loadBoard();
    if (v.busy) return changes();
    const c = new AbortController();
    v.busy = c;
    try {
      const r = await api('/api/sessions' + qs({ ...apiFilters(v.route.query), ...listFilters(v.route.query), limit: PAGE }), { signal: AbortSignal.any([ctx.signal, c.signal]) });
      const last = r.sessions.at(-1);
      const joins = r.sessions.length >= PAGE && v.items.some((s) => s.ref === last.ref && s.updatedAt === last.updatedAt);
      if (v.renew || !joins) {
        v.items = r.sessions;
        v.end = r.sessions.length < PAGE;
      } else {
        const fresh = new Set(r.sessions.map((s) => s.ref));
        const floor = f.when(last.updatedAt);
        v.items = [...r.sessions, ...v.items.filter((s) => !fresh.has(s.ref) && f.when(s.updatedAt) <= floor)];
      }
      v.renew = v.failed = false;
      v.total = r.total;
      note.say();
      renderList();
    } catch (e) {
      // What is drawn stays, and says it is from earlier; the next change asks again
      if (isAbort(e)) return;
      if (v.failed) {
        list.replaceChildren(errorBox(e, () => load(true)));
        more.replaceChildren();
      } else note.say(e, refresh);
    } finally {
      if (v.busy === c) v.busy = null;
    }
  }
  const changes = coalesce(refresh, 1000);

  // The keys step down the rows as they stand on the page: the board's, then the log's. On
  // a phone a lane folded away has no rows to step to.
  const rowsOf = () => [...boardEl.querySelectorAll(narrow.matches ? '.lane.open a.b-row' : 'a.b-row'), ...list.querySelectorAll('.row')];
  const linkOf = (row) => (row.matches('a') ? row : row.querySelector('a'));

  function select(row, focus = true) {
    v.sel = row.dataset.key;
    for (const r of document.querySelectorAll('.row.selected, .b-row.selected')) r.classList.remove('selected');
    row.classList.add('selected');
    if (focus) {
      linkOf(row).focus({ preventScroll: true });
      row.scrollIntoView({ block: 'nearest' });
    }
  }

  function start(how) {
    // A search is not a look at what changed: it is ranked, not dated, and is not marked
    if (searching()) seen.leave('sessions');
    else seen.look('sessions');
    renderScope();
    renderFilters();
    note.say();
    // The box says what the address asks, unless the reader is in it
    if (document.activeElement !== searchInput) searchInput.value = v.route.query.get('q') || '';
    const was = kept.get(keyOf(v.route));
    // A search is ranked, not dated, so what it found cannot be brought up to date row by
    // row: it comes back whole on Back, and is asked for afresh any other way
    if (was && (how === 'pop' || !searching())) {
      v.board = null;
      v.lists = null;
      Object.assign(v, was, { busy: null, rows: new Map(), renew: how !== 'pop', failed: false, boardFailed: false });
      renderBoard();
      renderPulse();
      renderList();
      // Back returns to where the list was read; a link to it starts at its top
      scrollTo(0, how === 'pop' ? savedY() ?? 0 : 0);
      refresh();
    } else {
      scrollTo(0, 0);
      v.board = null;
      v.lists = null;
      v.pulse = [];
      v.boardFailed = false;
      renderBoard();
      renderPulse();
      load(true);
      loadBoard();
    }
  }

  // remember keeps the list under the address it was shown at
  function remember() {
    v.busy?.abort();
    if (!v.items.length) return;
    const key = keyOf(v.route);
    kept.delete(key);
    kept.set(key, { items: v.items, total: v.total, sessions: v.sessions, partial: v.partial, missing: v.missing, outside: v.outside, end: v.end, sel: v.sel,
      // the board and the pulse as they stood, that Back finds the page as it was left
      board: v.board, lists: v.lists, pulse: v.pulse, pulseSince: v.pulseSince });
    if (kept.size > KEPT) kept.delete(kept.keys().next().value);
  }

  function key(e) {
    const rows = rowsOf();
    if (!rows.length) return false;
    let i = rows.findIndex((r) => r.dataset.key === v.sel);
    if (e.key === 'j' || e.key === 'ArrowDown') i = Math.min(rows.length - 1, i + 1);
    else if (e.key === 'k' || e.key === 'ArrowUp') i = Math.max(0, i - 1);
    else if (e.key === 'Enter' && i >= 0 && !e.target.closest('a, button')) { go(linkOf(rows[i]).href); return true; }
    else return false;
    select(rows[i]);
    if (i >= rows.length - 3 && !v.end && !v.busy) load(false);
    return true;
  }

  start(ctx.how);

  return {
    update(r, how) {
      if (r.name !== 'sessions' && r.name !== 'search') return false;
      const was = v.route;
      const moved = was.query.toString() !== r.query.toString() || was.name !== r.name;
      if (moved) remember();
      v.route = r;
      // a row links to its branch in the list as it is filtered
      if (moved) v.rows.clear();
      if (moved) start(how);
      else renderScope();
      return true;
    },
    changes,
    key,
    unmount() {
      io.disconnect();
      offStatus();
      offVisit();
      seen.leave('sessions');
      changes.cancel();
      clearTimeout(typing);
      remember();
    },
  };
}

// A session's row: its title, what was last asked and answered, and the facts worth
// scanning for. The title's link is stretched over the whole row; the facts that are
// filters — its store, its project, its branch — are links of their own above that.
function sessionRow(s, base, route) {
  const title = s.title || s.lastAsk || 'Untitled session';
  // A session its CLI did not name is titled by how its first ask begins: when that is its
  // last ask too, the line beneath would say it again, and the answer, after it, would not
  // fit on a phone
  const sub = s.title && !f.repeats(s.title, s.lastAsk) ? [s.lastAsk, s.answer] : [s.answer];
  const st = s.stats || {};
  const open = f.open(st) > 0 || !!s.error;
  const lane = laneOf(s);
  const q = route.query;
  const onBranch = s.branch && q.get('branch') === s.branch;
  const onStore = q.get('source') && q.get('source') === s.source;
  const fresh = base && f.when(s.updatedAt) > base ? (f.when(s.startedAt) > base ? 'new' : 'updated') : '';
  return h('li', { class: 'row', dataset: { key: s.ref, lane: lane || null, bad: open || null } },
    h('div', { class: 'row-main' },
      mark(s.source, s.agent, lane),
      h('span', { class: 'row-body' },
        h('span', { class: 'row-title' },
          h('a', { class: 'row-link', href: sessionHref(s.ref) }, title),
          fresh && h('span', { class: 'fresh', title: `${fresh === 'new' ? 'Begun' : 'Written to'} since you last looked, ${f.stamp(base)}` }, fresh),
          time(s.updatedAt)),
        sub.some(Boolean) && h('span', { class: 'row-sub' }, sub.filter(Boolean).join('  →  ')),
        h('span', { class: 'row-facts dots' },
          standing(s, s.live?.seq && st.turns ? sessionHref(s.ref, `${st.turns}.${s.live.seq}`) : null),
          h('a', { class: 'store-name', href: hrefWith(route, { source: onStore ? '' : s.source }), 'aria-current': onStore ? 'true' : null,
            title: onStore ? 'Every store' : `Only the sessions ${s.source} wrote` }, s.source),
          h('span', null, f.plural(st.turns, 'turn')),
          st.tools > 0 && h('span', null, f.plural(st.tools, 'tool call')),
          st.failures > 0 && h('span', { class: f.open(st) ? 'bad' : null, title: f.passedTitle }, f.failed(st)),
          s.error && h('span', { class: 'bad', title: `This transcript could not be read whole: ${s.error}` }, 'unreadable'),
          s.agents > 0 && h('span', null, f.plural(s.agents, 'subagent')),
          s.parent && h('span', null, s.parent.type || 'subagent'),
          s.cwd && h('a', { class: 'path', href: hrefWith(route, { project: s.cwd, branch: '' }), title: `Only the sessions that ran in ${s.cwd}` }, f.shortPath(s.cwd)),
          s.branch && h('a', { class: 'branch', href: hrefWith(route, { branch: onBranch ? '' : s.branch }), 'aria-current': onBranch ? 'true' : null,
            title: onBranch ? 'All branches' : `Only the sessions on ${s.branch}` }, s.branch),
          s.archived && h('span', null, 'archived')))));
}

// The line between what changed since the last visit and the rest, and the way to say it
// has been seen: the marks are against now from then on
const seenLine = (base, markSeen) =>
  h('li', { class: 'seen-line', role: 'separator', 'aria-label': `Changed since your last visit, ${f.stamp(base)}` },
    h('span', { class: 'dots' }, h('span', null, 'Changed since your last visit'), time(base, 'stamp')),
    h('button', { type: 'button', class: 'link-btn', onclick: markSeen }, 'Mark as seen'));

const quoted = (words, or = 'or') => words.map((w) => `“${w}”`).join(words.length === 2 ? ` ${or} ` : ', ');

// partialNote says that no turn holds every word of a search, and what the turns listed
// are instead: the closest, each with the words it lacks.
const partialNote = (v) => h('p', { class: 'notice warn partial-note', role: 'note' },
  `${noTurn(v.outside)} holds all ${v.partial.words} words${v.missing.length ? `; none holds ${quoted(v.missing)}` : ''}. ` +
  (v.outside ? beyond(v.outside) + ' ' : '') +
  `These are partial matches, closest first: the closest hold ${v.partial.held} of the ${v.partial.words}.`);

// noTurn begins what a search found none of: of the turns the filters select, when they
// left out turns that match it, or of those outside archived sessions.
const noTurn = (o) => (!o ? 'No turn' : o.filters?.length ? 'No turn these filters select' : 'No turn outside archived sessions');

// beyond says how many turns would match a search without the filters, or with archived
// sessions included — or, when none would, which of its words turns outside them hold.
const beyond = (o) => (o.turns ? `${f.plural(o.turns, 'turn')} in ${f.plural(o.sessions, o.archived ? 'archived session' : 'session')}${o.filters?.length ? ' outside them' : ''} ${o.turns === 1 ? 'matches' : 'match'}.`
  : o.held?.length ? `None outside them matches either, though some hold ${quoted(o.held, 'and')}.`
    : 'Nor does any outside them.');

// A row of the board: what the session is, where its agent stands and on what, and — on
// the right — for how long. A session that waits opens at the call it waits on; any other
// at its latest turn, its answer showing.
function boardRow(s, lane) {
  const st = s.stats || {};
  const at = lane === 'waiting' && s.live?.seq && st.turns ? `${st.turns}.${s.live.seq}` : st.turns ? String(st.turns) : null;
  const said = says(s, lane);
  const open = f.open(st) > 0 || !!s.error;
  return h('a', { class: 'b-row', href: sessionHref(s.ref, at), dataset: { key: s.ref } },
    mark(s.source, s.agent, lane),
    h('span', { class: 'b-main' },
      h('span', { class: 'b-title' }, s.title || f.firstLine(s.lastAsk, 120) || 'Untitled session'),
      h('span', { class: 'b-what' },
        said.lead && h('span', { class: 'b-lead' }, said.lead),
        // the call waited on is named after a colon, as the row's facts name it
        said.what && (said.code ? [': ', h('code', null, said.what)] : [' ', said.what])),
      h('span', { class: 'b-facts dots' },
        h('span', { class: 'store-name' }, s.source),
        s.cwd && h('span', { class: 'path', title: s.cwd }, f.shortPath(s.cwd)),
        open && h('span', { class: 'bad' }, st.failures ? f.failed(st) : 'unreadable'),
        s.agents > 0 && h('span', null, f.plural(s.agents, 'subagent')))),
    h('span', { class: 'b-since' }, since(s.live) || time(s.updatedAt)));
}

function hitRow(hit, query) {
  const s = hit.session;
  const words = formsIn(query, hit);
  const kind = (m) => (m.kind === 'tool' ? [m.tool || 'tool', m.part].filter(Boolean).join(' ') : m.kind);
  // A match in the ask is already marked in the ask shown above it, and one in the title in
  // the title
  const matches = (hit.matches || []).filter((m) => !(hit.ask && m.kind === 'prompt') && m.kind !== 'title');
  return h('li', { class: 'row hit', dataset: { key: hit.ref } },
    h('a', { class: 'row-main', href: sessionHref(s.ref, placeOf(hit)) },
      mark(s.source, s.agent),
      h('span', { class: 'row-body' },
        h('span', { class: 'row-title' }, s.title ? highlight(s.title, words) : 'Untitled session', h('span', { class: 'turn-no' }, ' #' + hit.turn)),
        hit.ask && h('span', { class: 'row-sub hit-ask' }, highlight(hit.ask, words)),
        h('span', { class: 'row-facts dots' },
          hit.lacks?.length > 0 && h('span', { class: 'lacks', title: 'A partial match: this turn does not hold these words' }, 'lacks ' + hit.lacks.join(' ')),
          h('span', { class: 'store-name' }, s.source),
          time(hit.at),
          hit.tools > 0 && h('span', null, f.plural(hit.tools, 'tool call')),
          hit.failures > 0 && h('span', { class: f.open(hit) ? 'bad' : null, title: f.passedTitle }, f.failed(hit)),
          hit.error && h('span', { class: 'bad', title: f.firstLine(hit.error, 300) }, 'error'),
          hit.interrupted && h('span', { class: 'lacks' }, 'interrupted'),
          s.cwd && h('span', { class: 'path', title: s.cwd }, f.shortPath(s.cwd))))),
    matches.length > 0 && h('ul', { class: 'matches' }, matches.map((m) =>
      h('li', null, h('a', { href: sessionHref(s.ref, `${hit.turn}.${m.seq}`) },
        h('span', { class: 'kind' }, kind(m)), h('span', { class: 'snippet' }, highlight(m.snippet, words)))))));
}
