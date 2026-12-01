import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

// The host owns request/locale/process presence; Go owns the fixed HTTP policy.
export function createMemoryHTTPProjection(client, { confirmationDetail = () => '', root = () => process.env.AIOS_PROJECT_ROOT ?? path.resolve(process.cwd(), '..', '..', '..') } = {}) {
  // Only an absent legacy entry needs host process evidence. Go validates action
  // and argv before invoking this callback; never manufacture Node loader text.
  const absentProcess = (selected, args) => new Promise(resolve => {
    const child = spawn(process.execPath, [path.join(selected, 'scripts', 'aios.mjs'), 'memo', ...args], {
      cwd: selected, env: { ...process.env, AIOS_PROJECT_ROOT: selected }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'],
    });
    let out = '', error = '';
    child.stdout.setEncoding('utf8'); child.stderr.setEncoding('utf8');
    child.stdout.on('data', chunk => { out += chunk; }); child.stderr.on('data', chunk => { error += chunk; });
    child.on('error', cause => resolve({ ok: false, out, error: cause.message }));
    child.on('close', code => resolve({ ok: code === 0, out, error }));
  });
  const response = value => new Response(value.body, { status: value.status, headers: {
    'content-type': 'application/json; charset=utf-8', ...(value.cacheControl ? { 'cache-control': 'no-store' } : {}),
  } });
  return Object.freeze({
    async GET(request) {
      const selected = root();
      return response(await client.call('memo.v1:http.get', [{ root: selected,
        available: fs.existsSync(path.join(selected, 'scripts', 'aios.mjs')),
        query: request.nextUrl.searchParams.get('q') ?? '', limit: request.nextUrl.searchParams.get('limit') ?? 10,
      }]));
    },
    async POST(request) {
      const selected = root();
      return response(await client.call('memo.v1:http.post', [{ root: selected, body: await request.text(), confirmationDetail: confirmationDetail(), absentProcess: args => absentProcess(selected, args) }]));
    },
  });
}
