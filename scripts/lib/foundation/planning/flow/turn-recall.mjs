import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';
import { parseMemoryDeclaration } from '../../../memory/memo/flow/declaration.mjs';

export const shouldCollectTurnRecall = (decision = null) => call('recall.should', decision);
export const buildRecallQueries = (query) => call('recall.queries', query);
export async function queryCcrgGraph(rootDir, { query = '', queryCcrg = null } = {}) {
  if (typeof queryCcrg === 'function') return queryCcrg({ rootDir, query });
  return call('recall.graph', { rootDir, query }, { rootDir });
}
export function inferUsefulRecallEventIds({ results = [], response = '' } = {}) {
  const decl = parseMemoryDeclaration(response);
  if (!decl.found || decl.useful.length === 0) return [];
  const recalled = new Set((Array.isArray(results) ? results : [])
    .filter((hit) => String(hit?.source || hit?.kind || '') === 'memory' && String(hit?.eventId || '').startsWith('memo:'))
    .map((hit) => String(hit.eventId)));
  return [...new Set(decl.useful.map(String))].filter((id) => recalled.has(id));
}
export async function collectTurnRecallResult({ queryCcrg = null, ...input } = {}) {
  const custom = typeof queryCcrg === 'function';
  const result = call('recall.collect', { ...input, deferGraph: custom }, { rootDir: input.rootDir });
  if (!custom || !Object.hasOwn(result, 'block')) return result;
  let ccrg;
  try { ccrg = await queryCcrgGraph(input.rootDir, { query: String(input.message || '').replace(/\s+/gu, ' ').trim(), queryCcrg }); }
  catch (error) { ccrg = { status: 'skipped', reason: String(error?.message || error), hits: [] }; }
  return call('recall.complete', { ...input, result, ccrg }, { rootDir: input.rootDir });
}
export async function collectTurnRecall(input = {}) { return (await collectTurnRecallResult(input)).block; }
