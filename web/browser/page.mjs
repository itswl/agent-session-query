// The page in a browser: what TestThePageInABrowser (web/browser_test.go) runs, once for each
// engine, against a server it started over a history it wrote. See docs/development.md,
// "The page in a browser".
//
// Each check opens the page as a person would — at a desk's size or a phone's — does one
// thing, and says what it found in the terms of what a person would have seen go wrong: a
// menu past the edge of the screen, a sheet that does not scroll, a button that shows
// nothing more. A check also fails on what the page did behind it: a script that threw, an
// error on the console, a request the server refused.
//
// Exit 0 when every check passed, 1 when one did not (they are listed), 3 when the engine
// is not installed for this playwright-core, which the test takes for a reason to skip.
import fs from 'node:fs';
import { chromium, firefox, webkit } from 'playwright-core';

const need = (name) => {
  const value = process.env[name];
  if (!value) {
    console.error(`page.mjs: ${name} is not set — it is run by go test ./web -run TestThePageInABrowser`);
    process.exit(2);
  }
  return value;
};
const ENGINE = process.env.ASQ_BROWSER || 'chromium';
const BASE = need('ASQ_URL'); // the server for this machine alone
const GUARDED = need('ASQ_GUARDED_URL'); // the one that asks for a token
const TOKEN = need('ASQ_TOKEN');
const LONG = need('ASQ_LONG'); // the ref of a session of many turns
const LONG_FILE = need('ASQ_LONG_FILE'); // its transcript
const PROJECTS = Number(need('ASQ_PROJECTS')); // how many directories the history's sessions ran in
const ONLY = process.env.ASQ_CHECK || ''; // run only the checks whose name holds this

const DESK = { width: 1440, height: 900 };
const LOW_DESK = { width: 1280, height: 720 };
const PHONE = { width: 390, height: 844 };
const PHONES = [{ width: 320, height: 568 }, PHONE, { width: 430, height: 932 }, { width: 844, height: 390 }];
const SEVEN = 7; // the projects the rail lists before N more
const at = (size) => `${size.width}×${size.height}`;

let browser;
try {
  browser = await { chromium, firefox, webkit }[ENGINE].launch();
} catch (e) {
  const said = String(e.message);
  if (/Executable doesn't exist|playwright install/i.test(said)) {
    console.log(said.split('\n').find((line) => line.trim()) || said);
    process.exit(3);
  }
  throw e;
}

const passed = [];
const failed = [];
const must = (ok, what) => {
  if (!ok) throw new Error(what);
};
// until waits for the page to say yes, and says what was waited for when it never does
const until = async (page, what, test, arg, timeout = 10000) => {
  try {
    await page.waitForFunction(test, arg, { timeout });
  } catch {
    throw new Error(what);
  }
};

// check runs one check in a page of its own. allow is what the check expects of the page's
// troubles — a 401 where it is asking without a token — and so does not fail on.
async function check(name, size, run, { touch = false, allow = null } = {}) {
  name = `${name} (${at(size)})`;
  if (ONLY && !name.includes(ONLY)) return;
  const context = await browser.newContext({ viewport: size, hasTouch: touch, colorScheme: 'light' });
  const page = await context.newPage();
  const trouble = [];
  const note = (what) => {
    if (!allow || !allow.test(what)) trouble.push(what);
  };
  page.on('pageerror', (e) => note('a script threw: ' + e.message));
  page.on('console', (m) => {
    if (m.type() === 'error') note('the console says: ' + m.text());
  });
  page.on('response', (r) => {
    if (r.status() >= 400) note(`${r.status()} for ${new URL(r.url()).pathname}`);
  });
  try {
    await run(page, context);
    must(!trouble.length, trouble.slice(0, 4).join('; '));
    passed.push(name);
  } catch (e) {
    failed.push(`${name}: ${String(e.message).split('\n')[0]}${trouble.length ? ' — and ' + trouble.slice(0, 2).join('; ') : ''}`);
  } finally {
    await context.close();
  }
}

// board opens the first view and waits for what it lists
const board = async (page, base = BASE) => {
  await page.goto(base + '/');
  await page.locator('.lane').first().waitFor();
};
// session opens the long session and waits for its turns
const session = async (page) => {
  await page.goto(BASE + '/s/' + LONG);
  await page.locator('.turn').first().waitFor();
};
// settled waits for a view to say its name and to have drawn what it was waiting for
const settled = async (page, path, heading) => {
  await until(page, `the view at ${path} never said ${heading}`, (heading) => document.querySelector('#main h1')?.textContent.trim() === heading, heading);
  await until(page, 'the view stayed busy', () => !document.querySelector('#main [aria-busy="true"]') && !document.querySelector('#shell').hidden);
};
// The page is never wider than the window: on a phone a wider page is drawn smaller
const notWider = (page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth + 1);

