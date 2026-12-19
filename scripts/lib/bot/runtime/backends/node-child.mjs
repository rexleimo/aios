// Single-use child. The parent validates all effects independently of this adapter.
let text = '';
process.stdin.setEncoding('utf8');
for await (const part of process.stdin) text += part;
const { id, params } = JSON.parse(text);
const send = payload => process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id, ...payload }) + '\n');
try {
  const guest = await import('data:text/javascript;base64,' + params.module);
  let inbox = '';
  const host = Object.freeze({
    notify(message) {
      if (!params.permissions.includes('inbox.write')) throw new Error('plugin-permission-denied');
      if (typeof message !== 'string' || Buffer.byteLength(message) > 1024) throw new Error('plugin-inbox-limit');
      inbox = message;
    },
  });
  const output = await guest.default(params.input, host);
  if (typeof output !== 'string' || Buffer.byteLength(output) > 65536) throw new Error('plugin-output-limit');
  send({ result: { output, inbox } });
} catch (error) {
  const reason = ['plugin-permission-denied', 'plugin-output-limit', 'plugin-inbox-limit'].includes(error?.message)
    ? error.message : 'plugin-execution-failed';
  send({ error: { code: -32000, message: reason } });
}
