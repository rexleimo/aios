import { notFound } from 'next/navigation';
import { ConsoleWorkspace } from '../../../../components/console/console-workspace';
import { collectForRequest } from '../../../../lib/console-facts-request.mjs';
import { resolveConsoleRoute } from '../../../../lib/console-navigation';

export const runtime = 'nodejs';
export const dynamic = 'force-dynamic';

export default async function ConsoleSubPage({
  params,
  searchParams,
}: {
  params: Promise<{ section: string; sub: string }>;
  searchParams: Promise<{ ws?: string }>;
}) {
  const [{ section, sub }, { ws }] = await Promise.all([params, searchParams]);
  const route = resolveConsoleRoute(`/${section}/${sub}`, ws ? `?ws=${encodeURIComponent(ws)}` : '');
  if (!route || 'redirect' in route) notFound();
  const { facts, selection } = await collectForRequest({ ws });
  if (route.view === 'tools' && !facts.clients.some((client) => client.clientId === route.sub)) notFound();
  return <ConsoleWorkspace initialView={route.view} initialSub={route.sub} facts={facts} selection={selection} />;
}
