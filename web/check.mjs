// Browser check for web/index.html. Run: node web/check.mjs  (writes shots/ and prints results)
// Uses the playwright-core that already sits in ~/.dev-browser and the system Chromium.
import { createRequire } from 'node:module';
import { fileURLToPath, pathToFileURL } from 'node:url';
import path from 'node:path';
import os from 'node:os';

const require = createRequire(path.join(os.homedir(), '.dev-browser', 'package.json'));
const { chromium } = require('playwright-core');

const here = path.dirname(fileURLToPath(import.meta.url));
const page_url = pathToFileURL(path.join(here, 'index.html')).href;
const shots = path.join(here, 'shots');
const results = [];
const ok = (name, pass, info = '') => { results.push({ name, pass, info }); console.log(`${pass ? 'PASS' : 'FAIL'}  ${name}${info ? '  ' + info : ''}`); };

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium' });

async function open(width, height, opts = {}) {
  const ctx = await browser.newContext({ viewport: { width, height }, hasTouch: !!opts.touch, isMobile: !!opts.touch, reducedMotion: opts.reduced ? 'reduce' : 'no-preference', ...(opts.ctx || {}) });
  const page = await ctx.newPage();
  const errors = [], external = [];
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('pageerror', e => errors.push(String(e)));
  page.on('request', r => { if (!r.url().startsWith('file:') && !r.url().startsWith('data:')) external.push(r.url()); });
  await page.goto(page_url + (opts.hash || ''), { waitUntil: 'load' });
  return { ctx, page, errors, external };
}
const split = page => page.$eval('.diff', d => parseFloat(getComputedStyle(d).getPropertyValue('--split')));
const HERO_MS = 2700; // the whole load sequence is done by ~2.5s
// scroll through the page so every scroll-triggered moment plays, let them finish, go back up
async function settle(page) {
  const h = await page.evaluate(() => document.documentElement.scrollHeight);
  const vh = page.viewportSize().height;
  for (let y = 0; y <= h; y += Math.round(vh * 0.6)) { await page.evaluate(y => window.scrollTo({ top: y, behavior: 'instant' }), y); await page.waitForTimeout(180); }
  await page.waitForTimeout(2600);
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: 'instant' }));
  await page.waitForTimeout(200);
}
// every animated element in its final, readable state
const finalState = page => page.evaluate(() => {
  const bad = [];
  const show = '.hero .wrap>.label, .hero h1 .w, .ask-meta, .sheet, .bubble, .tool, .tool .c, .fact, .verdict, .reason, .scrawl, .flag, .sheet-foot, .strip .step p, .stamp';
  const still = '.hero h1 .w, .ask-meta, .bubble, .tool, .fact, .verdict, .reason, .flag, .stamp, .strip .step p';
  document.querySelectorAll(show).forEach(e => { const o = getComputedStyle(e).opacity; if (o !== '1') bad.push(`${e.getAttribute('class') || e.tagName} opacity=${o}`); });
  document.querySelectorAll(still).forEach(e => { const t = getComputedStyle(e).transform; if (t !== 'none' && t !== 'matrix(1, 0, 0, 1, 0, 0)') bad.push(`${e.getAttribute('class') || e.tagName} transform=${t}`); });
  document.querySelectorAll('svg path').forEach(p => { const cs = getComputedStyle(p); if (cs.opacity !== '1' || (parseFloat(cs.strokeDashoffset) || 0) !== 0) bad.push(`path opacity=${cs.opacity} dashoffset=${cs.strokeDashoffset}`); });
  const m = getComputedStyle(document.querySelector('.sheet')).transform.match(/matrix\(([^,]+),\s*([^,]+)/);
  const deg = m ? Math.atan2(+m[2], +m[1]) * 180 / Math.PI : 0;
  if (!(deg < -0.5 && deg > -0.9)) bad.push(`sheet tilt=${deg.toFixed(2)}deg`);
  const n = document.querySelector('#acc-n').textContent; if (n !== '97.69%') bad.push(`accuracy reads ${n}`);
  const dots = document.querySelector('.tool .dots'); if (dots && getComputedStyle(dots).opacity !== '0') bad.push('working dots still showing');
  if (document.querySelector('.sheet .tool').textContent.indexOf('Ran foresight on a local fork of mainnet') < 0) bad.push('tool line text missing');
  const running = document.getAnimations().filter(a => a.playState === 'running' || a.playState === 'paused').length;
  if (running) bad.push(`${running} animations not finished`);
  return bad;
});

for (const [w, h, touch] of [[1440, 900, false], [390, 844, true]]) {
  const tag = `@${w}`;
  const { ctx, page, errors, external } = await open(w, h, { touch, ctx: { permissions: ['clipboard-read', 'clipboard-write'] } });
  await page.waitForTimeout(HERO_MS);

  const ov = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  ok(`no horizontal scroll ${tag}`, ov <= 0, `overflow=${ov}px`);

  if (w === 1440) {
    const b = await page.$eval('.hero .btn', el => el.getBoundingClientRect().toJSON());
    ok('Connect button above the fold @1440x900', b.bottom <= 900 && b.top >= 0, `button top=${Math.round(b.top)} bottom=${Math.round(b.bottom)}`);
    await page.screenshot({ path: path.join(shots, 'index-1440-fold.png') });
  }
  await settle(page);
  const fin = await finalState(page);
  ok(`motion ends in the full final state ${tag}`, fin.length === 0, fin.join(' | '));
  await page.screenshot({ path: path.join(shots, `index-${w}.png`), fullPage: true });

  // slider: real pointer input
  await page.locator('.diff').scrollIntoViewIfNeeded();
  const box = await page.$eval('.diff', d => d.getBoundingClientRect().toJSON());
  const y = box.top + box.height / 2;
  const s0 = await split(page);
  if (!touch) {
    await page.mouse.move(box.left + box.width * s0 / 100, y);
    await page.mouse.down();
    await page.mouse.move(box.left + box.width * 0.4, y, { steps: 6 });
    await page.mouse.move(box.left + box.width * 0.2, y, { steps: 6 });
    await page.mouse.up();
    const s1 = await split(page);
    ok(`slider moves with mouse drag ${tag}`, Math.abs(s1 - 20) < 2, `${s0}% -> ${s1.toFixed(1)}%`);
  } else {
    // touch drag via CDP touch events (pointer events are derived from these)
    const cdp = await ctx.newCDPSession(page);
    const pts = [s0, 50, 35, 25].map(p => ({ x: box.left + box.width * p / 100, y }));
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [pts[0]] });
    for (const p of pts.slice(1)) await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [p] });
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
    const s1 = await split(page);
    ok(`slider moves with touch drag ${tag}`, Math.abs(s1 - 25) < 3, `${s0}% -> ${s1.toFixed(1)}%`);
  }
  await page.focus('.handle');
  const k0 = await split(page);
  await page.keyboard.press('ArrowRight');
  const k1 = await split(page);
  await page.keyboard.press('ArrowLeft'); await page.keyboard.press('ArrowLeft');
  const k2 = await split(page);
  ok(`slider keyboard arrows ${tag}`, Math.round(k1 - k0) === 5 && Math.round(k1 - k2) === 10, `${k0} -> ${k1} -> ${k2}`);
  const vnow = await page.$eval('.handle', h => +h.getAttribute('aria-valuenow'));
  ok(`slider aria-valuenow tracks ${tag}`, vnow === Math.round(k2), `aria-valuenow=${vnow}`);
  const pills = {};
  for (const [label, want] of [['Before', 100], ['After', 0], ['Split', 50]]) {
    await page.click(`.diff-ctl button:has-text("${label}")`);
    pills[label] = [await split(page), await page.$eval(`.diff-ctl button:has-text("${label}")`, b => b.getAttribute('aria-pressed'))];
  }
  const pillFit = () => page.evaluate(() => [...document.querySelectorAll('.toggle')].map(t => {
    const b = t.querySelector('button[aria-pressed="true"]'), p = t.querySelector('.pill');
    if (!b) return getComputedStyle(p).opacity === '0' ? 0 : 99;
    const r = b.getBoundingClientRect(), q = p.getBoundingClientRect();
    return Math.max(Math.abs(r.left - q.left), Math.abs(r.width - q.width), Math.abs(r.top - q.top), Math.abs(r.height - q.height)); }));
  await page.waitForTimeout(300);
  const fit1 = await pillFit();
  await page.setViewportSize({ width: w === 1440 ? 1200 : 360, height: h }); await page.waitForTimeout(300);
  const fit2 = await pillFit();
  await page.setViewportSize({ width: w, height: h }); await page.waitForTimeout(300);
  ok(`sliding pill sits under the pressed button, also after resize ${tag}`, [...fit1, ...fit2].every(d => d <= 1), `off by px: ${fit1.map(d => d.toFixed(1))} / resized ${fit2.map(d => d.toFixed(1))}`);
  ok(`Before/Split/After pills ${tag}`, pills.Before[0] === 100 && pills.After[0] === 0 && pills.Split[0] === 50 && pills.Split[1] === 'true', JSON.stringify(pills));

  // install pills + copy
  ok(`copy button exists ${tag}`, await page.locator('#copy').isVisible());
  await page.click('[data-client="cursor"]');
  await page.click('#copy');
  await page.waitForTimeout(150);
  const label = await page.textContent('#copy');
  let clip = '';
  try { clip = await page.evaluate(() => navigator.clipboard.readText()); } catch (e) { clip = '(clipboard unreadable: ' + e.message + ')'; }
  ok(`client pill + copy ${tag}`, (await page.textContent('#cmd')) .endsWith('| sh -s -- --client cursor') && label === 'Copied', `button="${label}" clipboard="${clip}"`);

  ok(`no console errors ${tag}`, errors.length === 0, errors.join(' | '));
  ok(`no network fetches ${tag}`, external.length === 0, external.join(' '));
  await ctx.close();
}