// ---- every view comes up ----

for (const size of [DESK, PHONE]) {
  for (const [path, heading] of [['/', 'Now'], ['/digest', 'Digest'], ['/failures', 'Failures'], ['/files', 'Files'], ['/usage', 'Usage']]) {
    await check(`${heading} comes up`, size, async (page) => {
      await page.goto(BASE + path);
      await settled(page, path, heading);
      const frame = await page.evaluate(() => {
        const shown = (id) => document.getElementById(id).getClientRects().length > 0;
        return { rail: shown('rail'), bar: shown('appbar'), tabs: shown('tabbar') };
      });
      if (size === PHONE) must(!frame.rail && frame.bar && frame.tabs, 'a phone has the bar and the tabs, not the rail: ' + JSON.stringify(frame));
      else must(frame.rail && !frame.tabs, 'a desk has the rail, not the tabs: ' + JSON.stringify(frame));
      must(await notWider(page), 'the page is wider than the window');
    });
  }
  await check('a session comes up', size, async (page) => {
    await session(page);
    const turns = await page.locator('.turn').count();
    must(turns >= 40, `the session shows ${turns} turns of its forty`);
    must(await notWider(page), 'the page is wider than the window');
  });
}

// ---- the page never writes out a value it did not have ----

// A value a view never had, written out, says "undefined" where a table or a figure should
// be: Usage did, in every window but all time, from v1.6.0 to v1.6.12. Every view is read in
// every window, its text and what its titles, labels and links say; nothing in the history
// the test wrote holds such a word.
const STRAY = /\b(?:undefined|null|NaN|Infinity)\b|\[object \w+\]/;
// stray says where the page writes out such a word, and after which heading; nothing when
// it writes out none
const stray = async (page, where) => {
  const found = await page.evaluate((source) => {
    const word = new RegExp(source);
    const found = [];
    let heading = 'the top';
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT, (n) =>
      n.nodeType === Node.ELEMENT_NODE && n.matches('script, style, noscript, template') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      if (n.nodeType === Node.TEXT_NODE) {
        if (word.test(n.data)) found.push(`“${n.data.trim().slice(0, 40)}” after ${heading}`);
        continue;
      }
      if (/^H[1-3]$/.test(n.tagName)) heading = `“${n.textContent.trim().slice(0, 40)}”`;
      for (const name of ['title', 'aria-label', 'href', 'placeholder', 'alt']) {
        const value = n.getAttribute(name);
        if (value && word.test(value)) found.push(`a ${n.localName}'s ${name} “${value.slice(0, 40)}” after ${heading}`);
      }
    }
    return found;
  }, STRAY.source);
  const times = new Map();
  for (const said of found) times.set(said, (times.get(said) || 0) + 1);
  return found.length ? `${where} says ` + [...times].slice(0, 3).map(([said, n]) => (n > 1 ? `${said} (${n} times)` : said)).join(', ') : '';
};

for (const size of [DESK, PHONE]) {
  for (const [path, heading] of [['/digest', 'Digest'], ['/failures', 'Failures'], ['/files', 'Files'], ['/usage', 'Usage']]) {
    await check(`${heading} writes out nothing it did not have, in any window`, size, async (page) => {
      const wrong = [];
      // the view's own window first, then each a person can choose
      for (const since of ['', '24h', '7d', '30d', 'all']) {
        const at = path + (since && '?since=' + since);
        await page.goto(BASE + at);
        await settled(page, at, heading);
        wrong.push(await stray(page, at));
      }
      must(!wrong.some(Boolean), wrong.filter(Boolean).join('; '));
    });
  }
  await check('Now and a session write out nothing they did not have', size, async (page) => {
    await board(page);
    await settled(page, '/', 'Now');
    const wrong = [await stray(page, '/')];
    await session(page);
    wrong.push(await stray(page, 'the session'));
    must(!wrong.some(Boolean), wrong.filter(Boolean).join('; '));
  });
}

// ---- the rail: N more ----

