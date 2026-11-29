// What a window's work added up to, per project.

import { h, icon, mark, time, skeleton, errorBox, empty, stale, fill } from '../dom.js';
import { api, qs, isAbort, last, sessionHref } from '../api.js';
import { coalesce } from '../live.js';
import * as f from '../format.js';
import { windowOf as windowIn, within, longer } from '../windows.js';
import * as projects from '../projects.js';
import { head } from '../report.js';

const KINDS = ['code', 'test', 'docs', 'config'];
const AGENT_TIME = 'How long agents worked: from each ask to the last thing the agent did, summed over the turns';

const windowOf = (query) => windowIn(query, '7d');

// first is what the view asks for when it opens, so that it can be asked for ahead.
export const first = (query) => '/api/digest' + qs({ since: windowOf(query), project: query.get('project') });

export function mount(main, route, ctx) {
  document.title = 'Digest · asq';
  const since = windowOf(route.query);
  const project = route.query.get('project') || '';
  const href = (changes) => '/digest' + qs({ since, project, ...changes });
  const path = first(route.query);
  let shown = null;
  const summary = h('div', { class: 'stats' });
  const body = h('div', { class: 'page-body' }, skeleton(5, 'block'));
  const note = stale();
  main.append(h('div', { class: 'page report' }, head({ title: 'Digest', since, project, href }), note.el, summary, body));

  // The window's figures. Each says its view: the sessions, the failures still open, where
  // the time and the tokens went, the files — in this window, in this project.
  const stat = (n, label, to, tone, title) => {
    const text = [h('span', { class: 'stat-n' }, n), h('span', { class: 'stat-l' }, label)];
    return h(to ? 'a' : 'span', { class: ['stat', tone || ''], href: to, title: title || null }, ...text);
  };
  const listAt = (extra) => '/' + qs({ project, since: since === 'all' ? '' : since, ...extra });
  const at = (view, extra) => '/' + view + qs({ project, since, ...extra });

  function show(r) {
    shown = r;
    const t = r.total;
    const tok = f.totalTokens(t.usage);
    const files = KINDS.reduce((n, k) => n + (t.changed?.[k] || 0), 0);
    const open = f.open(t);
    fill(summary,
      stat(f.num(t.sessions), 'sessions', listAt()),
      stat(f.num(t.turns), 'turns'),
      stat(f.num(t.tools), 'tool calls'),
      t.failures > 0 && stat(f.num(open), open === 1 ? 'failure still open' : 'failures still open', at('failures', { open: true }), open ? 'bad' : 'ok', f.failed(t, true)),
      stat(f.num(r.projects.length), 'projects'),
      t.agentMs > 0 && stat(f.work(t.agentMs), 'of agent time', at('usage'), '', AGENT_TIME),
      tok > 0 && stat(f.tokens(tok), 'tokens', at('usage'), '', `${f.num(tok)} tokens, ${f.pct(t.cacheHit)} from cache`),
      files > 0 && stat(f.num(files), 'files changed', at('files')));
    body.replaceChildren(...(r.projects.length
      ? [h('section', { class: 'block' },
          h('header', { class: 'block-head' }, h('h2', null, 'When agents worked'), h('span', { class: 'dim' }, 'by hour, on the clock of the machine asq runs on')),
          whenGrid(r.when)),
        h('h2', { class: 'block-head' }, 'Projects'),
        h('ol', { class: 'cards' }, r.projects.map((d) => entry(d, since)))]
      : [empty(`Nothing was asked${projects.within(project)}${within(since)}.`, longer(since))]));
  }

  async function load() {
    try {
      const r = await api(path, { signal: ctx.signal, keep: true });
      note.say();
      if (r !== shown) show(r);
    } catch (e) {
      if (isAbort(e)) return;
      // What is drawn stays, and says it is from earlier
      if (shown) note.say(e, load);
      else body.replaceChildren(errorBox(e, load));
    }
  }

  // What it showed last time is shown at once; the fresh digest replaces it when it comes
  if (last(path)) show(last(path));
  load();
  return { changes: coalesce(load, 5000) };
}