// diff hint: one sweep on first view, stopped at once by a touch
{
  const { ctx, page } = await open(1440, 900);
  await page.evaluate(() => document.querySelector('.diff').scrollIntoView({ block: 'center', behavior: 'instant' }));
  await page.waitForTimeout(650);
  const mid = await split(page);
  const box = await page.$eval('.diff', d => d.getBoundingClientRect().toJSON());
  await page.mouse.click(box.left + box.width * 0.7, box.top + box.height / 2);
  await page.waitForTimeout(1200);
  const after = await split(page);
  ok('diff hint sweeps on first view, stops on touch', mid < 54 && mid > 28 && Math.abs(after - 70) < 1, `mid-hint=${mid.toFixed(1)}% after click at 70%: ${after.toFixed(1)}%`);
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: 'instant' }));
  await page.waitForTimeout(100);
  await page.evaluate(() => document.querySelector('.diff').scrollIntoView({ block: 'center', behavior: 'instant' }));
  await page.waitForTimeout(900);
  ok('diff hint plays only once', Math.abs((await split(page)) - after) < 0.5);
  await ctx.close();
}

// a section already in view on load ends in its final state without any scrolling
for (const hash of ['#notes', '#accuracy']) {
  const { ctx, page } = await open(1440, 900, { hash });
  await page.waitForTimeout(2000);
  const bad = await page.evaluate(() => {
    const b = [];
    document.querySelectorAll(location.hash === '#notes' ? '.stamp' : '.acc .wave path').forEach(e => { const cs = getComputedStyle(e); if (cs.opacity !== '1' || !/^(none|matrix\(1, 0, 0, 1, 0, 0\))$/.test(cs.transform) || (parseFloat(cs.strokeDashoffset) || 0) !== 0) b.push(e.getAttribute('class') || e.tagName); });
    if (location.hash === '#accuracy' && document.querySelector('#acc-n').textContent !== '97.69%') b.push('count=' + document.querySelector('#acc-n').textContent);
    return b; });
  ok(`starts in view (${hash}): final state reached`, bad.length === 0, bad.join(' | '));
  await ctx.close();
}

