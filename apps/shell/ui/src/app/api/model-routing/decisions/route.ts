// 实时路由图数据端点：读网关决策日志（JSONL），返回计数器 + client→model 边 + 最近决策。
// Go 网关写入，空日志 = 合法空状态（exists:false）。
import type { NextRequest } from 'next/server';

import {
  decisionLogPath,
  defaultStateDir,
  filterDecisions,
  parseLimit,
  createDecisionReader,
  summarizeDecisions,
  summarizeUsage,
} from '../../../../lib/config/routing-decisions.mjs';

export const runtime = 'nodejs';
export const dynamic = 'force-dynamic';
const readDecisions = createDecisionReader();

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json; charset=utf-8' } });
}

export async function GET(request: NextRequest): Promise<Response> {
  const params = new URL(request.url).searchParams;
  const limit = parseLimit(params.get('limit'));
  const filePath = decisionLogPath(defaultStateDir());
  let exists: boolean;
  let entries: Record<string, unknown>[];
  try {
    ({ exists, entries } = readDecisions(filePath));
  } catch (error) {
    return json(423, { error: 'decisions-unreadable', detail: error instanceof Error ? error.message : String(error) });
  }
  const providers = [...new Set(entries.map(row => row.providerId).filter(id => typeof id === 'string' && id))].sort();
  const selected = filterDecisions(entries, params.get('period'), params.get('provider'));
  const summary = summarizeDecisions(selected);
  return json(200, {
    exists,
    providers,
    usage: summarizeUsage(selected),
    path: filePath,
    counters: { requests: summary.requests, errors: summary.errors, autoRouted: summary.autoRouted },
    byModel: summary.byModel,
    byClient: summary.byClient,
    edges: summary.edges,
    recent: selected.slice(-limit).reverse(),
  });
}
