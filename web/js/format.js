// Numbers and times as a person reads them. Every humanised figure is shown with its exact
// value in a title, so rounding never hides what the record says.

const nf = new Intl.NumberFormat('en-US');
const dayFmt = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short' });
const dayYearFmt = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' });
const shortFmt = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' });
const clockFmt = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' });
const fullFmt = new Intl.DateTimeFormat('en-GB', { dateStyle: 'full', timeStyle: 'medium' });

export const num = (n) => nf.format(n || 0);

export const plural = (n, one, many = one + 's') => `${num(n)} ${n === 1 ? one : many}`;

function scaled(v, units, base) {
  let i = 0;
  while (Math.abs(v) >= base && i < units.length - 1) { v /= base; i++; }
  // What would round up to a whole unit is written in that unit: 1M, not 1000k
  if (Math.round(Math.abs(v)) >= base && i < units.length - 1) { v /= base; i++; }
  return [v >= 100 || i === 0 ? String(Math.round(v)) : v.toFixed(1).replace(/\.0$/, ''), units[i]];
}

export function tokens(n) {
  const [v, unit] = scaled(n || 0, ['', 'k', 'M', 'B', 'T'], 1000);
  return v + unit;
}

export function bytes(n) {
  const [v, unit] = scaled(n || 0, ['B', 'KB', 'MB', 'GB'], 1024);
  return `${v} ${unit}`;
}

export function pct(x) {
  const v = (x || 0) * 100;
  return (v > 0 && v < 10 ? v.toFixed(1) : String(Math.round(v))) + '%';
}

export const cost = (usd) => (!usd ? '' : usd < 0.01 ? '<$0.01' : '$' + usd.toFixed(2));

// failed says how many calls of a turn, a session or a project failed, and how many of
// those the same command passed later: "2 failed, 1 passed later"; with calls, "2 failed
// calls, 1 passed later".
export function failed(x, calls = false) {
  const n = x.failures || 0;
  if (!n) return '';
  return `${calls ? plural(n, 'failed call') : `${num(n)} failed`}${later(n, x.passedLater)}`;
}

// later is how many of n failures the same command passed later, as it follows them:
// ", 1 passed later", ", all passed later"; '' for none.
export const later = (n, p = 0) => (!p ? '' : p < n ? `, ${num(p)} passed later` : n === 1 ? ', passed later' : ', all passed later');

// open is how many of those the same command did not pass later: what is still to see to.
export const open = (x) => Math.max((x.failures || 0) - (x.passedLater || 0), 0);

// wentWrong says whether a turn is one to go back to: it has a failed call the same command
// did not pass later, or its work ended on an error. The server says the second of no turn
// the agent is at.
export const wentWrong = (t) => open(t) > 0 || !!t.error;

// passedTitle is what a count of failures says on hover.
export const passedTitle = 'Calls that failed, and how many of them the same command passed later, in that turn or the three after';

// turnStatus is how a turn ended, as its head says it: the status it is drawn by, its words,
// and what they say on hover. working is where the turn the agent is at stands — 'working',
// 'waiting' — and '' for any other. A turn whose work ended on an error says so first, with
// the error's first line, whatever else holds: it is how the turn ended, and says why one
// also stopped did. The server says it of no turn the agent is at, which has not ended. One
// whose failed calls the same command each passed later is not failed: they were steps of
// the work, and it is said, muted.
export function turnStatus(t, working = '') {
  if (t.error && !working) return ['error', 'error: ' + firstLine(t.error, 80), firstLine(t.error, 300)];
  if (open(t)) return ['failed', failed(t, true), ''];
  if (working) return ['working', working, ''];
  if (t.interrupted) return ['interrupted', 'interrupted', ''];
  if (t.failures) return ['passed', failed(t, true), ''];
  return ['fine', 'fine', ''];
}

// dur is a span of time, cut down as the command line cuts it, never rounded up: 23.6
// seconds are 23s there and here.
export function dur(ms) {
  if (!(ms > 0)) return '';
  if (ms < 1000) return Math.floor(ms) + 'ms';
  const s = ms / 1000;
  if (s < 60) return (s < 10 ? (Math.floor(s * 10) / 10).toFixed(1) : Math.floor(s)) + 's';
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ${Math.floor(s % 60)}s`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h ${m % 60}m`;
  return `${Math.floor(h / 24)}d ${h % 24}h`;
}