// the count-up does not shift the layout
{
  const { ctx, page } = await open(1440, 900);
  await page.evaluate(() => document.querySelector('#accuracy').scrollIntoView({ behavior: 'instant' }));
  const xs = [];
  for (let i = 0; i < 10; i++) { xs.push(await page.$eval('#acc-title', e => Math.round(e.getBoundingClientRect().left))); await page.waitForTimeout(80); }
  const txt = await page.textContent('#acc-n');
  ok('97.69% count-up keeps the layout still', new Set(xs).size === 1 && txt === '97.69%', `title x=${[...new Set(xs)].join(',')} final="${txt}"`);
  await ctx.close();
}

// no JS: everything readable as written
{
  const { ctx, page } = await open(1440, 900, { ctx: { javaScriptEnabled: false } });
  const fin = (await finalState(page)).filter(b => !/^accuracy|animations/.test(b));
  ok('no JS: page shows its final state', fin.length === 0, fin.join(' | '));
  await ctx.close();
}

// reduced motion: final states at once, no movement anywhere on the page
{
  const { ctx, page, errors } = await open(1440, 900, { reduced: true });
  const fin = await finalState(page);
  ok('reduced motion: final state complete with no scrolling', fin.length === 0, fin.join(' | '));
  const anims = await page.evaluate(() => document.getAnimations().map(a => a.constructor.name + ':' + (a.effect?.target?.getAttribute('class') || '')).join(', ') || 0);
  ok('reduced motion: no animations created', anims === 0, `animations=${anims}`);
  await page.screenshot({ path: path.join(shots, 'index-1440-reduced.png'), fullPage: true });
  await page.evaluate(() => document.querySelector('.diff').scrollIntoView({ block: 'center', behavior: 'instant' }));
  await page.waitForTimeout(900);
  ok('reduced motion: no diff hint sweep', (await split(page)) === 55, `split=${await split(page)}`);
  const t = await page.evaluate(() => { const d = document.querySelector('.diff'); d.classList.add('snap'); return getComputedStyle(d.querySelector('.pane.after')).transitionDuration + ' / ' + getComputedStyle(document.documentElement).scrollBehavior; });
  ok('prefers-reduced-motion turns off motion', /^0s \/ auto$/.test(t), t);
  ok('no console errors (reduced motion)', errors.length === 0, errors.join(' | '));
  await ctx.close();
}

