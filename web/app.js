// The page: the shell around every view — a rail on a desk, a bar and tabs on a phone — the
// view the address names, the keys, and the line to the server.

import { h, icon, fill, errorBox, menu, modal, tick } from './js/dom.js';
import { api, qs, onUnauthorized, ahead } from './js/api.js';
import * as router from './js/router.js';
import * as live from './js/live.js';
import * as f from './js/format.js';
import * as projects from './js/projects.js';
import { VIEWS, FOLLOW, scopeOf, withScope, listQuery, behind } from './js/scope.js';
import * as sessions from './js/views/sessions.js';
import * as session from './js/views/session.js';
import * as usage from './js/views/usage.js';
import * as failures from './js/views/failures.js';
import * as files from './js/views/files.js';
import * as digest from './js/views/digest.js';
import { login } from './js/views/login.js';
import { open as openPalette } from './js/palette.js';

const MODULES = { sessions, search: sessions, session, usage, failures, files, digest };
const RELEASES = 'https://github.com/itswl/agent-session-query/releases/tag/';
// How many projects the rail lists before it offers the rest
const RAIL_PROJECTS = 7;
const HELP = [
  ['Search', [['deploy', 'words match what they begin: deployment, deployed'], ['retries', '…and other forms of an English word: retried, retry'],
    ['"exit status 1"', 'a phrase, word for word'], ['-flaky', 'leave out turns that hold this word'],
    ['ask: reply: thinking:', 'look in one part of a turn'], ['tool: output:', '…or in what tools were given and gave back'], ['title:', "…or in the session's title"]]],
  ['Keys', [['/', 'search, from anywhere — ⌘K or Ctrl K too'], ['j  k', 'next, previous: a row of the board or the log, a turn in a session'], ['Enter', 'open'],
    ['o', "show or hide a turn's steps"], ['e', 'expand every step of the opened turns'],
    ['g g   G', 'top, bottom'], ['12 G', 'turn 12 of a session'], ['x  X', 'next, previous failed turn'],
    ['←  →', 'on the strip of turns, once it has the focus: the turn before, the turn after'], ['f', 'find in this session'],
    ['Esc', 'back to the list or report — or close the search, the find or a sheet'], ['?', 'this help']]],
];

const shell = document.getElementById('shell');
const rail = document.getElementById('rail');
const appbar = document.getElementById('appbar');
const tabbar = document.getElementById('tabbar');
const main = document.getElementById('main');
const notices = document.getElementById('notices');
const mac = /Mac|iPhone|iPad|iPod/.test(navigator.platform || navigator.userAgent);

let view = null;
let ctrl = null;
let locked = false;
let seenHealth = null;
let projectDirs = [];
let projectRows = []; // what the rail's rows hold, in their order: null is every project's row
let projectFirst; // the project drawn first of the rail's rows, as they were last drawn (fromBehind())
let projectBehind = 0; // the projects behind the rail's button: what "N more" says
const themeBtns = []; // the buttons the theme is chosen from: one in the rail, one in the phone's menu
let loadedVersion = ''; // the server's version when this page was loaded: what its script is
// The scope the shell's links carry on: the project and the window of the last view that
// had one. A session, read on the way, leaves it as it was (scope.js).
let scope = { project: '', since: '' };
const dismissed = new Set(JSON.parse(sessionStorage.getItem('asq-dismissed') || '[]'));
// A dismissed notice is kept for the tab's life as a hash of what it said, not the words: a
// store's error names paths, and nothing of what the server says is kept in the browser
const hashed = (s) => {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return (h >>> 0).toString(36);
};

// The shell is made once. The links to the views change their addresses with the scope, the
// status is changed in place (see drawStatus), and the projects are drawn when they arrive.
const brandMark = () => h('img', { src: '/icons/icon-192.png', alt: '', width: 22, height: 22 });
const railBrand = h('a', { class: 'brand', href: '/', 'aria-label': 'asq — Now' }, brandMark(), h('span', null, 'asq'));
const barBrand = h('a', { class: 'brand', href: '/', 'aria-label': 'asq — Now' }, brandMark(), h('span', null, 'asq'));
const links = VIEWS.map((v) => ({
  view: v,
  rail: h('a', { class: 'nav-link', href: v.path }, icon(v.icon), h('span', { class: 'nav-text' }, v.name)),
  tab: h('a', { class: 'tab', href: v.path }, icon(v.icon), h('span', null, v.name)),
}));
const railSearch = h('button', { type: 'button', class: 'rail-search', title: 'Search every turn' }, icon('search'),
  h('span', null, 'Search every turn'), h('kbd', { 'aria-hidden': 'true' }, mac ? '⌘K' : 'Ctrl K'));