for (const size of [DESK, LOW_DESK]) {
  await check('N more lists the rest of the projects', size, async (page) => {
    await board(page);
    // All projects, and the seven used most recently: the rest are behind the button
    await until(page, 'the rail never listed its seven projects', (n) => [...document.querySelectorAll('.nav-projects li')].filter((li) => li.getClientRects().length > 0).length === n && !!document.querySelector('.nav-more'), SEVEN + 1);
    const look = () =>
      page.evaluate(() => {
        const list = document.querySelector('.nav-projects');
        const more = document.querySelector('.nav-more');
        const rail = document.querySelector('.rail');
        const foot = document.querySelector('.rail-foot').getBoundingClientRect();
        const rows = [...list.querySelectorAll('li')];
        const box = list.getBoundingClientRect();
        const last = rows[rows.length - 1].getBoundingClientRect();
        return {
          shown: rows.filter((li) => li.getClientRects().length > 0).length,
          button: more.textContent.trim(),
          expanded: more.getAttribute('aria-expanded'),
          lastInView: last.height > 0 && last.top >= box.top - 1 && last.bottom <= box.bottom + 1,
          railScrolls: rail.scrollHeight > rail.clientHeight + 1,
          footInside: foot.bottom <= innerHeight + 1,
        };
      });
    let seen = await look();
    must(seen.shown === SEVEN + 1 && seen.button === `${PROJECTS - SEVEN} more` && seen.expanded === 'false', 'before: ' + JSON.stringify(seen));
    await page.click('.nav-more');
    await until(page, 'N more showed no more projects', (n) => [...document.querySelectorAll('.nav-projects li')].filter((li) => li.getClientRects().length > 0).length === n, PROJECTS + 1, 3000);
    await page.evaluate(() => {
      const list = document.querySelector('.nav-projects');
      list.scrollTop = list.scrollHeight;
    });
    seen = await look();
    must(seen.button === 'Fewer' && seen.expanded === 'true', 'opened, the button: ' + JSON.stringify(seen));
    must(seen.lastInView, 'the last project cannot be got at');
    must(!seen.railScrolls && seen.footInside, 'the rail lost its foot to the list: ' + JSON.stringify(seen));
    await page.click('.nav-more');
    await until(page, 'Fewer left more than the seven', (n) => [...document.querySelectorAll('.nav-projects li')].filter((li) => li.getClientRects().length > 0).length === n, SEVEN + 1, 3000);
    seen = await look();
    must(seen.button === `${PROJECTS - SEVEN} more` && seen.expanded === 'false', 'closed again: ' + JSON.stringify(seen));
  });
}

// ---- menus stay on the screen ----

// What the open menus are, against the window and the bars they open between
const menus = (page) =>
  page.evaluate(() => {
    const shown = (el) => !!el && el.getClientRects().length > 0;
    const bar = document.getElementById('appbar');
    const tabs = document.getElementById('tabbar');
    const width = document.documentElement.clientWidth;
    return {
      width,
      height: innerHeight,
      wider: document.documentElement.scrollWidth > width + 1,
      barBottom: shown(bar) ? bar.getBoundingClientRect().bottom : 0,
      tabsTop: shown(tabs) ? tabs.getBoundingClientRect().top : innerHeight,
      open: [...document.querySelectorAll('.menu')].filter((m) => !m.hidden && shown(m)).map((m) => {
        const b = m.getBoundingClientRect();
        // The last thing in it can be got at: scrolled to its end, the last item is what stands there
        const items = m.querySelectorAll('.menu-item');
        const last = items[items.length - 1];
        const was = m.scrollTop;
        m.scrollTop = m.scrollHeight;
        const lb = last?.getBoundingClientRect();
        const hit = last && document.elementFromPoint(Math.min(width - 1, Math.max(0, lb.left + lb.width / 2)), Math.min(innerHeight - 1, Math.max(0, lb.top + lb.height / 2)));
        m.scrollTop = was;
        return { left: Math.round(b.left), right: Math.round(b.right), top: Math.round(b.top), bottom: Math.round(b.bottom), items: items.length, lastGotAt: !!hit && (hit === last || last.contains(hit)) };
      }),
    };
  });
