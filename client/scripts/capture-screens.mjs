// Captures docs/images from the web build of the app.
//
//   1. start the API with the CORS-free same-origin setup below, e.g.
//      ATTEST_HTTP_ADDR=:8097 ATTEST_MONGO_URI=... ./attestd
//   2. EXPO_PUBLIC_API_URL=http://localhost:8097 npx expo export --platform web --output-dir dist
//   3. serve dist on http://localhost:4173
//   4. seed a supervisor, a form, a site and one inspection
//   5. node scripts/capture-screens.mjs
//
// The screenshots are the real components driving the real API. They are web
// rendering, not device captures; see the Screens section of the README.

import puppeteer from 'puppeteer-core';
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';

const out = fileURLToPath(new URL('../../docs/images', import.meta.url));
fs.mkdirSync(out, { recursive: true });

const browser = await puppeteer.launch({
  executablePath: '/usr/bin/google-chrome',
  headless: 'new',
  args: ['--no-sandbox', '--disable-dev-shm-usage', '--font-render-hinting=none'],
});
const page = await browser.newPage();
await page.setViewport({ width: 390, height: 844, deviceScaleFactor: 2 });

const shot = async (name) => {
  await new Promise((r) => setTimeout(r, 700));
  await page.screenshot({ path: `${out}/${name}.png` });
  console.log('shot', name);
};
const waitText = async (pattern) => {
  await page.waitForFunction((src) => new RegExp(src, 'i').test(document.body.innerText), { timeout: 20000 }, pattern);
};
// Pressables render as plain divs on the web, so the click goes to the
// deepest element holding the text and bubbles up to the handler.
const clickText = async (pattern) => {
  const result = await page.evaluate((src) => {
    const re = new RegExp(src, 'i');
    // Buttons first: a Pressable is a real button on the web, while a plain
    // text node with the same words is only a label.
    const buttons = Array.from(document.querySelectorAll('[role="button"]'));
    const button = buttons.find((node) => re.test((node.textContent || '').trim()));
    if (button) {
      button.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      return 'OK_BUTTON';
    }
    const candidates = Array.from(document.querySelectorAll('div, span, a'));
    const target = candidates
      .filter((node) => re.test((node.textContent || '').trim()))
      .sort((a, b) => (a.textContent || '').length - (b.textContent || '').length)[0];
    if (!target) return 'NO_MATCH';
    target.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    return 'OK';
  }, pattern);
  console.log('click', pattern, result);
};

await page.goto('http://localhost:4173', { waitUntil: 'networkidle2' });
await waitText('sign in');
await shot('01-sign-in');

const inputs = await page.$$('input');
await inputs[0].type('super@attest.dev');
await inputs[1].type('demo-attest-pass');
await shot('02-sign-in-filled');

await clickText('^\\s*sign in\\s*$');
await waitText('inspections');
// The catalogue arrives after the screen does; wait for it rather than racing.
await waitText('north wing');
await new Promise((r) => setTimeout(r, 800));
await shot('03-inspections');

await clickText('north wing');
await waitText('start inspection');
await shot('04-start');

await clickText('start inspection');
await waitText('required');
await new Promise((r) => setTimeout(r, 1200));
await shot('05-form');

console.log('body:', (await page.evaluate(() => document.body.innerText)).slice(0, 600));
await browser.close();