const barSearch = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Search every turn', title: 'Search every turn' }, icon('search'));
const helpBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Search syntax and keys', title: 'Search syntax and keys (?)' }, icon('help'));
const versionEl = h('p', { class: 'help-foot' });
const projectList = h('ul', { class: 'nav nav-projects' });
const projectMore = h('button', { type: 'button', class: 'nav-more', 'aria-expanded': 'false' });

// mkStatus is the mark and the words that say whether what is on screen is current: one
// for the rail, one for the phone's bar.
const mkStatus = () => ({ el: h('span', { class: 'sync', role: 'status' }), dot: h('span', { class: 'dot', 'aria-hidden': 'true' }), text: h('span', { class: 'sync-text' }) });
const statuses = [mkStatus(), mkStatus()];

// Pointing at a view asks for what it will show, so that it is there when the click lands
for (const { view: v, rail: a, tab: b } of links) {
  const first = MODULES[v.key]?.first;
  if (!first) continue;
  const ask = () => { if (!locked) ahead(first(new URL(a.href).searchParams)); };
  for (const el of [a, b]) {
    el.addEventListener('pointerenter', ask);
    el.addEventListener('focus', ask);
  }
}

boot();
keepAPageForWhenTheServerIsGone();

async function boot() {
  onUnauthorized(showLogin);
  let auth;
  try {
    auth = await api('/api/auth');
  } catch (e) {
    drawn();
    main.replaceChildren(h('div', { class: 'page' }, errorBox(e, () => location.reload())));
    return;
  }
  if (auth.required && !auth.authenticated) return showLogin();
  buildShell(Boolean(auth.required));
  live.onStatus(renderStatus);
  live.onChanges((ev) => view?.changes?.(ev));
  live.start();
  document.addEventListener('keydown', onKey);
  setInterval(tick, 30000);
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', renderTheme);
  // An app opened from its Search shortcut (manifest.webmanifest) starts with the search
  // open. The mark is taken off the address first, that no link carries it on.
  const start = new URL(location.href);
  const searching = start.searchParams.has('search');
  if (searching) {
    start.searchParams.delete('search');
    history.replaceState(history.state, '', start.pathname + start.search + start.hash);
  }
  router.start(render, listHref);
  drawn();
  if (searching) openSearch();
}

// drawn is the page drawn: the mark that stood while the server was asked goes, and the
// shell — or what the sign-in needs of it — is shown
function drawn() {
  document.getElementById('boot')?.remove();
  shell.hidden = false;
}

function showLogin() {
  if (locked) return;
  locked = true;
  live.stop();
  view?.unmount?.();
  ctrl?.abort();
  view = null;
  shell.dataset.view = 'locked';
  notices.replaceChildren();
  document.removeEventListener('keydown', onKey);
  drawn();
  login(main);
}

