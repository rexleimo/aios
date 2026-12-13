import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';

export const server = fileURLToPath(new URL('../../../aios-mcp-server.mjs', import.meta.url));
export async function client(t, init = true, managed = false, args = []) {
  const cwd = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-delivery-'));
  const write = (file, content) => fs.writeFileSync(path.join(cwd, file), content);
  execFileSync('git', ['init', '-q'], { cwd });
  if (init) write('AGENTS.md', '<!-- AIOS: .aios/context-db/index.json -->\n');
  write('old.mjs', 'const local = true;\n');
  write('draft.txt', 'UNRELATED\n');
  const guard = managed && (await import('../../../lib/clients/rex-harness/codex-run.mjs')).beginCodexDelivery(cwd, args);
  const env = managed ? { ...process.env, AIOS_CODEX_DELIVERY_RUN: guard.runId } : process.env;
  let connection = await connect(cwd, env);
  t.after(async () => {
    await connection.close();
    fs.rmSync(cwd, { recursive: true, force: true, maxRetries: 4 });
  });
  const reconnect = async () => {
    await connection.close();
    connection = await connect(cwd, env);
    return connection.invoke;
  };
  return { ...connection, reconnect, cwd, write, guard };
}

async function connect(cwd, env) {
  const child = spawn(process.execPath, [server, '--workflow-only'], { cwd, env, windowsHide: true });
  const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
  const close = async () => {
    child.stdin.end();
    if (child.exitCode == null) await new Promise(resolve => child.once('exit', resolve));
  };
  let id = 0;
  const send = async (method, params) => {
    child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id: ++id, method, params }) + '\n');
    const message = JSON.parse((await lines.next()).value);
    assert.equal(message.id, id);
    return message;
  };
  const discovery = await send('server/discover', {});
  assert.equal(discovery.error?.code, -32601);
  await send('initialize', {});
  const invoke = async (args) => {
    const { result, error } = await send('tools/call', { name: 'aios_delivery', arguments: args });
    if (error || result.isError) throw new Error(error?.message || result.content[0].text);
    return JSON.parse(result.content[0].text);
  };
  return { send, invoke, close };
}
