// The documentation's screenshots, taken from the synthetic history gen.py writes (see
// docs/development.md, "Screenshots"). A Playwright page function: run it with any
// Playwright — the MCP server's browser_run_code, or page.evaluate's caller of your own —
// against `asq serve --port 7882` over that history, from the repository's root.
//
// The history is written relative to now, and an agent's "at work" is believed for ten
// minutes after its transcript was last written: take the pictures soon after gen.py runs.
async (page) => {
  const BASE = 'http://127.0.0.1:7882';
  // Where the images go: this directory's parent, from wherever the repository is
  const DIR = (globalThis.process?.env?.ASQ_SHOTS_DIR || 'docs/screenshots') + '/';
  const HERO = '/s/claude/0e233f41-4192-4051-9807-bebcd81a88ce';
  // The status is said twice in the page — at the foot of the rail, in a phone's bar — and
  // one of the two is on screen
  const ready = async (p) => {
    await p.evaluate(() => document.fonts.ready);
    await p.locator('.sync-text', { hasText: 'up to date' }).first().waitFor({ state: 'attached' });
  };
  const out = async (p, file) => {
    await p.mouse.move(p.viewportSize().width - 10, p.viewportSize().height - 10);
    await p.waitForTimeout(1200);
    await p.screenshot({ path: DIR + file, scale: 'css' });
  };
  await page.setViewportSize({ width: 1440, height: 900 });
  // No theme chosen before, and no look before: a browser that has seen this history
  // would mark what changed since, and the pictures are of a first visit. Cleared from a
  // page of the server's that is not the page, which would write its look back as it left
  await page.goto(BASE + '/healthz');
  await page.evaluate(() => localStorage.clear());
  const shot = async (url, file) => {
    await page.goto(BASE + url);
    await ready(page);
    await out(page, file);
  };
  await shot('/', 'sessions.png');

  // the search over the page, with words in it
  await page.keyboard.press('/');
  await page.keyboard.type('retry backoff');
  await page.locator('.p-hit').first().waitFor();
  await out(page, 'palette.png');
  await page.keyboard.press('Escape');

  await shot('/search?q=' + encodeURIComponent('retry backoff'), 'search.png');
  await shot('/usage', 'usage.png');
  await shot('/failures', 'failures.png');
  await shot('/files', 'files.png');
  await shot('/digest', 'digest.png');

  // dark, by the page's own choice, then the system's again
  await page.goto(BASE + '/');
  await ready(page);
  await page.locator('.rail .theme-menu > button').click();
  await page.locator('.theme-menu .menu-item', { hasText: 'Dark' }).click();
  await out(page, 'sessions-dark.png');
  await page.locator('.rail .theme-menu > button').click();
  await page.locator('.theme-menu .menu-item', { hasText: 'As the system' }).click();

  // a session: from its top, turn 1 opened and its failed call opened too; then at the steps
  await page.goto(BASE + HERO + '#1');
  await ready(page);
  await page.waitForTimeout(800);
  await page.keyboard.press('o');
  const failed = page.locator('.step.tool[data-status="error"] .disc').first();
  await failed.waitFor();
  await page.waitForTimeout(500);
  await failed.click();
  await page.waitForTimeout(800);
  await page.evaluate(() => { document.activeElement && document.activeElement.blur(); window.scrollTo(0, 0); });
  await out(page, 'session.png');
  await page.evaluate(() => {
    const steps = document.querySelector('.turn.open .steps');
    window.scrollTo(0, steps.getBoundingClientRect().top + scrollY - document.querySelector('.dock').getBoundingClientRect().height - 16);
  });
  await out(page, 'session-steps.png');

  // the brief, over the session as it opens
  await page.goto(BASE + HERO);
  await ready(page);
  await page.waitForTimeout(800);
  await page.locator('.rbar').getByRole('button', { name: 'Brief' }).click();
  await page.locator('.sheet-modal .md, .sheet-modal .error-box').first().waitFor();
  await page.mouse.move(1000, 890);
  await page.waitForTimeout(600);
  await page.screenshot({ path: DIR + 'brief.png', scale: 'css' });

  // a phone: its own context, so that it is a phone and not a narrow desk
  const ctx = await page.context().browser().newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 3, isMobile: true, hasTouch: true, colorScheme: 'light' });
  const p = await ctx.newPage();
  try {
    await p.goto(BASE + '/');
    await ready(p);
    await out(p, 'phone-now.png');
    await p.goto(BASE + HERO);
    await ready(p);
    await p.waitForTimeout(800);
    await p.screenshot({ path: DIR + 'phone-session.png', scale: 'css' });
  } finally {
    await ctx.close();
  }
  return 'done';
}
