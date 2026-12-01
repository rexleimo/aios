import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { peer, installedChromium } from '../fixtures/browser.mjs';
import { openPages } from '../fixtures/pages.mjs';
import { decodePNG } from '../fixtures/png.mjs';

// Actual-browser draft. Never imported as a fake browser implementation or run during design validation.
export async function assertTwelveTools(context) {
  const executablePath = await installedChromium(context);
  const observations = {};
  for (const implementation of ['legacy', 'native']) {
    const pages = context.owned.own(await openPages());
    const browser = await peer(context, implementation, { default: { name: 'default', executablePath, headless: true } });
    const before = await browser.call('browser_health');
    assert.equal(before.browserReady, false);
    // Fresh non-CDP/unlocked profile: source launch180s + goto30s + harness5s, fixed before execution.
    const launch = await browser.call('browser_launch', { url: pages.origin + '/page', headless: true }, 215000);
    assert.deepEqual(launch, { success: true, profile: 'default', effectiveProfile: 'default', headless: true, visible: false, launchMode: 'persistent-local', connectedOverCdp: false });
    const tabs = await browser.call('browser_list_tabs');
    assert.equal(tabs.tabs.length, 1);
    assert.equal(tabs.tabs[0].title, 'Browser Fixture Ω😀');
    const firstID = tabs.tabs[0].id;
    const click = await browser.call('browser_click', { selector: '#click' });
    assert.deepEqual(click, { success: true, selector: '#click', action: 'click', profile: 'default', pacingDelayMs: 0 });
    await pages.until(events => events.some(event => event.kind === 'click'));
    const double = await browser.call('browser_click', { selector: '#double', double: true });
    assert.equal(double.action, 'double-click');
    await pages.until(events => events.some(event => event.kind === 'double'));
    const typed = await browser.call('browser_type', { selector: '#field', text: 'A😀B' });
    assert.deepEqual(typed, { success: true, selector: '#field', textLength: 4, profile: 'default', pacingDelayMs: 0 });
    await pages.until(events => events.some(event => event.kind === 'input' && event.value === 'A😀B'));
    const empty = await browser.call('browser_type', { selector: '#field', text: '' });
    assert.equal(empty.textLength, 0);
    await pages.until(events => events.some(event => event.kind === 'input' && event.value === ''));
    const file = path.join(browser.workspace, 'note.txt');
    await fs.writeFile(file, 'fixture bytes');
    const modified = new Date('2020-01-02T03:04:05.000Z');
    await fs.utimes(file, modified, modified);
    const upload = await browser.call('browser_set_input_files', { selector: '#upload', files: [file] });
    assert.deepEqual(upload, { success: true, selector: '#upload', fileCount: 1, profile: 'default', pacingDelayMs: 0 });
    await pages.until(events => events.some(event => event.kind === 'upload'));
    const uploaded = pages.events.find(event => event.kind === 'upload').files;
    assert.deepEqual(uploaded, [{ name: 'note.txt', type: 'text/plain', size: 13, lastModified: modified.getTime(), text: 'fixture bytes' }]);
    const snapshot = await browser.call('browser_snapshot');
    assert.equal(snapshot.layoutMode, 'hybrid-v1');
    assert.equal(snapshot.title, 'Browser Fixture Ω😀');
    for (const key of ['pageSummary', 'regions', 'elements', 'textBlocks', 'visualHints']) assert.deepEqual(snapshot[key], snapshot.layout[key]);
    assert.ok(snapshot.elements.some(element => JSON.stringify(element).includes('Commit')), 'handwritten visible control expectation');
    assert.equal(snapshot.elements.some(element => JSON.stringify(element).includes('Below viewport')), false);
    const image = await browser.call('browser_screenshot', { selector: '#tile', redactPii: false });
    const png = decodePNG(image.image);
    assert.equal(png.width, 120); assert.equal(png.height, 80);
    assert.deepEqual(png.pixel(60, 40), [220, 20, 60]);
    assert.equal(image.privacy.applied, false);
    const warm = await browser.call('browser_navigate', { url: pages.origin + '/login' });
    assert.equal(warm.pageId, firstID);
    const auth = await browser.call('browser_auth_check');
    assert.equal(auth.requiresHumanAction, true);
    assert.equal(auth.auth.requiresHumanLogin, true);
    await browser.call('browser_navigate', { url: pages.origin + '/captcha', newTab: true });
    const challenge = await browser.call('browser_challenge_check');
    assert.equal(challenge.requiresHumanAction, true);
    const afterTabs = await browser.call('browser_list_tabs');
    assert.deepEqual(afterTabs.tabs.map(tab => tab.id), [firstID, firstID + 1]);
    assert.deepEqual(await browser.call('browser_close'), { success: true, profile: 'default' });
    assert.deepEqual(await browser.call('browser_list_tabs'), { tabs: [], profile: 'default' });
    await browser.channel.close();
    observations[implementation] = { click, double, typed, empty, upload, uploaded, imageGeometry: [png.width, png.height], authRequired: auth.requiresHumanAction, challengeRequired: challenge.requiresHumanAction };
  }
  assert.deepEqual(observations.native, observations.legacy, 'independent assertions plus differential public contract');
  return observations;
}
