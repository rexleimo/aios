import fs from 'node:fs';
import path from 'node:path';
import { syncCodexHomeConfig } from '../../clients/native/distribution/emitters/codex-config.mjs';

const guidance = 'Codex Git edits: before finishing, call `aios_delivery` with action `review`, assess the frozen diff against standards and the request, then `submit` the findings and verification. Report any blocked delivery.';
export const stop = {
  type: 'mcp_tool', server: 'aios-workflow', tool: 'aios_delivery',
  input: { action: 'stop', stopHookActive: '${stop_hook_active}' },
};

// 只向初始化的 Codex 项目添加交付入口。不修改 Codex 的 Hook 信任记录。
export async function installCodexDelivery(workspaceRoot, rootDir, options = {}) {
  const result = await syncCodexHomeConfig({ ...options, rootDir, workflowOnly: true });
  if (['skipped', 'external'].includes(result.status)) {
    return { status: result.status };
  }
  const project = fs.realpathSync.native(workspaceRoot);
  const file = path.join(project, 'AGENTS.md');
  const dir = path.join(project, '.codex');
  const target = path.join(dir, 'hooks.json');
  for (const p of [file, dir, target]) {
    if (fs.lstatSync(p, { throwIfNoEntry: false })?.isSymbolicLink()) throw new Error('Refusing linked delivery config: ' + p);
  }
  const content = fs.readFileSync(file, 'utf8');
  const config = fs.existsSync(target) ? JSON.parse(fs.readFileSync(target, 'utf8')) : {};
  const hooks = config.hooks ??= {};
  const groups = hooks.Stop ??= [];
  if (!groups.some(group => group.hooks?.some(h => h.server === stop.server && h.tool === stop.tool))) {
    groups.push({ hooks: [stop] });
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(target, JSON.stringify(config, null, 2) + '\n');
  }
  if (!content.includes(guidance)) fs.appendFileSync(file, '\n' + guidance + '\n');
  return result;
}