const onScreen = (what, seen) => {
  must(seen.open.length === 1, `${what}: ${seen.open.length} menus are open`);
  const m = seen.open[0];
  const where = ` — the menu is at ${JSON.stringify([m.left, m.top, m.right, m.bottom])} in a window of ${seen.width}×${seen.height}`;
  must(m.left >= 0 && m.right <= seen.width + 1, `${what} runs past a side of the screen` + where);
  must(m.top >= seen.barBottom - 2 && m.bottom <= seen.tabsTop + 1, `${what} runs under the bar, the tabs or the window's edge (${Math.round(seen.barBottom)}–${Math.round(seen.tabsTop)})` + where);
  must(m.items > 0 && m.lastGotAt, `the last item of ${what} cannot be got at` + where);
  must(!seen.wider, `${what} made the page wider than the screen`);
};
const opened = async (page, button, what) => {
  await page.locator(button).click();
  await until(page, `${what} did not open`, () => [...document.querySelectorAll('.menu')].some((m) => !m.hidden && m.getClientRects().length > 0), null, 3000);
  await page.waitForTimeout(250); // where a menu goes is settled a frame after it opens
  onScreen(what, await menus(page));
  await page.keyboard.press('Escape');
  await until(page, `${what} did not close on Escape`, () => ![...document.querySelectorAll('.menu')].some((m) => !m.hidden && m.getClientRects().length > 0), null, 3000);
};

for (const size of PHONES) {
  await check('a menu stays on the screen', size, async (page) => {
    await board(page);
    await opened(page, '.project-btn', 'the list of projects');
    await opened(page, '.dropdown > .btn:not(.project-btn)', 'Filters');
    await opened(page, '#appbar .appbar-menu > button', 'the menu in the bar');
    await page.goto(BASE + '/digest');
    await page.locator('.project-btn').waitFor();
    await opened(page, '.project-btn', 'the list of projects in a report');
    await session(page);
    await opened(page, '.rbar-menu > button', "the session's menu");
  }, { touch: true });
}
for (const size of [DESK, LOW_DESK]) {
  await check('a menu stays on the screen', size, async (page) => {
    await board(page);
    await opened(page, '#rail .theme-menu > button', 'the theme menu at the foot of the rail');
    must(await page.evaluate(() => { const rail = document.querySelector('.rail'); return rail.scrollHeight <= rail.clientHeight + 1; }), 'the rail scrolls');
    await opened(page, '.project-btn', 'the list of projects');
    await opened(page, '.dropdown > .btn:not(.project-btn)', 'Filters');
  });
}

// ---- a sheet scrolls, and the page beneath it stays ----