function entry(d, since) {
  // the project's sessions, in the window its figures are of; all time is no window
  const to = '/' + qs({ project: d.cwd, since: since === 'all' ? '' : since });
  const tok = f.totalTokens(d.usage);
  const changed = KINDS.filter((k) => d.changed?.[k]);
  const models = Object.entries(d.models || {}).sort((a, b) => b[1] - a[1]);
  const stores = Object.entries(d.sources || {}).sort((a, b) => b[1] - a[1]);
  const factRow = (label, value) => h('div', null, h('dt', null, label), h('dd', { class: 'dots' }, value));
  return h('li', { class: 'card d-project' },
    h('h3', { class: 'card-title' }, h('a', { href: to, title: d.cwd || null }, d.cwd ? f.shortPath(d.cwd) : '(no directory)')),
    d.cwd && h('p', { class: 'card-sub dim' }, d.cwd),
    h('p', { class: 'card-stats' },
      h('span', null, h('b', null, f.num(d.sessions)), ' sessions'),
      h('span', null, h('b', null, f.num(d.turns)), ' turns'),
      h('span', null, h('b', null, f.num(d.tools)), ' tool calls'),
      d.failures > 0 && h('span', { class: f.open(d) ? 'bad' : null, title: f.passedTitle }, f.failed(d)),
      d.agentMs > 0 && h('span', { title: AGENT_TIME }, `${f.work(d.agentMs)} of agent time`),
      tok > 0 && h('span', { title: `${f.num(tok)} tokens, ${f.pct(d.cacheHit)} from cache` }, `${f.tokens(tok)} tokens`)),
    h('dl', { class: 'card-facts' },
      changed.length > 0 && factRow('Changed', changed.map((k) => h('span', null, `${k} ${f.num(d.changed[k])}`))),
      models.length > 0 && factRow('Models', models.map(([m, n]) => h('span', { title: f.plural(n, 'model call') }, m))),
      stores.length > 0 && factRow('Stores', stores.map(([s, n]) => h('span', { class: 'store', title: f.plural(n, 'session') }, mark(s), s))),
      factRow('Active', [f.stamp(f.when(d.firstAt)), ' → ', f.stamp(f.when(d.lastAt))])),
    // The sessions behind the counts, the latest first, and how each ended; the rest are the
    // project's sessions in the window
    d.list?.length > 0 && h('ol', { class: 'mini-list' }, d.list.map(session)),
    d.list?.length > 0 && d.sessions > d.list.length && h('a', { class: 'more-link', href: to },
      f.plural(d.sessions - d.list.length, 'more session'), icon('arrow')));
}

const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
const hour = (n) => String(n % 24).padStart(2, '0') + ':00';

// When the agents worked: a row a weekday, a cell an hour of the server's clock, as dark as
// the time in it against the busiest, and each day's time at the end of its row
function whenGrid(grid) {
  const top = Math.max(0, ...(grid || []).flat());
  if (!top) return null;
  const level = (ms) => (ms > 0 ? Math.max(1, Math.round((ms / top) * 4)) : 0);
  return h('div', { class: 'when-wrap' }, h('table', { class: 'when-grid' },
    h('caption', { class: 'sr' }, 'When agents worked, by weekday and hour'),
    h('thead', null, h('tr', null, h('td'), grid[0].map((_, i) => h('th', { scope: 'col' }, i % 6 === 0 ? String(i) : '')), h('td'))),
    h('tbody', null, grid.map((row, d) => h('tr', null,
      h('th', { scope: 'row' }, DAYS[d]),
      row.map((ms, i) => {
        const said = `${DAYS[d]} ${hour(i)}–${hour(i + 1)}: ${ms > 0 ? f.work(ms) : 'none'}`;
        return h('td', { dataset: { level: String(level(ms)) }, title: said, 'aria-label': said });
      }),
      h('td', { class: 'n dim' }, f.work(row.reduce((n, ms) => n + ms, 0))))))));
}

function session(e) {
  return h('li', null, h('a', { class: 'mini', href: sessionHref(e.ref), title: e.ref },
    h('span', { class: 'mini-title' }, e.title || 'Untitled session', time(e.lastAt)),
    h('span', { class: 'mini-facts dots' },
      e.turns > 0 && h('span', null, f.plural(e.turns, 'turn')),
      e.tools > 0 && h('span', null, f.plural(e.tools, 'tool call')),
      e.agentMs > 0 && h('span', { title: AGENT_TIME }, f.work(e.agentMs)),
      e.failures > 0 && h('span', { class: f.open(e) ? 'bad' : null, title: f.passedTitle }, f.failed(e)),
      e.error && h('span', { class: 'bad', title: f.firstLine(e.error, 300) }, 'error'),
      e.interrupted && h('span', { class: 'warn' }, 'interrupted')),
    e.answer && h('span', { class: 'mini-sub' }, f.firstLine(e.answer, 300))));
}