function buildShell(signedIn) {
  fill(rail,
    railBrand,
    railSearch,
    h('nav', { class: 'rail-nav', 'aria-label': 'Views' },
      h('ul', { class: 'nav' }, h('li', null, links[0].rail)),
      h('p', { class: 'rail-head' }, 'Reports'),
      h('ul', { class: 'nav' }, links.slice(1).map(({ rail: a }) => h('li', null, a)))),
    h('div', { class: 'rail-projects' },
      h('p', { class: 'rail-head' }, 'Projects'),
      projectList,
      projectMore),
    h('div', { class: 'rail-foot' },
      statuses[0].el,
      h('div', { class: 'rail-tools' },
        helpBtn,
        themeMenu(),
        signedIn && h('button', { type: 'button', class: 'icon-btn signout', 'aria-label': 'Sign out', title: 'Sign out', onclick: signOut }, icon('logout')))));
  // A phone has no rail: the rest of what it holds is a menu off the bar
  const more = menu(h('button', { type: 'button', class: 'icon-btn', title: 'More' }, icon('more', 'dots')), [
    { head: 'Theme' },
    ...themeChoices(),
    null,
    { icon: 'help', label: 'Search syntax and keys', run: showHelp },
    null,
    signedIn && { icon: 'logout', label: 'Sign out', run: signOut },
  ], { cls: 'appbar-menu', align: 'right', label: 'More' });
  fill(appbar, barBrand, h('span', { class: 'appbar-room' }), statuses[1].el, barSearch, more);
  fill(tabbar, links.map(({ tab: b }) => b));
  railSearch.addEventListener('click', openSearch);
  barSearch.addEventListener('click', openSearch);
  helpBtn.addEventListener('click', showHelp);
  projectList.addEventListener('scroll', moreBelow);
  window.addEventListener('resize', moreBelow);
  // The rest take what room the rail has, and the list scrolls where that is not enough.
  // Where the first of them is still out of the list, it is scrolled to begin there: a list
  // that looked the same after the click would seem not to have taken it.
  projectMore.addEventListener('click', () => {
    const all = projectList.classList.toggle('all');
    projectMore.setAttribute('aria-expanded', String(all));
    projectMore.textContent = all ? 'Fewer' : `${f.num(projectBehind)} more`;
    const list = projectList.getBoundingClientRect();
    const first = projectList.querySelector('li.extra')?.getBoundingClientRect();
    projectList.scrollTop = all && first && first.bottom > list.bottom ? projectList.scrollTop + first.top - list.top : 0;
    moreBelow();
  });
  projects.list().then((dirs) => { projectDirs = dirs; drawProjects(); });
  drawProjects();
  renderTheme();
}

// The themes are a choice of three — the system's, light, dark — offered the same way on a
// desk and on a phone, so that a choice can be undone and the system followed again.
const THEMES = [['', 'As the system'], ['light', 'Light'], ['dark', 'Dark']];
const themeChoices = () => THEMES.map(([key, label]) => ({ key, label, check: true, run: () => setTheme(key) }));
function themeMenu() {
  const btn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Theme', title: 'Theme' }, icon('moon'));
  themeBtns.push(btn);
  return menu(btn, [{ head: 'Theme' }, ...themeChoices()], { cls: 'theme-menu', align: 'right', label: 'Theme' });
}

// fromBehind is the project chosen from behind the button — not one of the most recently
// used — or undefined for none.
const fromBehind = () => projectDirs.find((p, i) => scope.project && i >= RAIL_PROJECTS && p.cwd === scope.project);

// The rail's projects: every one, the most recently used first, the chosen one marked.
// Chosen, a project narrows the view on screen; from a session, which is no view's, it opens
// the list. One chosen from behind the button is drawn first of them, where a low window
// shows it too; the rows are drawn again only when that one changes, and which of the others
// stand behind the button is said as the scope changes (syncProjects).
function drawProjects(r) {
  const row = (p) => p
    ? h('li', null, h('a', { class: 'nav-link', dataset: { project: p.cwd }, title: p.cwd || null },
      icon('folder'), h('span', { class: 'nav-text' }, f.shortPath(p.cwd) || '(no directory)'),
      p.sessions != null && h('span', { class: 'n' }, f.num(p.sessions))))
    : h('li', null, h('a', { class: 'nav-link', dataset: { project: '' }, title: 'Every project' }, icon('folder'), h('span', { class: 'nav-text' }, 'All projects')));
  const first = fromBehind();
  projectFirst = first;
  projectRows = first ? [null, first, ...projectDirs.filter((p) => p !== first)] : [null, ...projectDirs];
  const at = projectList.scrollTop; // drawn again with the rest listed, the list keeps its place
  fill(projectList, projectRows.map(row));
  projectList.scrollTop = at;
  syncProjects(r);
  moreBelow();
}

// The list fades at its foot while it has more beyond what it shows (app.css: .below)
const moreBelow = () => projectList.classList.toggle('below', projectList.scrollTop + projectList.clientHeight < projectList.scrollHeight - 1);

