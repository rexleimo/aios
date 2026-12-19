import { runWasm } from './wasm.mjs';

let request = '';
process.stdin.setEncoding('utf8');
for await (const chunk of process.stdin) request += chunk;
try {
  const { module, input, permissions } = JSON.parse(request);
  const result = await runWasm(Buffer.from(module, 'base64'), input, permissions);
  process.stdout.write(JSON.stringify(result));
} catch (error) {
  const reason = error.message.startsWith('plugin-') ? error.message : 'plugin-execution-failed';
  process.stdout.write(JSON.stringify({ error: reason }));
}
