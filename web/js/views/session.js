// One session as a timeline of turns. Only the outline is fetched up front — a session can
// be megabytes — and a turn's steps are fetched when it is opened.
//
// The reader is told where it is three ways: by the bar that stays at the top, which names
// the session and where its agent stands; by the outline of its turns on a wide screen, or
// the strip that draws them on any other; and by the line down the timeline, whose nodes
// say how each turn ended.

import { h, icon, mark, time, copyButton, copyText, clamp, skeleton, errorBox, empty, fact, menu, modal, panel, fill, reducedMotion, lamp, kindIcon } from '../dom.js';
import { api, qs, sessionApi, sessionHref, isAbort } from '../api.js';
import { go, savedY, back } from '../router.js';
import { coalesce } from '../live.js';
import { md, needles, highlight, formsIn, placeOf } from '../md.js';
import { steps, text, pictures } from './steps.js';
import * as f from '../format.js';
import { standing } from '../standing.js';
import { laneOf, labelOf } from '../board.js';

const titleOf = (s) => s.title || f.firstLine(s.lastAsk, 120) || 'Untitled session';
const sigOf = (t, at) => [t.endedAt, t.lastAt, t.steps, t.tools, t.failures, t.passedLater, t.interrupted, t.error, at, t.ask?.length, t.answer?.length, f.totalTokens(t.usage)].join('|');
const atBottom = () => innerHeight + scrollY >= document.documentElement.scrollHeight - 120;
const behavior = () => (reducedMotion() ? 'auto' : 'smooth');
const fine = matchMedia('(pointer: fine)');
// The outline of turns stands beside the timeline from this width; narrower, the strip
// stands in for it — and does on any width for a session too long to list
const wide = matchMedia('(min-width: 1180px)');
const OUTLINE_MAX = 300;
const FOUND = 100; // the turns a find asks for at a time: the most a search answers
const MODIFIERS = new Set(['Shift', 'Control', 'Alt', 'Meta', 'CapsLock', 'AltGraph']);

