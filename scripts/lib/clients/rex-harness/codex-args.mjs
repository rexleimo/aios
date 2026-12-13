import path from 'node:path';
import { parseArgs } from 'node:util';

// 只看 CLI 的选项与子命令。保留传给 Codex 的原始参数，不解释开发需求。
export function codexArguments(args) {
  return parseArgs({ args, strict: false, allowPositionals: true, tokens: true, options: {
    cd: { type: 'string', short: 'C' }, config: { type: 'string', short: 'c', multiple: true },
    model: { type: 'string', short: 'm' }, profile: { type: 'string', short: 'p' },
    sandbox: { type: 'string', short: 's' }, 'ask-for-approval': { type: 'string', short: 'a' },
    enable: { type: 'string' }, disable: { type: 'string' }, 'add-dir': { type: 'string' },
    image: { type: 'string', short: 'i' }, 'output-last-message': { type: 'string', short: 'o' },
    'output-schema': { type: 'string' }, color: { type: 'string' }, env: { type: 'string' },
    remote: { type: 'string' }, 'remote-auth-token-env': { type: 'string' }, 'local-provider': { type: 'string' },
  } });
}

// 只接收新 exec 的输入。子命令与交互会话不能用某个位置参数代替多轮需求。
export function codexExecRequest(args, readInput) {
  const { positionals, values } = codexArguments(args);
  if (codexExecIndex(args) < 0 || positionals.length > 2 || values.help || values.h || values.version) return;
  const value = positionals[1];
  if (value === '-' || value === undefined) return readInput?.();
  if (!['resume', 'fork', 'review', 'help'].includes(value)) return value;
}

export function codexExecIndex(args) {
  const { tokens } = codexArguments(args);
  const first = tokens.find(t => t.kind === 'positional' || t.kind === 'option-terminator');
  return first?.kind === 'positional' && ['exec', 'e'].includes(first.value) ? first.index : -1;
}

export function codexExecRoot(cwd, args) {
  const { values } = codexArguments(args);
  return typeof values.cd === 'string' ? path.resolve(cwd, values.cd) : cwd;
}