// hero frame strip: pause every running animation, then step page time
{
  const { ctx, page, errors } = await open(1440, 900);
  await page.waitForSelector('.sheet.in', { state: 'attached' });
  await page.evaluate(() => { const p0 = performance.now(); const as = document.getAnimations().filter(a => a.playState === 'running'); as.forEach(a => { a.pause(); a._c0 = a.currentTime; }); window.__fr = { as, p0 }; });
  const frames = [0, 500, 1000, 1500, 2500];
  for (const t of frames) {
    await page.evaluate(t => { const { as, p0 } = window.__fr; as.forEach(a => { a.currentTime = a._c0 + (t - p0); }); }, t);
    await page.screenshot({ path: path.join(shots, `hero-motion-${String(t).padStart(4, '0')}.png`) });
  }
  ok('hero frame strip saved', errors.length === 0, frames.map(t => `hero-motion-${String(t).padStart(4, '0')}.png`).join(' '));
  await ctx.close();
}

// links: in-page anchors resolve; external links answer
{
  const { ctx, page } = await open(1440, 900);
  const hrefs = await page.$$eval('a[href]', as => [...new Set(as.map(a => a.getAttribute('href')))]);
  const ids = await page.$$eval('[id]', es => es.map(e => e.id));
  const anchors = hrefs.filter(h => h.startsWith('#'));
  const missing = anchors.filter(h => !ids.includes(h.slice(1)));
  ok('in-page links resolve', missing.length === 0, `${anchors.join(' ')}${missing.length ? '  missing: ' + missing : ''}`);
  for (const u of hrefs.filter(h => /^https?:/.test(h))) {
    let status = 'error';
    for (let i = 0; i < 2 && status !== 200; i++) {
      try { const r = await fetch(u, { redirect: 'follow', signal: AbortSignal.timeout(20000) }); status = r.status; } catch (e) { status = 'error: ' + e.message; }
    }
    ok(`link answers 200: ${u}`, status === 200, `status=${status}`);
  }
  await ctx.close();
}

await browser.close();
const failed = results.filter(r => !r.pass).length;
console.log(`\n${results.length - failed}/${results.length} checks passed`);
process.exit(failed ? 1 : 0);