export function mount(main, route, ctx) {
  const ref = route.args.join('/');
  const base = sessionApi(ref);
  const v = { route, sess: null, agents: [], above: [], recs: [], byIndex: new Map(), cur: -1, follow: true, live: false, lastG: 0, count: '', countAt: 0, found: null, dockH: 0, failedOnly: false, scrollY: 0 };

  // ---- what stays at the top: the way back, the session, where its agent stands, and what
  // can be done with it
  const barTitle = h('span', { class: 'rbar-title' });
  const barState = h('span', { class: 'rbar-state' });
  const backBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Back', title: 'Back to the list or report (Esc)', onclick: back }, icon('back'));
  const findBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Find in this session', title: 'Find in this session (f)', 'aria-expanded': 'false', 'aria-controls': 's-find', onclick: () => openFind() }, icon('search'));
  const briefBtn = h('button', { type: 'button', class: 'btn', onclick: (e) => openBrief(e.currentTarget) }, icon('brief'), 'Brief');
  // Keep: a copy of the session in asq's own folder, which outlasts its CLI deleting it
  const keepBtn = h('button', { type: 'button', class: 'btn keep-btn', hidden: true, onclick: () => keepIt() });
  const moreBtn = menu(h('button', { type: 'button', class: 'icon-btn', title: 'More' }, icon('more', 'dots')), [
    { head: 'Export' },
    ...[['md', 'Markdown'], ['json', 'JSON'], ['jsonl', 'JSON Lines'], ['html', 'HTML page']].map(([fmt, label]) => ({ label, more: '.' + fmt, href: `${base}/export${qs({ format: fmt })}`, download: true })),
    null,
    { icon: 'copy', label: 'Copy the reference', run: () => copyText(v.sess?.ref || ref, 'Reference copied') },
    { icon: 'terminal', label: 'Copy the resume command', run: () => copyText(v.sess?.resume || v.sess?.resumeThere || '', 'Resume command copied') },
  ], { cls: 'rbar-menu', align: 'right', label: 'More' });
  const bar = h('div', { class: 'rbar' }, backBtn, barState, barTitle, h('span', { class: 'rbar-room' }), findBtn, briefBtn, keepBtn, moreBtn);

  // ---- the strip: every turn as a mark, as tall as the turn was long and in the colour of
  // how it ended. A pointer on it goes to the turn beneath; the keys step.
  const scrub = h('canvas', { class: 'scrub-canvas', 'aria-hidden': 'true' });
  const scrubEl = h('div', { class: 'scrub', tabindex: '0', role: 'slider', 'aria-label': 'Turns of this session', 'aria-valuemin': '0' }, scrub);
  const where = h('input', { type: 'text', inputMode: 'numeric', enterKeyHint: 'go', autocomplete: 'off', spellcheck: false,
    'aria-label': 'The turn in view; type a number to go to that turn', title: 'The turn in view — type a number to go to that turn' });
  const whereOf = h('span', { class: 'where-of' });
  const failBtn = h('button', { type: 'button', class: 'icon-btn fail-next', hidden: true, 'aria-label': 'The next failed turn', title: 'The next failed turn (x)', onclick: () => toFailed(1) }, icon('alert'));
  const scrubRow = h('div', { class: 'scrub-row' }, scrubEl,
    h('label', { class: 'where' }, '#', where, whereOf),
    h('span', { class: 'scrub-tools' }, failBtn,
      h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'To the top', title: 'To the top (g g)', onclick: () => toTop() }, icon('up')),
      h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'To the newest turn', title: 'To the newest turn', onclick: () => v.recs.length && jump(v.recs.length - 1, true) }, icon('down'))));

  // ---- the outline: each turn by its number, its ask and how it ended
  const outlineList = h('ol', { class: 'outline-list' });
  const failedOnlyBtn = h('button', { type: 'button', class: 'seg-btn', 'aria-pressed': 'false', title: 'Only the turns with a failure still open, or that ended on an error',
    onclick: () => { v.failedOnly = !v.failedOnly; layout(); } }, 'Failed only');
  const outline = h('nav', { class: 'outline', 'aria-label': 'Turns of this session', hidden: true },
    h('div', { class: 'outline-head' }, h('span', { class: 'outline-said' }), h('div', { class: 'seg-group' }, failedOnlyBtn)), outlineList);

  // Find in this session. The server searches every turn, opened or not — the browser's
  // own find sees only the steps of the turns that are open — and the turns it finds are
  // listed in the order of the session, each opening at the step the words are in.
  const findQ = h('input', { type: 'search', placeholder: 'Find in this session', 'aria-label': 'Find in this session', autocomplete: 'off', spellcheck: false, enterKeyHint: 'search' });
  const findSaid = h('span', { class: 'find-said', role: 'status' });
  const findPrev = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'The turn found before', title: 'The turn found before (Shift+Enter)', onclick: () => stepFound(-1) }, icon('prev'));
  const findNext = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'The next turn found', title: 'The next turn found (Enter)', onclick: () => stepFound(1) }, icon('next'));
  const findBar = h('form', { class: 'find-bar', role: 'search', onsubmit(e) { e.preventDefault(); } }, icon('search'), findQ, findSaid, findPrev, findNext,
    h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Close the find', title: 'Close (Esc)', onclick: () => closeFind() }, icon('x')));
  const findList = h('div', { class: 'find-list', hidden: true });
  const finder = h('div', { class: 's-find', id: 's-find', hidden: true }, findBar, findList);
  const dock = h('div', { class: 'dock' }, bar, scrubRow, finder);
  let typing = 0;
  findQ.addEventListener('input', () => { clearTimeout(typing); typing = setTimeout(runFind, 250); });
  // The list comes back when the box is gone back to, or clicked while it has the focus
  for (const ev of ['focus', 'click']) findQ.addEventListener(ev, () => { if (v.found) showList(true); });
  findQ.addEventListener('keydown', async (e) => {
    if (e.key === 'Escape') { e.preventDefault(); closeFind(); }
    if (e.key !== 'Enter') return;
    e.preventDefault();
    if (v.found?.q !== findQ.value.trim()) await runFind();
    stepFound(e.shiftKey ? -1 : 1, true);
  });
  findList.addEventListener('click', (e) => {
    const li = e.target.closest('a[href]')?.closest('[data-i]');
    if (!li || !v.found) return;
    // The router follows the link; the list folds away so that what it opens is seen
    v.found.at = +li.dataset.i;
    showList(false);
    renderFound();
  });
  const outside = (e) => { if (!finder.contains(e.target)) showList(false); };

  // ---- the head: what the session is
  const crumbs = h('nav', { class: 'crumbs', 'aria-label': 'Where this session ran' });
  const h1 = h('h1', { tabIndex: -1 }, ' ');
  const meta = h('div', { class: 's-meta dots' });
  // A phone has room for the first line of facts and a row of what can be done; the rest
  // is behind Details. A desk has all of it.
  const detailsBody = h('div', { class: 's-details-body' });
  const detailsHold = h('div', { class: 's-details', id: 's-details' }, detailsBody);
  const detailsBtn = h('button', { type: 'button', class: 'btn', 'aria-haspopup': 'dialog', onclick: () => openDetails() }, icon('chevron', 'chev'), 'Details');
  const phoneBrief = h('button', { type: 'button', class: 'btn', onclick: (e) => openBrief(e.currentTarget) }, icon('brief'), 'Brief');
  const phoneKeep = h('button', { type: 'button', class: 'btn keep-btn', hidden: true, onclick: () => keepIt() });
  const extra = h('div', { class: 's-extra' });
  const notice = h('div');
  const timeline = h('ol', { class: 'timeline', 'aria-label': 'Turns' });
  const article = h('article', { class: 'reader' }, dock, h('header', { class: 's-head' }, crumbs, h1, meta, h('div', { class: 's-actions' }, phoneBrief, phoneKeep, detailsBtn), detailsHold, extra),
    notice, h('div', { class: 'reader-body' }, outline, h('div', { class: 'reader-main' }, timeline)));
  main.append(article);
  // The pill that follows a session as it is written, or offers to
  const pill = h('button', { type: 'button', class: 'follow', hidden: true, 'aria-pressed': 'true' });
  pill.addEventListener('click', () => {
    v.follow = pill.dataset.mode !== 'on';
    if (v.follow) scrollTo({ top: document.documentElement.scrollHeight, behavior: behavior() });
    renderPill();
  });
  article.append(pill);
  // A turn or a step gone to lands clear of what stays at the top
  const sized = new ResizeObserver(() => { syncDock(); renderWhere(); });
  sized.observe(dock);
  // The bar names the session once the page's own title has scrolled away
  new IntersectionObserver(([e]) => article.classList.toggle('scrolled', !e.isIntersecting), { rootMargin: '-64px 0px 0px 0px' }).observe(h1);
  const onWide = () => layout();
  wide.addEventListener('change', onWide);
  ctx.signal.addEventListener('abort', () => wide.removeEventListener('change', onWide));
  document.addEventListener('themechange', drawScrub);

  where.addEventListener('focus', () => { v.whereWas = where.value; where.select(); });
  where.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') { e.preventDefault(); where.blur(); }
    if (e.key === 'Escape') { e.preventDefault(); where.value = v.whereWas; where.blur(); }
  });
  // A phone's number pad may have no key to send it: putting the keyboard away does
  where.addEventListener('change', () => {
    const n = parseInt(where.value, 10);
    if (n >= 0) toTurn(n);
  });
  where.addEventListener('blur', () => renderWhere());

  async function load() {
    timeline.replaceChildren(skeleton(4, 'turn'));
    try {
      const d = await api(base, { signal: ctx.signal });
      v.sess = d.session;
      v.agents = d.agents || [];
      v.above = d.above || [];
      renderHead();
      timeline.replaceChildren();
      for (const t of d.turns) addTurn(t);
      if (!d.turns.length) timeline.append(empty('This session holds no turns yet.'));
      layout();
      renderPill();
      renderNav();
      await reach(v.route.hash, ctx.how === 'pop' ? savedY() : null);
      renderWhere();
    } catch (e) {
      if (isAbort(e)) return;
      h1.textContent = e.status === 404 ? 'No such session' : 'This session could not be opened';
      meta.replaceChildren();
      scrubRow.hidden = true;
      timeline.replaceChildren(errorBox(e, e.status === 404 ? null : load));
    }
  }

  function renderHead() {
    const s = v.sess;
    const st = s.stats || {};
    const u = st.usage || {};
    const lane = laneOf(s);
    document.title = titleOf(s) + ' · asq';
    h1.textContent = titleOf(s);
    barTitle.textContent = titleOf(s);
    // The bar says where the agent stands only while there is something to stand at: a
    // session that is over has no lamp of its own there
    const words = standing(s, s.live?.seq && st.turns ? `#${st.turns}.${s.live.seq}` : null);
    fill(barState, words ? [lamp(lane, labelOf(lane)), words] : []);
    fill(meta,
      h('span', { class: 'store' }, mark(s.source, s.agent, lane), s.source),
      s.cwd && h('a', { class: 'path', href: '/' + qs({ project: s.cwd }), title: s.cwd }, f.shortPath(s.cwd)),
      s.branch && h('span', { class: 'branch' }, s.branch),
      s.model && h('span', null, s.model),
      s.version && h('span', { class: 'dim' }, 'v' + s.version),
      s.archived && h('span', null, 'archived'),
      s.kept === 'copy' && h('span', { title: 'Its CLI has deleted it: this is the copy asq kept' }, 'kept copy'),
      // what a session waits on is a step of its latest turn, which its turns are counted to
      standing(s, s.live?.seq && st.turns ? `#${st.turns}.${s.live.seq}` : null));
    fill(detailsBody,
      h('div', { class: 's-when' }, time(s.startedAt, 'stamp'), ' → ', time(s.updatedAt, 'stamp'), ' ', h('span', { class: 'dim' }, '(', time(s.updatedAt), ')')),
      h('dl', { class: 'totals' },
        fact('Turns', f.num(st.turns)),
        fact('Tool calls', f.num(st.tools)),
        fact('Failed', f.num(st.failures), { class: f.open(st) ? 'fact bad' : 'fact' }),
        st.passedLater > 0 && fact('Passed later', f.num(st.passedLater), { title: 'Calls that failed and whose command passed later, in that turn or the three after' }),
        fact('Tokens in', f.tokens(f.promptTokens(u)), { title: `${f.num(f.promptTokens(u))} prompt tokens: ${f.num(u.input)} new, ${f.num(u.cacheRead)} read from cache, ${f.num(u.cacheWrite)} written to cache` }),
        fact('Tokens out', f.tokens(u.output), { title: `${f.num(u.output)} output tokens${u.reasoning ? `, ${f.num(u.reasoning)} of them reasoning` : ''}` }),
        fact('Cache hit', f.pct(f.cacheHit(u))),
        st.costUsd > 0 && fact('Cost', f.cost(st.costUsd), { title: `$${st.costUsd}` })),
      s.resume && h('div', { class: 'resume' }, h('code', null, s.resume), copyButton(s.resume, 'Copy the resume command')),
      // Read from a store added by name: the command is for the machine it came from
      !s.resume && s.resumeThere && h('div', { class: 'resume' }, h('span', { class: 'dim there' }, `Where ${s.source} came from`),
        h('code', null, s.resumeThere), copyButton(s.resumeThere, `Copy the command that resumes it where ${s.source} came from`)),
      h('p', { class: 's-ref' }, h('span', { class: 'dim' }, 'Reference'), h('code', null, s.ref), copyButton(s.ref, 'Copy reference')));
    fill(extra,
      s.error && h('p', { class: 'notice warn' }, icon('alert'), h('span', null, 'This transcript could not be read whole: ', s.error)),
      v.agents.length > 0 && agentsList());
    renderKeep();
    renderCrumbs();
  }

  // Details are in the page on a desk and on a phone behind its button: the same nodes move
  function openDetails() {
    const closeBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Close' }, icon('x'));
    const p = panel({ title: 'Details', sub: v.sess && titleOf(v.sess), actions: [closeBtn], body: detailsBody, id: 'details-title' });
    const m = modal(p.el, { cls: 'sheet-modal', label: 'Details', opener: detailsBtn, onClose() { detailsHold.append(detailsBody); } });
    closeBtn.addEventListener('click', m.close);
  }

  // The Keep buttons say whether the session is kept, and keep it or stop. Kept as every
  // session of its CLI is, it is kept whatever is pressed here, and says so instead
  const keepBtns = [keepBtn, phoneKeep];
  function renderKeep() {
    const s = v.sess;
    if (!s) return;
    const on = s.kept === 'one' || s.kept === 'all';
    for (const b of keepBtns) {
      b.hidden = !s.keepable;
      b.setAttribute('aria-pressed', String(on));
      b.disabled = s.kept === 'all';
      b.title = s.kept === 'all' ? 'asq keeps a copy of every session of this CLI (asq keep --all)'
        : on ? 'asq keeps a copy of this session, and its subagents: press to stop'
        : 'Keep a copy of this session in asq\'s own folder, so that it stays when its CLI deletes it';
      b.replaceChildren(icon('keep', on ? 'filled' : ''), on ? 'Kept' : 'Keep');
    }
  }

  // While the request is on its way the button is busy, not disabled: a disabled button
  // loses the keyboard's focus to the page, and Enter pressed again would do nothing
  let keeping = false;
  async function keepIt() {
    if (keeping) return;
    const on = v.sess.kept !== 'one';
    keeping = true;
    for (const b of keepBtns) b.setAttribute('aria-disabled', 'true');
    try {
      const d = await api(`${base}/keep`, { method: 'POST', body: { keep: on }, signal: ctx.signal });
      v.sess = d.session;
      renderHead();
    } catch (e) {
      if (isAbort(e)) return;
      for (const b of keepBtns) {
        b.title = e.message;
        b.classList.add('failed');
        setTimeout(() => b.classList.remove('failed'), 1500);
      }
    } finally {
      keeping = false;
      for (const b of keepBtns) b.removeAttribute('aria-disabled');
    }
  }

  function agentsList() {
    const rows = v.agents.map((a) => h('li', null, h('a', { href: sessionHref(a.ref) },
      h('span', { class: 'agent-type' }, a.parent?.type || 'subagent'),
      h('span', { class: 'agent-title' }, titleOf(a)),
      h('span', { class: 'dim dots' }, h('span', null, f.plural(a.stats?.turns || 0, 'turn')), h('span', null, f.plural(a.stats?.tools || 0, 'tool call')),
        a.stats?.failures > 0 && h('span', { class: f.open(a.stats) ? 'bad' : null, title: f.passedTitle }, f.failed(a.stats)), a.agents > 0 && h('span', null, f.plural(a.agents, 'subagent'))))));
    const list = h('ul', { class: 'agents' }, rows);
    const many = rows.length > 6;
    if (many) list.classList.add('folded');
    return h('section', { class: 's-agents' }, h('h2', null, `Subagents (${rows.length})`), list,
      many && h('button', { type: 'button', class: 'link-btn', onclick() { this.textContent = list.classList.toggle('folded') ? `Show all ${rows.length}` : 'Show fewer'; } }, `Show all ${rows.length}`));
  }

  // A subagent's transcript sits beneath the session it ran in — and, for an agent
  // another agent started, beneath the agents between
  function renderCrumbs() {
    if (!v.above.length) return crumbs.replaceChildren();
    const links = v.above.map((p) => h('a', { href: sessionHref(p.ref), title: p.ref }, titleOf(p)));
    fill(crumbs, h('span', { class: 'dim' }, 'Subagent of '), links.flatMap((a, i) => (i ? [' › ', a] : [a])));
  }

  // Where the turn the agent is at stands — working, or waiting on a call — while the session
  // is said to; '' for any other turn. It is not over, and is not said to be fine
  const atWork = (t) => (t.index > 0 && t.index === v.sess?.stats?.turns && ['working', 'waiting'].includes(v.sess?.live?.state) ? v.sess.live.state : '');

  function addTurn(t) {
    const prev = v.recs.at(-1);
    const at = f.when(t.startedAt);
    if (at && (!prev?.at || !f.sameDay(prev.at, at))) timeline.append(h('li', { class: 't-day' }, f.day(at)));
    const rec = { t, sig: sigOf(t, atWork(t)), at, open: false, full: null, el: h('li', { class: 'turn', id: 't' + t.index, tabIndex: -1 }) };
    rec.stepsEl = h('div', { class: 'steps', id: 'steps-' + t.index, hidden: true });
    v.recs.push(rec);
    v.byIndex.set(t.index, rec);
    fillTurn(rec);
    timeline.append(rec.el);
  }

  const toggleLabel = (rec) => (rec.open ? 'Hide steps' : rec.t.steps ? f.plural(rec.t.steps, 'step') : rec.t.index === 0 ? 'Show' : 'Steps');

  function fillTurn(rec) {
    const t = rec.t;
    const zero = t.index === 0;
    const [status, said, why] = f.turnStatus(t, atWork(t));
    rec.status = status;
    const took = f.when(t.endedAt) - f.when(t.startedAt);
    rec.toggle = h('button', { type: 'button', class: 't-toggle', 'aria-expanded': String(rec.open), 'aria-controls': rec.stepsEl.id },
      icon('chevron', 'chev'), h('span', null, toggleLabel(rec)));
    rec.toggle.addEventListener('click', () => setOpen(rec, !rec.open));
    rec.askEl = !zero && t.ask ? h('div', { class: 't-ask' }, clamp(md(t.ask), t.ask, 12)) : null;
    rec.answerEl = t.answer ? h('div', { class: 't-answer', hidden: rec.open }, clamp(md(t.answer), t.answer, 20)) : null;
    const kinds = Object.entries(t.toolKinds || {}).sort((a, b) => b[1] - a[1]);
    const changed = (t.files || []).filter((x) => x.changed);
    // The files it changed are a list opened from its facts, not a title to point at, which a
    // phone has no pointer for; each opens Files at that path, for how it stands now
    rec.filesEl = changed.length ? h('ul', { class: 't-files', id: 'files-' + t.index, hidden: !rec.filesOpen },
      changed.map((x) => h('li', null, h('a', { href: '/files' + qs({ path: x.path, since: 'all' }), title: x.path }, f.beneath(x.path, v.sess?.cwd))))) : null;
    const tok = f.totalTokens(t.usage);
    rec.el.className = ['turn', zero && 'zero', rec.open && 'open', v.cur >= 0 && v.recs[v.cur] === rec && 'current'].filter(Boolean).join(' ');
    rec.el.dataset.status = status;
    fill(rec.el,
      h('div', { class: 't-head' },
        h('a', { class: 't-num', href: '#' + t.index, title: 'Go to this turn; copy the address to link to it' }, '#' + t.index),
        zero ? h('span', { class: 't-zero' }, 'Before the first ask') : time(t.startedAt, 'clock'),
        took > 0 && h('span', { class: 't-dur', title: 'From the ask to the last thing the agent did' }, f.dur(took)),
        h('span', { class: 't-status', dataset: { status }, title: why || null }, status === 'fine' ? h('span', { class: 'sr' }, said) : said),
        rec.toggle),
      rec.askEl,
      (kinds.length || changed.length || tok) ? h('div', { class: 't-facts dots' },
        kinds.map(([k, n]) => h('span', { class: 't-kind', title: f.plural(n, `${k} call`) }, icon(kindIcon(k)), `${k} ${n}`)),
        changed.length > 0 && h('span', null, h('button', { type: 'button', class: 'link-btn t-files-btn', 'aria-expanded': String(!!rec.filesOpen), 'aria-controls': 'files-' + t.index,
          onclick(e) {
            rec.filesOpen = !rec.filesOpen;
            rec.filesEl.hidden = !rec.filesOpen;
            e.currentTarget.setAttribute('aria-expanded', String(rec.filesOpen));
          } }, `${f.plural(changed.length, 'file')} changed`)),
        tok > 0 && h('span', { title: `${f.num(f.promptTokens(t.usage))} in · ${f.num(t.usage?.output)} out` }, `${f.tokens(tok)} tokens`),
        t.costUsd > 0 && h('span', null, f.cost(t.costUsd))) : null,
      rec.filesEl,
      rec.answerEl,
      rec.stepsEl);
  }

  async function setOpen(rec, open) {
    rec.open = open;
    rec.el.classList.toggle('open', open);
    rec.toggle.setAttribute('aria-expanded', String(open));
    rec.toggle.lastChild.textContent = toggleLabel(rec);
    rec.stepsEl.hidden = !open;
    if (rec.answerEl) rec.answerEl.hidden = open;
    if (!open) return;
    if (rec.full) renderSteps(rec);
    else await loadSteps(rec);
  }

  async function loadSteps(rec) {
    rec.ctrl?.abort();
    const c = (rec.ctrl = new AbortController());
    if (!rec.stepsEl.childElementCount) rec.stepsEl.replaceChildren(skeleton(3, 'step'));
    try {
      const d = await api(`${base}/turns${qs({ turns: rec.t.index })}`, { signal: AbortSignal.any([ctx.signal, c.signal]) });
      rec.full = d.turns[0] || { index: rec.t.index, items: [] };
      if (rec.open) renderSteps(rec);
    } catch (e) {
      if (!isAbort(e)) rec.stepsEl.replaceChildren(errorBox(e, () => loadSteps(rec)));
    }
  }

  function renderSteps(rec) {
    // What was open stays open when the steps are drawn again after a change
    const opened = new Set([...rec.stepsEl.querySelectorAll('.step > .disclosure > .disc[aria-expanded=true]')].map((b) => b.closest('.step').dataset.seq));
    const { nodes, ask } = steps(rec.full, { base, turn: rec.t.index, agents: v.agents, signal: ctx.signal });
    rec.stepsEl.replaceChildren(...(nodes.length ? nodes : [h('p', { class: 'dim' }, 'No steps were recorded in this turn.')]));
    for (const seq of opened) rec.stepsEl.querySelector(`#q${seq} > .disclosure > .disc[aria-expanded=false]`)?.click();
    // The outline carries the start of a long ask; the opened turn has all of it, and the
    // pictures pasted into it
    if (ask && rec.askEl && (ask.bytes || (ask.text || '').length > (rec.t.ask || '').length)) {
      rec.askEl.replaceChildren(clamp(text(ask, { base, signal: ctx.signal }, true), ask.text || '', 12));
    }
    rec.askEl?.querySelector(':scope > .thumbs')?.remove();
    const pasted = ask && rec.askEl && pictures(ask, { base });
    if (pasted) rec.askEl.append(pasted);
  }

  function flash(el) {
    el.classList.remove('flash');
    void el.offsetWidth; // restart the animation
    el.classList.add('flash');
  }

  // reach brings a turn (#4) or a step (#4.31) into view. A step named opens the turn's
  // steps to show it; a turn named leaves them as they are — an answer is what is usually
  // come for, and the steps hide it.
  async function reach(hash, y) {
    const hold = v.holdFocus;
    v.holdFocus = false;
    const m = /^(\d+)(?:\.(\d+))?$/.exec(hash || '');
    const rec = m && v.byIndex.get(+m[1]);
    if (!rec) {
      scrollTo(0, y ?? 0);
      return;
    }
    setCur(v.recs.indexOf(rec), false);
    if (m[2] != null && !rec.open) await setOpen(rec, true);
    let el = null;
    if (m[2] != null) {
      const seq = +m[2];
      el = rec.stepsEl.querySelector('#q' + seq);
      if (!el) {
        const group = [...rec.stepsEl.querySelectorAll('.copied')].find((g) => +g.dataset.from <= seq && seq <= +g.dataset.to);
        group?.querySelector('.disc[aria-expanded=false]')?.click();
        el = rec.stepsEl.querySelector('#q' + seq);
      }
      el?.querySelector(':scope > .disclosure > .disc[aria-expanded=false]')?.click();
    }
    const target = el || rec.el;
    if (y != null) scrollTo(0, y);
    else target.scrollIntoView({ block: el ? 'center' : 'start' });
    if (!hold) target.focus({ preventScroll: true });
    flash(target);
  }

  // setCur marks the turn the reader is at and brings it to the top of the view. The focus
  // goes with it — except when the strip sent it there: the strip keeps the focus, so that
  // the key after is its own too, and not the page's End, which is a scroll to the bottom
  const far = (to) => Math.abs(to - scrollY) > 2 * innerHeight;

  function setCur(i, scroll = true, how = behavior(), keep = false) {
    if (!v.recs[i]) return;
    v.recs[v.cur]?.el.classList.remove('current');
    v.cur = i;
    const el = v.recs[i].el;
    el.classList.add('current');
    if (scroll) {
      el.scrollIntoView({ block: 'start', behavior: how });
      if (!keep) el.focus({ preventScroll: true });
    }
  }

  // The line a turn is in view below: under the bar, and under what stays at the top of the
  // session with it
  const line = () => Math.max(56, dock.getBoundingClientRect().top + v.dockH + 8);

  // The turn a key acts on: the one moved to last, while it is on screen; else the first in
  // view. The turns stand in order down the page, so the first in view is looked for by halves.
  function current() {
    const y = line();
    const r = v.recs[v.cur]?.el.getBoundingClientRect();
    if (r && r.bottom > y && r.top < innerHeight) return v.cur;
    let lo = 0;
    let hi = v.recs.length - 1;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (v.recs[mid].el.getBoundingClientRect().bottom > y) hi = mid;
      else lo = mid + 1;
    }
    return lo;
  }

  function move(d) {
    if (!v.recs.length) return;
    const i = current();
    const onIt = v.cur === i;
    setCur(Math.min(v.recs.length - 1, Math.max(0, onIt ? i + d : i)));
  }

  // jump goes to a turn further off than the next, and marks where it landed. Far off, it
  // goes at once: gliding over a long session takes seconds and shows nothing worth seeing.
  function jump(i, atOnce = false, keep = false) {
    if (!v.recs[i]) return;
    setCur(i, true, atOnce || far(v.recs[i].el.getBoundingClientRect().top + scrollY) ? 'auto' : behavior(), keep);
    flash(v.recs[i].el);
  }

  function toTop() {
    scrollTo({ top: 0, behavior: far(0) ? 'auto' : behavior() });
  }

  // toTurn goes to turn n, or to the first after it when there is no turn n
  function toTurn(n) {
    if (!v.recs.length) return;
    const i = v.recs.findIndex((r) => r.t.index >= n);
    jump(i < 0 ? v.recs.length - 1 : i);
  }

  // toFailed goes to the next failed turn after the one in view, or before it, round from
  // the end to the start: one with a failure the same command did not pass later, or one
  // whose work ended on an error
  function toFailed(d) {
    const n = v.recs.length;
    const from = current();
    for (let k = 1; k <= n; k++) {
      const i = (((from + d * k) % n) + n) % n;
      if (f.wentWrong(v.recs[i].t)) return jump(i);
    }
  }

  function renderNav() {
    whereOf.textContent = v.recs.length ? '/ ' + v.recs.at(-1).t.index : '';
    failBtn.hidden = !v.recs.some((r) => f.wentWrong(r.t));
    scrubEl.setAttribute('aria-valuemax', String(Math.max(0, v.recs.length - 1)));
    renderWhere();
  }

  // The row's number follows the turn in view, except while one is being typed in it
  function renderWhere() {
    if (!v.recs.length || document.activeElement === where) return;
    const i = current();
    const n = String(v.recs[i].t.index);
    if (where.value !== n) where.value = n;
    scrubEl.setAttribute('aria-valuenow', String(i));
    scrubEl.setAttribute('aria-valuetext', `Turn ${n} of ${v.recs.at(-1).t.index}: ${f.firstLine(v.recs[i].t.ask || v.recs[i].t.answer, 80) || 'before the first ask'}`);
    // The outline marks the turn in view, and keeps it in sight unless it is being read
    for (const a of outlineList.querySelectorAll('.o-turn')) a.classList.toggle('current', +a.dataset.i === i);
    const now = outlineList.querySelector('.o-turn.current');
    if (now && !outline.matches(':hover') && !outline.contains(document.activeElement)) now.scrollIntoView({ block: 'nearest' });
  }

  // layout says which of the two ways round a session is on screen: the outline, or the strip
  function layout() {
    const list = wide.matches && v.recs.length > 0 && v.recs.length <= OUTLINE_MAX;
    outline.hidden = !list;
    scrubRow.hidden = list;
    outlineList.replaceChildren(...(list ? v.recs.map(outlineRow).filter(Boolean) : []));
    const some = v.recs.some((r) => f.wentWrong(r.t));
    failedOnlyBtn.hidden = !some;
    fill(outline.querySelector('.outline-said'), v.failedOnly && some ? `${f.plural(v.recs.filter((r) => f.wentWrong(r.t)).length, 'turn')} that went wrong of ${f.num(v.recs.length)}` : f.plural(v.recs.length, 'turn'));
    failedOnlyBtn.setAttribute('aria-pressed', String(v.failedOnly));
    if (!list) drawScrub();
    syncDock();
    renderWhere();
  }

  // An entry of the outline: the turn's number, how it ended, and how its ask begins. With
  // only the failed ones asked for, a turn that went wrong is one; the rest are left out
  function outlineRow(rec) {
    if (v.failedOnly && !f.wentWrong(rec.t)) return null;
    const a = h('a', { class: 'o-turn', href: '#' + rec.t.index, dataset: { i: v.recs.indexOf(rec), status: rec.status }, title: f.firstLine(rec.t.ask || rec.t.answer, 300) },
      h('span', { class: 'o-num' }, rec.t.index), h('span', { class: 'o-dot' }), h('span', { class: 'o-ask' }, rec.t.index === 0 ? 'Before the first ask' : rec.t.ask || '(no ask recorded)'));
    return h('li', null, a);
  }

  // The strip is drawn from what the page has. Its colours are the page's, read as it is
  // drawn: a change of theme draws it again (see the themechange listener).
  const color = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

  function drawScrub() {
    if (scrubRow.hidden || !v.recs.length) return;
    const dpr = window.devicePixelRatio || 1;
    const w = scrubEl.clientWidth;
    const ht = scrubEl.clientHeight;
    if (!w || !ht) return;
    scrub.width = Math.round(w * dpr);
    scrub.height = Math.round(ht * dpr);
    const g = scrub.getContext('2d');
    if (!g) return;
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, w, ht);
    const n = v.recs.length;
    const gap = n > 80 ? 0 : n > 30 ? 1 : 2;
    const slot = (w - gap * (n - 1)) / n;
    const bw = Math.max(1, Math.min(slot, 10));
    const top = Math.max(1, ...v.recs.map((r) => r.t.steps || 0));
    const c = { bad: color('--bad'), warn: color('--warn'), ok: color('--ok'), accent: color('--accent'), idle: color('--line-strong') };
    const radius = Math.min(2, bw / 2);
    v.recs.forEach((rec, i) => {
      const st = rec.status;
      const wrong = st === 'error' || st === 'failed';
      const hgt = wrong ? ht : Math.max(3, Math.round(ht * (0.2 + 0.8 * Math.sqrt((rec.t.steps || 0) / top))));
      g.fillStyle = wrong ? c.bad : st === 'interrupted' ? c.warn : st === 'working' ? c.ok : i === v.cur ? c.accent : c.idle;
      const x = i * (slot + gap) + (slot - bw) / 2;
      const y = ht - hgt;
      if (g.roundRect) { g.beginPath(); g.roundRect(x, y, bw, hgt, [radius, radius, 0, 0]); g.fill(); } else g.fillRect(x, y, bw, hgt);
    });
  }
  new ResizeObserver(() => drawScrub()).observe(scrubEl);
  let pressing = false;
  const under = (e) => {
    const r = scrubEl.getBoundingClientRect();
    return Math.min(v.recs.length - 1, Math.max(0, Math.floor(((e.clientX - r.left) / r.width) * v.recs.length)));
  };
  scrubEl.addEventListener('pointerdown', (e) => { if (!v.recs.length) return; pressing = true; scrubEl.setPointerCapture(e.pointerId); jump(under(e), true, true); });
  scrubEl.addEventListener('pointermove', (e) => { if (pressing) jump(under(e), true, true); });
  for (const ev of ['pointerup', 'pointercancel']) scrubEl.addEventListener(ev, () => { pressing = false; });
  scrubEl.addEventListener('keydown', (e) => {
    const i = current();
    if (e.key === 'ArrowRight' || e.key === 'ArrowDown') { e.preventDefault(); jump(Math.min(v.recs.length - 1, i + 1), true, true); }
    else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') { e.preventDefault(); jump(Math.max(0, i - 1), true, true); }
    else if (e.key === 'Home') { e.preventDefault(); jump(0, true, true); }
    else if (e.key === 'End') { e.preventDefault(); jump(v.recs.length - 1, true, true); }
  });

  // syncDock says how much stays at the top, so that a turn or a step gone to lands below it
  function syncDock() {
    const top = dock.getBoundingClientRect().top;
    const bottom = finder.hidden ? dock.getBoundingClientRect().bottom : findBar.getBoundingClientRect().bottom + 8;
    v.dockH = Math.round(bottom - top);
    article.style.setProperty('--dock-h', v.dockH + 'px');
  }

  // A find opened again keeps its words and asks afresh: the session may have grown since
  function openFind() {
    const was = finder.hidden;
    if (was) {
      v.findFrom = document.activeElement;
      finder.hidden = false;
      findBtn.setAttribute('aria-expanded', 'true');
      syncDock();
    }
    findQ.focus();
    findQ.select();
    if (was && findQ.value.trim()) runFind();
  }

  function closeFind() {
    clearTimeout(typing);
    v.findCtrl?.abort();
    showList(false);
    finder.hidden = true;
    findBtn.setAttribute('aria-expanded', 'false');
    syncDock();
    if (finder.contains(document.activeElement)) (v.findFrom?.isConnected ? v.findFrom : findBtn).focus({ preventScroll: true });
  }

  function showList(open) {
    const show = open && !finder.hidden && findList.childElementCount > 0;
    if (findList.hidden === !show) return;
    findList.hidden = !show;
    document[show ? 'addEventListener' : 'removeEventListener']('pointerdown', outside);
  }

  async function runFind() {
    clearTimeout(typing);
    typing = 0;
    v.findCtrl?.abort();
    const q = findQ.value.trim();
    if (!q || !v.sess) {
      v.found = null;
      findList.replaceChildren();
      showList(false);
      renderFound();
      return;
    }
    const c = (v.findCtrl = new AbortController());
    findSaid.textContent = '…';
    try {
      const r = await api('/api/search' + qs({ q, session: v.sess.ref, per_session: 0, limit: FOUND }), { signal: AbortSignal.any([ctx.signal, c.signal]) });
      v.found = { q, words: needles(q), hits: r.hits.sort((a, b) => a.turn - b.turn), total: r.total, partial: r.partial, missing: r.missing || [], at: -1 };
      renderFound();
      showList(true);
    } catch (e) {
      if (isAbort(e)) return;
      v.found = null;
      renderFound();
      findList.replaceChildren(errorBox(e, runFind));
      showList(true);
    }
  }

  // moreFound asks for the turns past the first hundred, which are the hundred that match
  // best, and puts them in their places
  async function moreFound() {
    const was = v.found;
    try {
      const r = await api('/api/search' + qs({ q: was.q, session: v.sess.ref, per_session: 0, limit: FOUND, offset: was.hits.length }), { signal: ctx.signal });
      if (v.found !== was) return;
      const have = new Set(was.hits.map((x) => x.turn));
      const at = was.hits[was.at]?.turn;
      was.hits = [...was.hits, ...r.hits.filter((x) => !have.has(x.turn))].sort((a, b) => a.turn - b.turn);
      was.total = r.total;
      was.at = was.hits.findIndex((x) => x.turn === at);
      renderFound();
    } catch (e) {
      if (!isAbort(e)) findList.append(errorBox(e));
    }
  }

  function renderFound() {
    const fd = v.found;
    findPrev.disabled = findNext.disabled = !fd?.hits.length;
    if (!fd) { findSaid.textContent = ''; return; }
    findSaid.textContent = !fd.hits.length ? 'none' : fd.at >= 0 ? `${fd.at + 1} / ${fd.hits.length}` : f.plural(fd.total, 'turn');
    const left = fd.total - fd.hits.length;
    // No turn holding every word, the turns listed are the closest, and say what they lack
    const none = fd.missing.length ? `none holds ${fd.missing.map((w) => `“${w}”`).join(', ')}` : '';
    const partial = fd.partial && `No turn of this session holds all ${fd.partial.words} words${none ? '; ' + none : ''}. The closest hold ${fd.partial.held}: `;
    fill(findList,
      h('p', { class: 'find-note' }, !fd.total ? (none ? `No turn of this session: ${none}.` : 'No turn of this session holds these words.')
        : left > 0 ? [partial || '', `The ${f.num(fd.hits.length)} that match best of ${f.plural(fd.total, 'turn')}, in the order of the session. `,
          h('button', { type: 'button', class: 'link-btn', onclick: moreFound }, `${f.num(Math.min(left, FOUND))} more`)]
          : (partial || '') + `${f.plural(fd.total, 'turn')}, in the order of the session.`),
      fd.hits.length > 0 && h('ol', { class: 'find-hits' }, fd.hits.map((hit, i) => {
        const words = formsIn(fd.words, hit);
        const matches = (hit.matches || []).filter((m) => !(hit.ask && m.kind === 'prompt') && m.kind !== 'title');
        const kind = (m) => (m.kind === 'tool' ? [m.tool || 'tool', m.part].filter(Boolean).join(' ') : m.kind);
        return h('li', { dataset: { i }, 'aria-current': i === fd.at ? 'true' : null },
          h('a', { class: 'find-hit', href: sessionHref(ref, placeOf(hit)) },
            h('span', { class: 't-num' }, '#' + hit.turn),
            h('span', { class: 'find-ask' }, hit.ask ? highlight(hit.ask, words) : h('span', { class: 'dim' }, 'Before the first ask')),
            hit.lacks?.length > 0 && h('span', { class: 'lacks find-failed' }, 'lacks ' + hit.lacks.join(' ')),
            hit.failures > 0 && h('span', { class: ['find-failed', f.open(hit) > 0 ? 'bad' : 'dim'], title: f.passedTitle }, f.failed(hit))),
          matches.length > 0 && h('ul', { class: 'matches' }, matches.map((m) =>
            h('li', null, h('a', { href: sessionHref(ref, `${hit.turn}.${m.seq}`) },
              h('span', { class: 'kind' }, kind(m)), h('span', { class: 'snippet' }, highlight(m.snippet, words)))))));
      })));
  }

  // stepFound goes to the next turn found, or the one before. The first step goes from the
  // turn in view, as a find in a page goes on from where the reader is. Asked from the box
  // at a keyboard, the box keeps the focus for the next Enter; on a touch screen the focus
  // goes to what was found, which puts the screen's keyboard away from in front of it.
  function stepFound(d, fromBox = false) {
    const hits = v.found?.hits;
    if (!hits?.length) return;
    let i = v.found.at;
    if (i < 0) {
      const here = v.recs[current()]?.t.index ?? 0;
      i = d > 0 ? hits.findIndex((x) => x.turn >= here) : hits.findLastIndex((x) => x.turn <= here);
      if (i < 0) i = d > 0 ? 0 : hits.length - 1;
    } else {
      i = (i + d + hits.length) % hits.length;
    }
    v.found.at = i;
    showList(false);
    renderFound();
    v.holdFocus = fromBox && fine.matches;
    go(sessionHref(ref, placeOf(hits[i])), { replace: true });
  }

  function expandAll() {
    const loaded = v.recs.filter((r) => r.full);
    const closed = loaded.some((r) => !r.open || r.stepsEl.querySelector('.disc[aria-expanded=false]'));
    for (const r of loaded) {
      if (closed && !r.open) setOpen(r, true);
      for (const b of r.stepsEl.querySelectorAll(`.disc[aria-expanded=${closed ? 'false' : 'true'}]`)) b.click();
    }
  }

  // Following keeps a reader who is at the bottom there as turns arrive. Scrolled up, the
  // pill offers the way back down; switched off, the way to switch it on.
  function renderPill() {
    const show = Boolean(v.sess?.active || v.live || ['working', 'waiting'].includes(v.sess?.live?.state));
    pill.hidden = !show;
    if (!show) return;
    const mode = !v.follow ? 'off' : atBottom() ? 'on' : 'away';
    if (pill.dataset.mode === mode) return;
    pill.dataset.mode = mode;
    pill.setAttribute('aria-pressed', String(mode === 'on'));
    pill.title = { on: 'New turns keep the view at the bottom. Click to stop.', away: 'Back to the newest turn, and keep following.', off: 'Follow new turns as they arrive.' }[mode];
    pill.replaceChildren(mode === 'away' ? icon('down') : h('span', { class: 'dot' }), { on: 'Following', away: 'Latest', off: 'Follow' }[mode]);
  }

  // The brief covers the latest turn, the turn in view and every turn after it, or the
  // whole session: what to hand over is where the reader has got to as often as where the
  // session ended
  async function openBrief(opener) {
    let brief = '';
    let ctrl = null;
    const body = h('div', { class: 'brief-body' });
    const copy = copyButton(() => brief, 'Copy the brief');
    copy.classList.add('btn');
    const closeBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Close the brief' }, icon('x'));
    const p = panel({ title: 'Brief', sub: 'a handoff in Markdown', actions: [copy, closeBtn], body, id: 'brief-title' });
    const m = modal(p.el, { cls: 'sheet-modal', label: 'Brief', opener, onClose: () => ctrl?.abort() });
    closeBtn.addEventListener('click', m.close);
    const latest = v.recs.at(-1)?.t.index ?? 0;
    const here = v.recs.length ? v.recs[current()].t.index : 0;
    const scopes = [
      { key: 'latest', label: 'Latest turn', params: {} },
      here > 1 && here < latest && { key: 'from', label: `From #${here}`, params: { from: here } },
      { key: 'all', label: 'Whole session', params: { since: 'all' } },
    ].filter(Boolean);
    const seg = h('div', { class: 'seg-group', role: 'group', 'aria-label': 'What the brief covers' });
    const load = async (scope) => {
      for (const b of seg.children) b.setAttribute('aria-pressed', String(b.dataset.key === scope.key));
      ctrl?.abort();
      const c = (ctrl = new AbortController());
      brief = '';
      body.replaceChildren(skeleton(6, 'line'));
      try {
        brief = (await api(base + '/brief' + qs(scope.params), { signal: AbortSignal.any([ctx.signal, c.signal]) })).brief || '';
        body.replaceChildren(md(brief));
        p.body.scrollTop = 0;
        body.scrollTop = 0;
      } catch (e) {
        if (!isAbort(e)) body.replaceChildren(errorBox(e, () => load(scope)));
      }
    };
    seg.append(...scopes.map((sc) => h('button', { type: 'button', class: 'seg-btn', dataset: { key: sc.key }, 'aria-pressed': 'false', onclick: () => load(sc) }, sc.label)));
    p.body.before(h('div', { class: 'panel-bar' }, seg));
    load(scopes[0]);
  }

  // A change to this session: the outline again, each turn compared by what it adds up
  // to, and only the ones that differ drawn again
  const refresh = coalesce(async () => {
    const stay = v.follow && atBottom();
    let d;
    try {
      d = await api(base, { signal: ctx.signal });
    } catch (e) {
      if (e.status === 404) notice.replaceChildren(h('p', { class: 'notice warn' }, icon('alert'), 'This session is no longer in its store.'));
      return;
    }
    v.sess = d.session;
    v.agents = d.agents || [];
    v.above = d.above || [];
    renderHead();
    for (const t of d.turns) {
      const rec = v.byIndex.get(t.index);
      if (!rec) { timeline.querySelector(':scope > .empty')?.remove(); addTurn(t); continue; }
      const sig = sigOf(t, atWork(t));
      if (sig === rec.sig) continue;
      rec.t = t;
      rec.sig = sig;
      rec.full = null;
      fillTurn(rec);
      if (rec.open) loadSteps(rec);
    }
    if (stay) scrollTo({ top: document.documentElement.scrollHeight });
    renderPill();
    renderNav();
    layout();
  }, 1000);

  let framed = 0;
  const onScroll = () => {
    if (framed) return;
    framed = requestAnimationFrame(() => {
      framed = 0;
      if (!pill.hidden) renderPill();
      if (v.recs.length) renderWhere();
    });
  };
  addEventListener('scroll', onScroll, { passive: true });
  load();

  return {
    update(r, how) {
      if (r.name !== 'session' || r.args.join('/') !== ref) return false;
      v.route = r;
      if (v.sess) reach(r.hash, how === 'pop' ? savedY() : null);
      // Back and Forward through the turns found keep the count of where in them the reader is
      if (v.found) {
        const at = v.found.hits.findIndex((x) => x.turn === parseInt(r.hash, 10));
        if (at >= 0 && at !== v.found.at) { v.found.at = at; renderFound(); }
      }
      return true;
    },
    changes(ev) {
      if (!v.sess) return;
      const mine = (c) => (c.source === v.sess.source && c.id === v.sess.id) || v.agents.some((a) => a.source === c.source && a.id === c.id);
      if (!ev.all && !ev.sessions?.some(mine)) return;
      v.live = true;
      refresh();
    },
    key(e) {
      if (document.querySelector('.modal')) return false;
      // A modifier pressed on its own is part of the next key — Shift for G, or for the
      // digits on a keyboard that needs it — and lets go of nothing
      if (MODIFIERS.has(e.key)) return false;
      // A number typed before G is the turn to go to; any other key lets go of it
      const count = Date.now() - v.countAt < 1500 ? v.count : '';
      v.count = '';
      if (/^[0-9]$/.test(e.key)) {
        v.count = count + e.key;
        v.countAt = Date.now();
        return true;
      }
      switch (e.key) {
        case 'j': move(1); return true;
        case 'k': move(-1); return true;
        case 'x': toFailed(1); return true;
        case 'X': toFailed(-1); return true;
        case 'f': openFind(); return true;
        case 'o':
        case 'Enter': {
          if (e.key === 'Enter' && e.target.closest('a, button, input')) return false;
          const rec = v.recs[current()];
          if (!rec) return false;
          setCur(v.recs.indexOf(rec), false);
          setOpen(rec, !rec.open);
          return true;
        }
        case 'e': expandAll(); return true;
        case 'G':
          if (count) toTurn(+count);
          else { const end = document.documentElement.scrollHeight; scrollTo({ top: end, behavior: far(end - innerHeight) ? 'auto' : behavior() }); }
          return true;
        case 'g':
          if (Date.now() - v.lastG < 700) { toTop(); v.lastG = 0; } else v.lastG = Date.now();
          return true;
        case 'Escape':
          if (!finder.hidden) closeFind();
          else back();
          return true;
        default: return false;
      }
    },
    unmount() {
      refresh.cancel();
      clearTimeout(typing);
      sized.disconnect();
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('themechange', drawScrub);
      removeEventListener('scroll', onScroll);
    },
  };
}