// syncProjects points each project at the view on screen, narrowed to it, marks the one in
// the scope, and puts all but the most recently used behind the button, the chosen one
// excepted
function syncProjects(r) {
  const rest = behind(projectDirs, scope.project, RAIL_PROJECTS);
  const at = new Map(projectDirs.map((p, i) => [p, rest[i]]));
  let more = 0;
  [...projectList.children].forEach((li, i) => {
    const a = li.firstChild;
    const cwd = a.dataset.project;
    if (r && FOLLOW.has(r.name)) {
      const q = new URLSearchParams(r.query);
      if (cwd) q.set('project', cwd); else q.delete('project');
      a.href = r.name === 'sessions' ? '/' + (q.toString() ? '?' + q : '') : location.pathname + '?' + q;
    } else a.href = withScope('/', { project: cwd, since: scope.since });
    // The first row is every project's, and is current while none is chosen. A project with no
    // directory is no place of its own: its row leads where that one does, and is not current.
    const here = i === 0 ? !scope.project : Boolean(cwd) && cwd === scope.project;
    if (here) a.setAttribute('aria-current', 'true');
    else a.removeAttribute('aria-current');
    if (i && at.get(projectRows[i])) { li.classList.add('extra'); more++; } else li.classList.remove('extra');
  });
  projectBehind = more;
  projectMore.hidden = more === 0;
  if (!projectList.classList.contains('all')) projectMore.textContent = `${f.num(more)} more`;
}

// listHref is the sessions list of the project being followed: where the brand goes, and
// a session opened from no list or report goes back to
function listHref() {
  return '/' + qs({ project: scope.project });
}

function render(r, how) {
  if (locked) return;
  if (FOLLOW.has(r.name)) scope = scopeOf(r.query);
  shell.dataset.view = r.name;
  railBrand.href = barBrand.href = listHref();
  for (const { view: v, rail: a, tab: b } of links) {
    a.href = b.href = withScope(v.path, scope);
    for (const el of [a, b]) {
      if (v.matches.includes(r.name)) el.setAttribute('aria-current', 'page');
      else el.removeAttribute('aria-current');
    }
  }
  // A project chosen from behind the button is drawn first of them, so the rows are drawn
  // again when that one changes
  if (fromBehind() !== projectFirst) drawProjects(r); else syncProjects(r);
  if (view?.update?.(r, how)) return;
  view?.unmount?.();
  ctrl?.abort();
  ctrl = new AbortController();
  main.replaceChildren();
  const mod = MODULES[r.name];
  view = mod ? mod.mount(main, r, { signal: ctrl.signal, how }) || {} : notFound();
  // A list keeps where it was read; anything else is read from its top
  if (r.name !== 'sessions' && r.name !== 'search' && r.name !== 'session') scrollTo(0, 0);
  if (how !== 'load') main.querySelector('h1')?.focus({ preventScroll: true });
}

function notFound() {
  document.title = 'Not found · asq';
  main.append(h('div', { class: 'page' }, h('h1', { tabIndex: -1 }, 'Nothing here'),
    h('p', null, 'This address names no view. ', h('a', { href: '/' }, 'See what is happening now'), '.')));
  return {};
}

// The status says one of three things, and says it once. It is drawn again only when it
// would read differently: a region that announces itself must not be rewritten for
// nothing, and a dot that pulses must not start over.
let shownStatus = '';
let offTimer = 0;

function renderStatus(st) {
  const s = st.sync;
  let text = 'up to date';
  let cls = 'ok';
  let title = 'The index follows the stores as they are written.' + (s?.at ? ` Last read ${f.stamp(f.when(s.at))}${s.tookMs ? `, in ${f.dur(s.tookMs)}` : ''}.` : '');
  if (s?.running) {
    cls = 'busy';
    text = s.total ? `reading ${f.num(s.done || 0)} of ${f.num(s.total)}…` : 'reading…';
    title = 'Catching up: reading transcripts into the index. What is shown so far is what has been read.';
  } else if (st.conn === 'reconnecting') {
    cls = 'off';
    text = 'reconnecting…';
    title = 'The live connection dropped. Changes will show once it is back.';
  } else if (st.conn === 'connecting') {
    cls = 'off';
    text = 'connecting…';
    title = '';
  }
  if (st.health !== seenHealth) {
    seenHealth = st.health;
    renderVersion(seenHealth?.version);
    renderWarnings();
  }
  // A connection that is a moment in coming is not news: it is said if it lasts
  clearTimeout(offTimer);
  if (cls === 'off' && !shownStatus.startsWith('off')) {
    offTimer = setTimeout(() => drawStatus(cls, text, title), 1500);
    return;
  }
  drawStatus(cls, text, title);
}

