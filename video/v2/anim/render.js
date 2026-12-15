// Usage:
//   node render.js cues  <out.json>
//   node render.js stills <outdir> <t1,t2,...>      (absolute seconds)
//   node render.js frames <outdir> [from] [to]       (PNG sequence, resumable)
const { chromium } = require(require('module').createRequire(require('path').join(require('os').homedir(), '.dev-browser', 'package.json')).resolve('playwright-core'));
const path = require('path'), fs = require('fs');
(async () => {
  const [mode, out, a, b] = process.argv.slice(2);
  const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', args: ['--font-render-hinting=none', '--disable-lcd-text', '--force-color-profile=srgb'] });
  const page = await browser.newPage({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: 1 });
  await page.goto('file://' + path.resolve(__dirname, 'film.html'));
  await page.evaluate(() => window.__ready);
  const fontsOk = await page.evaluate(() => ['C059', 'Iosevka NFM', 'Google Sans Flex'].map(f => [f, document.fonts.check(`40px "${f}"`)]));
  console.error('fonts', JSON.stringify(fontsOk));
  const info = await page.evaluate(() => ({ frames: FILM.TOTAL_FRAMES, fps: FILM.FPS }));
  if (mode === 'cues') {
    fs.writeFileSync(out, JSON.stringify(await page.evaluate(() => FILM.cues()), null, 1));
  } else if (mode === 'stills') {
    fs.mkdirSync(out, { recursive: true });
    for (const t of a.split(',').map(Number)) {
      const f = Math.round(t * info.fps);
      await page.evaluate(f => FILM.seek(f), f);
      await page.screenshot({ path: path.join(out, `t${t.toFixed(2).padStart(6, '0')}.png`) });
    }
  } else if (mode === 'frames') {
    fs.mkdirSync(out, { recursive: true });
    const from = +(a || 0), to = +(b || info.frames);
    for (let f = from; f < to; f++) {
      const p = path.join(out, `f${String(f).padStart(5, '0')}.png`);
      if (fs.existsSync(p) && fs.statSync(p).size > 0) continue;
      await page.evaluate(f => FILM.seek(f), f);
      await page.screenshot({ path: p + '.tmp.png' });
      fs.renameSync(p + '.tmp.png', p);
      if (f % 150 === 0) console.error('frame', f, '/', to);
    }
  }
  await browser.close();
})().catch(e => { console.error(e); process.exit(1); });