for (const size of [DESK, PHONE]) {
  const phone = size === PHONE;
  await check('the Brief sheet scrolls', size, async (page, context) => {
    await session(page);
    // On a desk the reading bar stays with the page, and the session is read some way down;
    // on a phone the button is under the title, at the top
    if (!phone) {
      await page.evaluate(() => scrollTo(0, 1500));
      must((await page.evaluate(() => scrollY)) > 1000, 'the session does not scroll: its page is to be taller than the window');
    }
    await page.locator('button:visible', { hasText: /^Brief$/ }).first().click();
    const body = '.modal .panel > .panel-body';
    await until(page, 'the brief never came', (body) => (document.querySelector(body)?.textContent.trim().length || 0) > 200, body);
    const room = () => page.evaluate((body) => { const el = document.querySelector(body); return el.scrollHeight - el.clientHeight; }, body);
    if ((await room()) < 300) {
      await page.locator('.modal button', { hasText: 'Whole session' }).click();
      await until(page, 'the brief of the whole session is no taller than the sheet: the history is to hold a longer session', (body) => { const el = document.querySelector(body); return el.scrollHeight - el.clientHeight >= 300; }, body);
    }
    const most = await room();
    const where = () => page.evaluate((body) => ({ sheet: Math.round(document.querySelector(body).scrollTop), page: Math.round(scrollY) }), body);
    const began = await where();
    const moved = async (what, test, arg) => {
      await until(page, what, test, arg, 4000);
      const now = await where();
      must(now.page === began.page, `${what.split(':')[0]}: the page beneath the sheet moved from ${began.page} to ${now.page}`);
    };
    // A scroll goes on for a moment after what set it off, where an engine eases it: the
    // sheet is at rest once it has stood still for some frames
    const rest = () =>
      page.evaluate((body) => new Promise((done) => {
        const el = document.querySelector(body);
        let was = el.scrollTop;
        let still = 0;
        const frame = () => {
          still = el.scrollTop === was ? still + 1 : 0;
          was = el.scrollTop;
          if (still >= 8) done();
          else requestAnimationFrame(frame);
        };
        requestAnimationFrame(frame);
      }), body);
    const top = async () => {
      await rest();
      await page.evaluate((body) => document.querySelector(body).scrollTo({ top: 0, behavior: 'instant' }), body);
      await rest();
    };
    const box = await page.locator(body).boundingBox();
    const [x, y] = [Math.round(box.x + box.width / 2), Math.round(box.y + box.height / 2)];

    // A finger, drawn up the sheet. Only Chromium can be given the touches one makes
    if (ENGINE === 'chromium' && phone) {
      const cdp = await context.newCDPSession(page);
      const finger = (type, at) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: at === null ? [] : [{ x, y: at, id: 1 }] });
      await finger('touchStart', y);
      for (let step = 1; step <= 12; step++) {
        await finger('touchMove', y - step * 20);
        await page.waitForTimeout(16);
      }
      await finger('touchEnd', null);
      await moved('a finger on the sheet: it does not scroll', (body) => document.querySelector(body).scrollTop > 0, body);
      await top();
    }

    // A wheel, or two fingers on a trackpad
    await page.mouse.move(x, y);
    await page.mouse.wheel(0, 240);
    await moved('a wheel over the sheet: it does not scroll', (body) => document.querySelector(body).scrollTop > 0, body);
    await top();

    // The keys that scroll, with the focus where the sheet put it
    must(await page.evaluate(() => !!document.activeElement.closest('.modal')), 'the focus is not in the sheet');
    await page.keyboard.press('End');
    await moved('End: the sheet is not at its end', ([body, most]) => document.querySelector(body).scrollTop >= most - 2, [body, most]);
    await page.keyboard.press('Home');
    await moved('Home: the sheet is not at its top', (body) => document.querySelector(body).scrollTop === 0, body);
    await page.keyboard.press('PageDown');
    await moved('Page Down: the sheet did not move', (body) => document.querySelector(body).scrollTop > 100, body);
    await page.keyboard.press('PageUp');
    await moved('Page Up: the sheet did not move back', (body) => document.querySelector(body).scrollTop === 0, body);
    await page.keyboard.press('ArrowDown');
    await moved('the down arrow: the sheet did not move', (body) => document.querySelector(body).scrollTop > 0, body);

    // One thing in the sheet scrolls. Two, one inside the other, was how it came not to
    // scroll at all: the inner one had nothing to scroll and kept the wheel from the outer
    const scrollers = await page.evaluate(() => [...document.querySelectorAll('.modal .modal-box *')].filter((el) => /auto|scroll/.test(getComputedStyle(el).overflowY) && el.clientHeight > 0).map((el) => el.className));
    must(scrollers.length === 1, 'the sheet holds more than the one thing that scrolls: ' + JSON.stringify(scrollers));

    await page.keyboard.press('Escape');
    await until(page, 'Escape did not close the sheet', () => !document.querySelector('.modal'), null, 3000);
    const after = await page.evaluate(() => ({ page: Math.round(scrollY), focus: document.activeElement?.textContent.trim() }));
    must(after.page === began.page, `closing the sheet moved the page from ${began.page} to ${after.page}`);
    must(after.focus === 'Brief', `the focus did not go back to the button that opened the sheet, but to "${after.focus}"`);
  }, { touch: phone });
}

// ---- the search over the page ----

await check('the search over the page finds a turn and opens it', DESK, async (page) => {
  await board(page);
  await page.keyboard.press('/');
  const input = page.locator('.palette input');
  await input.waitFor();
  must(await input.evaluate((el) => el === document.activeElement), 'the search opened without the focus in its box');
  await page.keyboard.type('retry backoff');
  await page.locator('.p-hit').first().waitFor();
  const chosen = () => page.evaluate(() => [...document.querySelectorAll('.p-item')].findIndex((el) => el.getAttribute('aria-selected') === 'true'));
  must((await chosen()) === 0, 'the first result is not the one chosen');
  await page.keyboard.press('ArrowDown');
  must((await chosen()) === 1, 'the down arrow did not move to the second result');
  must((await input.inputValue()) === 'retry backoff', 'the arrow changed what was typed');
  await page.keyboard.press('ArrowUp');
  must((await chosen()) === 0, 'the up arrow did not move back to the first result');
  const href = await page.locator('.p-hit').first().getAttribute('href');
  await page.keyboard.press('Enter');
  await until(page, 'Enter did not open the result', (path) => location.pathname === path && !document.querySelector('.modal'), href.split('#')[0]);
  await page.locator('.turn').first().waitFor();
});

// ---- the theme ----

