// The scope a view is seen in: a window of time and a project. Chosen once — in a view's
// own bar, or a project in the shell — it goes with the reader from view to view, so that
// one stretch of one project's work can be read through all of them. It is in each view's
// address, so a scoped view can be bookmarked and Back undoes the choice.
//
// The window travels when the view it was chosen in names one in its address; a view whose
// address names none opens with its own window — the list all of time, a report the last
// week. This module is plain, so that it runs in node in a test.

// The views the shell links to, in the order it lists them. matches names the routes each
// one is current for.
export const VIEWS = [
  { path: '/', name: 'Now', key: 'sessions', icon: 'now', matches: ['sessions', 'search'] },
  { path: '/digest', name: 'Digest', key: 'digest', icon: 'digest', matches: ['digest'] },
  { path: '/failures', name: 'Failures', key: 'failures', icon: 'failures', matches: ['failures'] },
  { path: '/files', name: 'Files', key: 'files', icon: 'files', matches: ['files'] },
  { path: '/usage', name: 'Usage', key: 'usage', icon: 'usage', matches: ['usage'] },
];

// The routes a project and a window are followed through: the lists and the reports. A
// session read on the way says nothing of them in its address, and leaves them as they were.
export const FOLLOW = new Set(['sessions', 'search', 'usage', 'failures', 'files', 'digest']);

// scopeOf reads a view's scope out of its address.
export const scopeOf = (query) => ({ project: query.get('project') || '', since: query.get('since') || '' });

// withScope is a view's address carrying a scope on.
export function withScope(path, scope) {
  const q = new URLSearchParams();
  if (scope?.project) q.set('project', scope.project);
  if (scope?.since) q.set('since', scope.since);
  const s = q.toString();
  return path + (s ? '?' + s : '');
}

// The rail lists the most recently used projects outright — count of them — and keeps the
// rest behind its button: behind says of each, in their order. The chosen one is outright
// too, wherever it comes, that what narrows the view is on screen.
export function behind(dirs, chosen, count) {
  const outright = new Set(dirs.slice(0, count).map((p) => p.cwd));
  if (chosen) outright.add(chosen);
  return dirs.map((p) => !outright.has(p.cwd));
}

// current is the view a route belongs to, or null for one that is no view of its own: a
// session, read from any of them.
export const current = (name) => VIEWS.find((v) => v.matches.includes(name)) || null;

// The filters of the list alone, which a search takes too and the reports do not.
const LIST_FILTERS = ['source', 'project', 'branch', 'since', 'archived'];

// listQuery is what a search keeps of the list it was opened from, and of any other view
// the project being followed. A search is a narrower look at the same sessions.
export function listQuery(name, query, scope) {
  const keep = { project: scope?.project };
  if (name === 'sessions' || name === 'search') for (const k of LIST_FILTERS) keep[k] = query.get(k);
  return keep;
}
