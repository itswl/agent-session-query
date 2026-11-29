// The search: one box over the page, opened from anywhere — `/`, ⌘K, the field in the rail,
// the glass on a phone's bar — that answers as it is typed in. It shows the best few turns;
// the rest, with everything a search can say about why it found what it did, is the search
// page (views/sessions.js), a step away at its foot.

import { h, icon, fill, modal, mark, skeleton, time } from './dom.js';
import { api, qs, sessionHref, isAbort } from './api.js';
import { go } from './router.js';
import { highlight, needles, formsIn, placeOf } from './md.js';
import * as f from './format.js';
import { VIEWS, withScope } from './scope.js';
import { laneOf } from './board.js';

const SHOWN = 7;
// A reference pasted whole — "claude/3f2a9c1e", with "#4" or "#4.31" on the end — is a
// place to go, not a thing to look for
const REF = /^([\w.-]+\/[\w.@-]+)(?:#(\d+(?:\.\d+)?))?$/;
const kindOf = (m) => (m.kind === 'tool' ? [m.tool || 'tool', m.part].filter(Boolean).join(' ') : m.kind);

// keep is what the search keeps of where it was opened from — the list's filters, or the
// project being followed; scope is that project when the view has none (scope.js).
export function open({ query = '', keep = {}, scope = {}, opener } = {}) {
  const input = h('input', {
    type: 'text', placeholder: 'Search every turn — or paste a session’s reference', 'aria-label': 'Search every turn',
    autocomplete: 'off', spellcheck: false, enterKeyHint: 'search', role: 'combobox', 'aria-expanded': 'true',
    'aria-controls': 'palette-list', 'aria-autocomplete': 'list',
  });
  const list = h('div', { class: 'palette-list', id: 'palette-list', role: 'listbox', 'aria-label': 'Results' });
  const said = h('p', { class: 'sr', role: 'status' });
  const foot = h('footer', { class: 'palette-foot' });
  const { close } = modal(
    h('div', { class: 'palette' },
      h('form', { class: 'palette-bar', role: 'search', onsubmit(e) { e.preventDefault(); choose(); } }, icon('search'), input, h('kbd', { 'aria-hidden': 'true' }, 'esc')),
      list, said, foot),
    { cls: 'palette-modal', label: 'Search every turn', opener });
  // The rest of the page is inert under the modal, so a link followed from here closes it
  // first; the router hears the click on the document after, and takes the address
  list.addEventListener('click', (e) => { if (e.target.closest('a')) close(); });

  let items = []; // what the arrows move through and Enter opens, commands and hits alike
  let sel = 0;
  let typing = 0;
  let ctrl = null;

  // The page with everything a search says: the same words, in the same sessions
  const page = (q) => '/search' + qs({ q, ...keep, project: keep.project ?? scope.project });

  function choose() {
    const it = items[sel];
    if (!it) return;
    close();
    go(it.href);
  }

  function move(d) {
    if (!items.length) return;
    sel = (sel + d + items.length) % items.length;
    markSel();
  }

  // The choice is said once, for a pointer and for a reader alike: the arrow is on it
  function markSel() {
    items.forEach((it, i) => {
      it.el.setAttribute('aria-selected', String(i === sel));
      it.el.id = 'palette-' + i;
    });
    input.setAttribute('aria-activedescendant', 'palette-' + sel);
    items[sel].el.scrollIntoView({ block: 'nearest' });
  }

  function show(nodes, text = '') {
    items = nodes.filter((n) => n.href);
    sel = 0;
    list.replaceChildren(...nodes.map((n) => n.el));
    said.textContent = text;
    if (items.length) markSel();
    else input.removeAttribute('aria-activedescendant');
  }

  // Before anything is typed — or with a reference pasted whole — the list is where a key
  // goes: the views, in the scope they were left in
  function commands() {
    const ref = REF.exec(input.value.trim());
    show(ref
      ? [{ el: item(sessionHref(ref[1], ref[2]), 'arrow', `Open ${ref[1]}${ref[2] ? ' at #' + ref[2] : ''}`), href: sessionHref(ref[1], ref[2]) }]
      : VIEWS.map((v) => ({ el: item(withScope(v.path, scope), v.icon, v.name), href: withScope(v.path, scope) })));
    fill(foot, h('p', { class: 'p-hint' },
      'Words match what they begin, and other forms of an English word. ',
      h('kbd', null, 'ask:'), ' ', h('kbd', null, 'reply:'), ' ', h('kbd', null, 'tool:'), ' ', h('kbd', null, 'output:'), ' look in one part of a turn; ',
      h('kbd', null, '"a phrase"'), ' and ', h('kbd', null, '-word'), ' as written. The help on the page (', h('kbd', null, '?'), ') says all of it.'));
  }

  function item(href, iconName, label, ...rest) {
    return h('a', { class: 'p-item p-command', role: 'option', href }, icon(iconName), h('span', { class: 'p-command-text' }, label), ...rest);
  }

  function miss(r) {
    const q = input.value.trim();
    const missing = r?.missing || [];
    show([h('div', { class: 'p-miss' },
      h('p', { class: 'p-miss-title' }, missing.length ? `No turn holds ${missing.map((w) => `“${w}”`).join(' or ')}.` : `No turn matches “${q}”.`),
      h('p', null, 'Check the spelling, or try a shorter word: words match what they begin. The search page says what else it looked past — the filters, archived sessions — and what came closest: ',
        h('a', { href: page(q) }, 'open it there'), '.'))]);
    fill(foot);
  }

  function found(r) {
    const words = needles(input.value.trim());
    const hits = r.hits || [];
    show(hits.map((hit) => {
      const s = hit.session;
      const forms = formsIn(words, hit);
      const matches = (hit.matches || []).filter((m) => !(hit.ask && m.kind === 'prompt') && m.kind !== 'title');
      const open = f.open(hit);
      const href = sessionHref(s.ref, placeOf(hit));
      const el = h('a', { class: 'p-item p-hit', role: 'option', href },
        mark(s.source, s.agent, laneOf(s)),
        h('span', { class: 'p-main' },
          h('span', { class: 'p-title' }, s.title ? highlight(s.title, words) : 'Untitled session', h('span', { class: 'turn-no' }, ' #' + hit.turn)),
          hit.ask && h('span', { class: 'p-ask' }, highlight(hit.ask, forms)),
          matches.length > 0 && h('span', { class: 'p-snip' }, h('span', { class: 'kind' }, kindOf(matches[0])), h('span', { class: 'snippet' }, highlight(matches[0].snippet, forms))),
          hit.lacks?.length > 0 && h('span', { class: 'lacks' }, 'lacks ' + hit.lacks.join(' '))),
        h('span', { class: 'p-meta' },
          time(hit.at),
          open > 0 && h('span', { class: 'bad', title: f.passedTitle }, `${f.num(open)} open`),
          hit.error && !open && h('span', { class: 'bad', title: f.firstLine(hit.error, 300) }, 'error'),
          hit.interrupted && h('span', { class: 'lacks' }, 'interrupted')));
      return { el, href };
    }), hits.length ? `${f.plural(r.total, 'turn')} in ${f.plural(r.sessions, 'session')}` : '');
    const q = input.value.trim();
    const partial = r.partial && `closest first: no turn holds all ${r.partial.words} words, these hold ${r.partial.held}`;
    fill(foot, h('span', { class: 'p-count' }, partial || `${f.plural(r.total, 'turn')} in ${f.plural(r.sessions, 'session')}`),
      h('a', { class: 'p-all', href: page(q) }, 'All results', icon('arrow')));
  }

  async function run() {
    clearTimeout(typing);
    typing = 0;
    ctrl?.abort();
    const q = input.value.trim();
    if (!q || REF.test(q)) return commands();
    list.replaceChildren(skeleton(3, 'hit'));
    foot.replaceChildren();
    input.removeAttribute('aria-activedescendant');
    const c = (ctrl = new AbortController());
    try {
      const r = await api('/api/search' + qs({ q, ...keep, limit: SHOWN }), { signal: c.signal });
      if (c === ctrl) (r.hits?.length ? found : miss)(r);
    } catch (e) {
      if (isAbort(e) || c !== ctrl) return;
      show([h('div', { class: 'p-miss' }, h('p', { class: 'p-miss-title' }, 'The search could not be run.'), h('p', null, e.message || String(e)),
        h('button', { type: 'button', class: 'btn', onclick: run }, 'Try again'))]);
      fill(foot);
    }
  }

  input.addEventListener('input', () => { clearTimeout(typing); typing = setTimeout(run, 200); });
  input.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); move(1); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); move(-1); }
  });
  input.value = query;
  if (query.trim()) run(); else commands();
  input.focus();
  input.select();
}