// work is how long agents worked, in hours past the first however many: "38h 20m", not the
// day and a half no one worked.
export function work(ms) {
  if (!(ms > 0)) return '';
  if (ms < 60e3) return dur(ms);
  const m = Math.floor(ms / 60e3);
  return m < 60 ? `${m}m` : `${Math.floor(m / 60)}h ${m % 60}m`;
}

// when reads an API timestamp; zero stands for "not recorded".
export const when = (s) => (s ? Date.parse(s) : 0);

const midnight = (t) => new Date(t).setHours(0, 0, 0, 0);
const daysAgo = (t, now = Date.now()) => Math.round((midnight(now) - midnight(t)) / 864e5);
export const sameDay = (a, b) => midnight(a) === midnight(b);

export function day(t) {
  const n = daysAgo(t);
  if (n === 0) return 'Today';
  if (n === 1) return 'Yesterday';
  return (new Date(t).getFullYear() === new Date().getFullYear() ? dayFmt : dayYearFmt).format(t);
}

export const shortDay = (t) => shortFmt.format(t);
export const clock = (t) => clockFmt.format(t);
export const stamp = (t) => `${day(t)} ${clock(t)}`;
export const full = (t) => fullFmt.format(t);

export function rel(t, now = Date.now()) {
  const s = (now - t) / 1000;
  if (s < 45) return 'just now';
  if (s < 3600) return Math.max(1, Math.round(s / 60)) + 'm ago';
  const n = daysAgo(t, now);
  if (n === 0) return Math.round(s / 3600) + 'h ago';
  if (n === 1) return 'yesterday';
  if (n < 7) return n + 'd ago';
  return day(t);
}

export function localDate(d = new Date()) {
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

// A working directory by the part of it that names the project.
export function shortPath(p) {
  if (!p) return '';
  return p.split(/[\\/]+/).filter(Boolean).slice(-2).join('/') || p;
}

export const promptTokens = (u = {}) => (u.input || 0) + (u.cacheRead || 0) + (u.cacheWrite || 0);
export const totalTokens = (u = {}) => promptTokens(u) + (u.output || 0);
export function cacheHit(u = {}) {
  const p = promptTokens(u);
  return p ? (u.cacheRead || 0) / p : 0;
}

// repeats reports whether a title says only how a text begins, as the title of a session its
// CLI did not name is its first ask, cut to a line.
export function repeats(title, text) {
  const flat = (s) => (s || '').replace(/\s+/g, ' ').trim();
  const t = flat(title).replace(/…$/, '').trimEnd();
  return t !== '' && flat(text).startsWith(t);
}

// beneath names a path beneath a directory from there, as the brief does; any other whole.
export const beneath = (path, dir) => (dir && (path.startsWith(dir + '/') || path.startsWith(dir + '\\')) ? path.slice(dir.length + 1) : path);

// A character may be written with several — a letter and its vowel signs, an emoji and its
// skin tone, two emoji and the joiner between them — and text is cut where one ends and
// never inside one: not a letter alone before the …, nor a skin tone after the cut.
const JOINS = /[\p{M}\u200d\p{Emoji_Modifier}]/u;

// cut is the first max characters of a line: the line itself where it has no more.
export const cut = (line, max) => {
  const chars = Array.from(line);
  let end = Math.max(max, 0);
  while (end > 0 && end < chars.length && (JOINS.test(chars[end]) || chars[end - 1] === '\u200d')) end--;
  return chars.length > end ? chars.slice(0, end).join('') : line;
};

export function firstLine(text, max = 160) {
  const line = (text || '').split('\n').find((l) => l.trim()) || '';
  const kept = cut(line, max);
  return kept === line ? line.trim() : kept + '…';
}

// looked is the stores a server reads, from its health report, when none of them held a
// session and nothing is being read: where it looked, each with what it found there, for a
// list that would otherwise say only that there is nothing. Null otherwise, and while a
// read is under way — a first read of a large history has found nothing yet for a while;
// until the live stream has said how the reading stands, the report says it.
export function looked(health, sync) {
  const stores = health?.stores || [];
  if (!stores.length || (sync || health.sync)?.running || stores.some((s) => s.transcripts > 0)) return null;
  const unread = new Set((health.warnings || []).map((w) => w.source));
  return stores.map((s) => ({ ...s, state: !s.found ? 'not there' : unread.has(s.source) ? 'there, and could not be read' : 'there, and empty' }));
}
