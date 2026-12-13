import { codexRuntimeEnv } from '../../rex-harness/codex-run.mjs';
import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import { getCommandSpawnSpec } from '../../../foundation/platform/process.mjs';

// 只读 Codex 客户端的实际投影。没有 thread/start、授权写入或 MCP 工具调用。
export function inspectCodexClient(cwd, env = process.env, others = [], timeoutMs = 12000) {
  env = codexRuntimeEnv(env);
  const args = ['app-server', '--listen', 'stdio://'];
  // 只探测交付服务。避免为了打印诊断启动浏览器、图谱或其他用户服务。
  for (const name of others) {
    if (name && !name.includes('.') && !name.includes('=')) args.push('-c', 'mcp_servers.' + name + '.enabled=false');
  }
  const spec = getCommandSpawnSpec('codex', args, { env });
  return new Promise(resolve => {
    const client = spawn(spec.command, spec.args, {
      cwd, env, shell: spec.shell, windowsHide: true, stdio: ['pipe', 'pipe', 'ignore'],
    });
    const state = { review: 'unknown', hooks: null };
    let done = false;
    function finish(problem) {
      if (done) return;
      done = true;
      clearTimeout(timer);
      client.stdin.end();
      const kill = setTimeout(() => { if (client.exitCode === null) client.kill(); }, 500);
      kill.unref();
      resolve({ ...state, problem });
    }
    const timer = setTimeout(() => finish('timeout'), timeoutMs);
    const send = message => client.stdin.write(JSON.stringify(message) + '\n');
    const list = cursor => send({ id: 3, method: 'mcpServerStatus/list', params: { detail: 'toolsAndAuthOnly', cursor } });
    client.on('error', () => finish('codex-unavailable'));
    client.stdin.on('error', () => finish('connection-failed'));
    client.on('close', () => finish('disconnected'));
    let pages = 0;
    createInterface({ input: client.stdout }).on('line', line => {
      if (done) return;
      let frame;
      try { frame = JSON.parse(line); } catch { return; }
      if (frame.method || frame.id == null) return;
      const { id, result } = frame;
      if (!result || frame.error) return finish('unsupported-client');
      if (id === 1) {
        send({ method: 'initialized' });
        send({ id: 2, method: 'hooks/list', params: { cwds: [cwd] } });
        list(null);
      } else if (id === 2) {
        const item = result.data?.[0];
        if (!Array.isArray(item?.hooks) || item.errors?.length) return finish('invalid-hooks');
        state.hooks = item.hooks;
      } else if (id === 3) {
        if (!Array.isArray(result.data)) return finish('invalid-mcp-status');
        const server = result.data.find(row => row.name === 'aios-workflow');
        if (!server && result.nextCursor && ++pages < 20) return list(result.nextCursor);
        state.review = server?.tools?.aios_delivery ? 'available' : 'unavailable';
      }
      if (state.hooks && state.review !== 'unknown') finish('');
    });
    send({ id: 1, method: 'initialize', params: {
      clientInfo: { name: 'aios-doctor', version: '1.0.0' }, capabilities: { experimentalApi: true },
    } });
  });
}
