import assert from 'node:assert/strict';
import { peer } from '../fixtures/browser.mjs';
import { openPages } from '../fixtures/pages.mjs';
import { ownChrome } from '../fixtures/chrome.mjs';
import { openRelay } from '../fixtures/relay.mjs';
import { httpPeer } from '../http/protocol.mjs';

// BR-STD-008 / BR-HTTP-012/013: real action observation, not a toy handler substitute.
export async function assertActionContinuesAfterCancel(context) {
  for (const implementation of ['legacy', 'native']) for (const transport of ['stdio', 'http']) {
    const pages = context.owned.own(await openPages());
    const chrome = await ownChrome(context);
    const relay = await openRelay(context, chrome.endpoint);
    const profiles = { default: { name: 'default', cdpUrl: relay.url, requireCdp: true } };
    const http = transport === 'http' ? await httpPeer(context, implementation, profiles) : null;
    const browser = http?.browser ?? await peer(context, implementation, profiles);
    await browser.call('browser_launch', { url: pages.origin + '/page', headless: true });
    await browser.call('browser_click', { selector: '#arm' });
    await pages.waitForBarrier();
    const after = relay.requests.length;
    const action = { jsonrpc: '2.0', id: 'held-action', method: 'tools/call', params: {
      name: 'browser_click', arguments: { selector: '#click' },
    } };
    const response = http ? await http.request('POST', JSON.stringify(action), { 'mcp-session-id': http.session }) : null;
    if (!http) browser.channel.send(action);
    // Only a barrier: do not assert implementation call counts. Observe actual target selector/quad processing.
    await relay.next(frame => ['DOM.getContentQuads', 'DOM.getBoxModel'].includes(frame.method)
      || (frame.method === 'Runtime.callFunctionOn' && JSON.stringify(frame.params).includes('#click')), after);
    const cancel = { jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: 'held-action' } };
    if (http) {
      const notification = await http.request('POST', JSON.stringify(cancel), { 'mcp-session-id': http.session });
      assert.equal(notification.status, 202); await notification.arrayBuffer();
    } else {
      browser.channel.send(cancel);
      await browser.channel.request('cancel-barrier', 'ping');
    }
    pages.release();
    await pages.until(events => events.filter(event => event.kind === 'click').length === 1);
    await browser.call('browser_snapshot');
    await browser.call('browser_close');
    await chrome.assertAlive();
    assert.equal(relay.requests.some(frame => frame.method === 'Browser.close'), false, 'product never owns borrowed browser kill');
    if (http) {
      const reader = response.body.getReader();
      const read = reader.read();
      const outcome = await Promise.race([read.then(row => ({ response: row })),
        new Promise(resolve => setTimeout(() => resolve({ noReplyWithinObservation: true }), 200))]);
      assert.deepEqual(outcome, { noReplyWithinObservation: true }, 'cancelled HTTP request emitted no frame');
      await reader.cancel();
      await read.catch(() => {});
    } else {
      await browser.channel.close();
      assert.equal(browser.channel.frames.some(frame => frame.id === 'held-action'), false, 'no cancelled reply even through handler drain/EOF');
    }
  }
}