// The dot and the words are made once and changed in place: a dot made anew starts its
// pulse over, and a catch-up changes its figure every second.
function drawStatus(cls, text, title) {
  if (shownStatus === cls + '\n' + text) return;
  shownStatus = cls + '\n' + text;
  for (const s of statuses) {
    s.el.title = title;
    if (s.el.className !== 'sync ' + cls) s.el.className = 'sync ' + cls;
    s.text.textContent = text;
    if (!s.el.contains(s.dot)) s.el.append(s.dot, s.text);
  }
}

// A store that could not be read says so, so that its silence is not read as "no sessions"
// The version the server is, at the foot of the help. A release links to what it changed.
// A page left open while the server was upgraded runs the script it was loaded with, and
// says so (see renderWarnings).
function renderVersion(v) {
  if (!v) return;
  loadedVersion ||= v;
  railBrand.title = barBrand.title = `asq ${v}`;
  const released = /^v\d+\.\d+\.\d+$/.test(v);
  fill(versionEl, 'asq ', h('span', { class: 'mono' }, v),
    released && [' · ', h('a', { href: RELEASES + v, target: '_blank', rel: 'noopener' }, 'what changed')]);
}

function renderWarnings() {
  const key = (w) => hashed(w.source + '\n' + w.error);
  const now = seenHealth?.version;
  const updated = loadedVersion && now && now !== loadedVersion && !dismissed.has(hashed('version ' + now)) &&
    h('div', { class: 'notice warn', role: 'status' }, icon('alert'),
      h('p', null, `asq is now ${now}; this page was loaded from ${loadedVersion}. Reload to use the new one.`),
      h('button', { type: 'button', class: 'btn', onclick: () => location.reload() }, 'Reload'),
      h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Dismiss the notice about the update', onclick() {
        dismissed.add(hashed('version ' + now));
        sessionStorage.setItem('asq-dismissed', JSON.stringify([...dismissed]));
        renderWarnings();
      } }, icon('x')));
  // The server's program file was upgraded under it: it goes on as it is until restarted
  const replaced = seenHealth?.replaced && !dismissed.has(hashed('replaced ' + now)) &&
    h('div', { class: 'notice warn', role: 'status' }, icon('alert'),
      h('p', null, `asq was upgraded on the machine this server runs on, and the server still runs ${now}: restart it to run the new one.`),
      h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Dismiss the notice about the upgrade', onclick() {
        dismissed.add(hashed('replaced ' + now));
        sessionStorage.setItem('asq-dismissed', JSON.stringify([...dismissed]));
        renderWarnings();
      } }, icon('x')));
  notices.replaceChildren(...[updated, replaced].filter(Boolean), ...(seenHealth?.warnings || []).filter((w) => !dismissed.has(key(w))).map((w) =>
    h('div', { class: 'notice warn', role: 'alert' }, icon('alert'),
      h('p', null, h('strong', null, w.source), ' could not be read: ', w.error, w.location && h('span', { class: 'dim' }, ` (${w.location})`)),
      h('button', { type: 'button', class: 'icon-btn', 'aria-label': `Dismiss the notice about ${w.source}`, onclick() {
        dismissed.add(key(w));
        sessionStorage.setItem('asq-dismissed', JSON.stringify([...dismissed]));
        renderWarnings();
      } }, icon('x')))));
}

function onKey(e) {
  if (e.defaultPrevented || locked) return;
  // Something is over the page — the search, the brief, the help — and hears the keys itself
  if (document.querySelector('.modal')) return;
  if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && (e.key === 'k' || e.key === 'K')) {
    e.preventDefault();
    openSearch();
    return;
  }
  if (e.ctrlKey || e.metaKey || e.altKey) return;
  if (e.target.closest?.('input, textarea, select, [contenteditable="true"]')) return;
  if (e.key === '/') {
    e.preventDefault();
    openSearch();
  } else if (e.key === '?') {
    e.preventDefault();
    showHelp();
  } else if (view?.key?.(e)) {
    e.preventDefault();
  }
}

