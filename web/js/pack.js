// Handing a stretch of history to another agent: a pack — what was asked and answered in
// the sessions a list selects, as Markdown, made by the server as `asq pack` makes it —
// opened from the list and copied from here. The brief is the same for one session
// (views/session.js); a pack is for several.

import { h, icon, fill, panel, modal, copyButton, errorBox } from './dom.js';
import { api, qs, isAbort } from './api.js';
import { md } from './md.js';
import * as f from './format.js';

const SIZES = [10, 20, 50];
// filters are the list's, as the API takes them; label says which list, in a sentence
export function openPack({ filters, label = 'this list', opener }) {
  let every = false;
  let limit = SIZES[1];
  let text = '';
  let ctrl = null;
  const body = h('div', { class: 'pack-body' });
  const copy = copyButton(() => text, 'Copy the pack');
  copy.classList.add('btn');
  const said = h('p', { class: 'pack-said dim', role: 'status' });
  const closeBtn = h('button', { type: 'button', class: 'icon-btn', 'aria-label': 'Close' }, icon('x'));
  const p = panel({ title: 'Hand off', sub: 'a pack in Markdown', actions: [copy, said, closeBtn], body });
  const bar = h('div', { class: 'panel-bar pack-bar' },
    h('p', { class: 'pack-about' }, 'For another agent: what was asked and answered in the most recent sessions of ', label, '.'),
    h('div', { class: 'pack-choices' }));
  p.body.before(bar);
  const { close } = modal(p.el, { cls: 'sheet-modal', label: 'Hand off', opener });
  closeBtn.addEventListener('click', close);

  const seg = (key) => h('div', { class: 'seg-group', role: 'group', 'aria-label': key });
  const scopeSeg = seg('What each session adds up to');
  const sizeSeg = seg('How many sessions');
  const drawChoices = () => {
    fill(scopeSeg,
      h('button', { type: 'button', class: 'seg-btn', 'aria-pressed': String(!every), onclick: () => { every = false; load(); } }, 'The latest turn of each'),
      h('button', { type: 'button', class: 'seg-btn', 'aria-pressed': String(every), onclick: () => { every = true; load(); } }, 'Every turn'));
    fill(sizeSeg, SIZES.map((n) => h('button', { type: 'button', class: 'seg-btn', 'aria-pressed': String(n === limit), onclick: () => { limit = n; load(); } }, f.num(n))));
    fill(bar.querySelector('.pack-choices'), scopeSeg, sizeSeg);
  };

  async function load() {
    ctrl?.abort();
    const c = (ctrl = new AbortController());
    drawChoices();
    said.textContent = '…';
    text = '';
    body.replaceChildren(h('div', { class: 'skeleton', 'aria-busy': 'true', 'aria-label': 'Loading' }, h('div', { class: 'skel skel-line' }, h('i'), h('i'), h('i'), h('i'))));
    try {
      const r = await api('/api/pack' + qs({ ...filters, limit, turns: every || null }), { signal: c.signal });
      text = r.pack || '';
      said.textContent = `${f.plural(r.sessions, 'session')} · ${f.num(text.length)} characters`;
      body.replaceChildren(text ? md(text) : h('p', { class: 'dim' }, 'Nothing to hand off: no session is in this list.'));
      p.body.scrollTop = 0;
    } catch (e) {
      if (isAbort(e)) return;
      said.textContent = '';
      body.replaceChildren(errorBox(e, load));
    }
  }

  load();
}