await check('a theme chosen is kept', DESK, async (page) => {
  await board(page);
  const seen = () =>
    page.evaluate(() => ({
      theme: document.documentElement.dataset.theme || '',
      kept: localStorage.getItem('asq-theme') || '',
      ground: getComputedStyle(document.body).backgroundColor,
      bar: [...document.querySelectorAll('meta[name="theme-color"]')].map((m) => m.content).join(' '),
    }));
  const light = await seen();
  must(light.theme === '' && light.kept === '', 'a first visit has a theme already: ' + JSON.stringify(light));
  const choose = async (label) => {
    await page.click('#rail .theme-menu > button');
    await page.locator('#rail .theme-menu .menu-item', { hasText: label }).click();
  };
  await choose('Dark');
  await until(page, 'Dark was chosen and the page is not dark', () => document.documentElement.dataset.theme === 'dark');
  const dark = await seen();
  must(dark.kept === 'dark', 'the choice was not kept: ' + JSON.stringify(dark));
  must(dark.ground !== light.ground, 'the page kept its colour: ' + dark.ground);
  must(dark.bar !== light.bar, "the browser's bar was told no other colour: " + dark.bar);
  await page.reload();
  await page.locator('.lane').first().waitFor();
  const again = await seen();
  must(again.theme === 'dark' && again.ground === dark.ground && again.bar === dark.bar, 'loaded again, the page is not as it was left: ' + JSON.stringify(again));
  await choose('As the system');
  await until(page, 'As the system left the theme chosen', () => !document.documentElement.dataset.theme);
  must((await seen()).kept === '', 'As the system left the choice kept');
});

// ---- a token ----

await check('a server with a token asks for it, and lets its holder in', DESK, async (page) => {
  await page.goto(GUARDED + '/');
  await page.locator('#token').waitFor();
  must((await page.locator('.lane').count()) === 0, 'the page shows sessions before the token is given');
  await page.fill('#token', 'not-the-token-0123456789abcdef');
  await page.click('form.login button[type=submit]');
  await until(page, 'a wrong token was not said to be wrong', () => (document.querySelector('.login-error')?.textContent.trim().length || 0) > 0);
  must((await page.locator('.lane').count()) === 0, 'a wrong token let the page in');
  await page.fill('#token', TOKEN);
  await page.click('form.login button[type=submit]');
  await page.locator('.lane').first().waitFor();
  await page.reload();
  await page.locator('.lane').first().waitFor();
  must((await page.locator('#token').count()) === 0, 'loaded again, the page asks for the token again');
  await page.click('button[aria-label="Sign out"]');
  await page.locator('#token').waitFor();
  must((await page.locator('.lane').count()) === 0, 'signed out, the page still shows sessions');
}, { allow: /\b401\b/ });

// ---- a turn written while the page is open ----

// Last, since it adds to the history: a turn that the agent's CLI writes while the session
// is being read shows without the page being loaded again.
await check('a turn written while the session is open shows', DESK, async (page) => {
  await session(page);
  const before = await page.locator('.turn').count();
  await page.evaluate(() => { window.sameDocument = true; });
  const last = JSON.parse(fs.readFileSync(LONG_FILE, 'utf8').trim().split('\n').pop());
  const row = (kind, n, message) => JSON.stringify({ type: kind, uuid: `written-${ENGINE}-${before}-${n}`, sessionId: last.sessionId, cwd: last.cwd, gitBranch: 'main', timestamp: new Date(Date.now() + n).toISOString(), message }) + '\n';
  const said = `Written by ${ENGINE} while the page was open.`;
  fs.appendFileSync(LONG_FILE,
    row('user', 0, { role: 'user', content: 'One more step: say that this turn arrived.' }) +
    row('assistant', 1, { id: `msg_written_${ENGINE}_${before}`, role: 'assistant', model: 'claude-opus-5', content: [{ type: 'text', text: said }], usage: { input_tokens: 10, output_tokens: 10 }, stop_reason: 'end_turn' }));
  await until(page, `the turn written to the transcript never showed: the page still has ${before} turns`, (n) => document.querySelectorAll('.turn').length === n, before + 1, 20000);
  await until(page, 'the new turn does not say what was written', (said) => document.querySelector('#main').textContent.includes(said), said);
  must(await page.evaluate(() => window.sameDocument === true), 'the page was loaded again to show it');
});

await browser.close();
const version = browser.version();
for (const name of passed) console.log('ok    ' + name);
for (const line of failed) console.log('FAIL  ' + line);
console.log(`${ENGINE} ${version}: ${passed.length} passed, ${failed.length} failed`);
if (!passed.length && !failed.length) {
  console.log(`no check is named like ${JSON.stringify(ONLY)}`);
  process.exit(1);
}
process.exit(failed.length ? 1 : 0);
