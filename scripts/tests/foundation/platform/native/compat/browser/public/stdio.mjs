import assert from 'node:assert/strict';
import { peer } from '../fixtures/browser.mjs';

export async function assertStdioContract(context) {
  for (const implementation of ['legacy', 'native']) {
    const browser = await peer(context, implementation, {});
    const { channel } = browser;
    assert.deepEqual(await channel.request('ping', 'ping'), { jsonrpc: '2.0', id: 'ping', result: {} });
    assert.deepEqual(await channel.request('unknown', 'fixture/unknown'), { jsonrpc: '2.0', id: 'unknown', error: { code: -32601, message: 'Method not found' } });
    const start = channel.frames.length;
    channel.raw('not-json\n{"jsonrpc":"2.0","method":3}\n');
    channel.raw('{"jsonrpc":"2.0","id":"fragment",');
    channel.raw('"method":"ping"}\r\n');
    const barrier = await channel.request('after-invalid', 'ping');
    assert.deepEqual(barrier.result, {});
    assert.deepEqual(channel.frames.slice(start).map(frame => frame.id), ['fragment', 'after-invalid']);
    const big = 'x'.repeat(70000);
    const large = await channel.request('large', 'tools/call', { name: 'fixture-unknown', arguments: { ignored: big } });
    assert.equal(large.result.isError, true);
    assert.equal(JSON.parse(large.result.content[0].text).error, 'Unknown tool: fixture-unknown');
    for (const [name, args, expected] of [
      ['browser_navigate', {}, 'browser_navigate requires url'],
      ['browser_click', {}, 'browser_click requires selector'],
      ['browser_type', { selector: '#field' }, 'browser_type requires text'],
      ['browser_type', { selector: '#field', text: '' }, 'No active page'],
      ['browser_set_input_files', { selector: '#upload', files: [] }, 'browser_set_input_files requires a non-empty files array'],
    ]) assert.equal(await browser.error(name, args), expected);
    channel.raw('{"jsonrpc":"2.0","id":"unterminated","method":"tools/call","params":{"name":"browser_launch"}}');
    await channel.close();
    assert.equal(channel.frames.some(frame => frame.id === 'unterminated'), false, 'EOF tail never executed');
  }
}