// The search keeps the list's filters, a narrower look at the same sessions, and from
// anywhere else the project being followed
function openSearch() {
  if (locked || document.querySelector('.modal')) return;
  const r = router.parse();
  openPalette({
    query: r.name === 'search' ? r.query.get('q') || '' : '',
    keep: listQuery(r.name, r.query, scope),
    opener: railSearch.getClientRects().length ? railSearch : barSearch,
  });
}

function showHelp() {
  if (locked || document.querySelector('.modal')) return;
  modal(h('div', { class: 'help' },
    HELP.map(([title, rows]) => h('section', null, h('h2', null, title), h('dl', null, rows.map(([k, d]) => h('div', null, h('dt', null, h('kbd', null, k)), h('dd', null, d)))))),
    versionEl),
  { cls: 'help-modal', label: 'Search syntax and keys', opener: helpBtn.isConnected && helpBtn.getClientRects().length ? helpBtn : barSearch });
}

async function signOut() {
  await api('/api/logout', { method: 'POST' }).catch(() => null);
  location.assign('/');
}

const theme = () => document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');

// The theme the page follows: the system's, or the one chosen here, which is kept by the
// browser and nothing else is (seen.js keeps times). The browser's own bar is told of it
// too, on a phone, by the two theme-color metas — set both while a theme is chosen, and
// left to their media queries when the system's is followed.
const THEME_COLOR = { light: '#f6f6f7', dark: '#0b0b0d' };

// The colour in force as the page came up. The bar above the page in an iPhone's Home Screen
// app takes no colour given to it while the page is open: it keeps the one the page came up
// in, until the app is entered again. There a choice that changes the colour is kept (theme.js
// says it before the first paint) and the page is loaded again in it — the one way a page has
// to come up again. A desk browser takes the colour as it is given, and nothing is loaded
// again.
const loadedIn = THEME_COLOR[theme()];

function renderTheme() {
  const dark = theme() === 'dark';
  const chosen = document.documentElement.dataset.theme || '';
  for (const btn of themeBtns) {
    btn.replaceChildren(icon(dark ? 'sun' : 'moon'));
    btn.title = `Theme: ${THEMES.find(([key]) => key === chosen)?.[1].replace(/^As the /, 'as the ') || chosen}`;
  }
  // Each choice says which is in force, by its mark and to a reader that goes by attributes
  for (const item of document.querySelectorAll('.menu-item[data-key]')) {
    const on = (item.dataset.key || '') === chosen;
    fill(item.querySelector('.menu-check'), on && icon('check'));
    if (on) item.setAttribute('aria-current', 'true');
    else item.removeAttribute('aria-current');
  }
  for (const meta of document.querySelectorAll('meta[name="theme-color"]')) meta.content = chosen ? THEME_COLOR[chosen] : meta.dataset.color;
}

function setTheme(key) {
  // The choice is the one thing beyond times the browser keeps (seen.js keeps the rest);
  // with none it follows the system again
  try {
    if (key) localStorage.setItem('asq-theme', key);
    else localStorage.removeItem('asq-theme');
  } catch { /* private mode: the choice lasts this page */ }
  if (key) document.documentElement.dataset.theme = key;
  else delete document.documentElement.dataset.theme;
  renderTheme();
  document.dispatchEvent(new Event('themechange'));
  if (navigator.standalone === true && navigator.maxTouchPoints > 0 && THEME_COLOR[theme()] !== loadedIn) location.reload();
}

// A worker keeps a page of its own for when the server cannot be reached — the machine
// asleep, a tunnel down — with a way to try again (see sw.js). It is named for this set of
// the page's files, so that a new set brings a new one. Where workers are not allowed — a
// page served over plain HTTP to another machine — there is none, and nothing else changes.
function keepAPageForWhenTheServerIsGone() {
  if (!('serviceWorker' in navigator)) return;
  const tag = /^\/a\/([^/]+)\//.exec(new URL(import.meta.url).pathname)?.[1];
  navigator.serviceWorker.register('/sw.js' + (tag ? '?v=' + encodeURIComponent(tag) : '')).catch(() => {});
}
