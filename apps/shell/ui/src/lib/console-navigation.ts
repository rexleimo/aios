import { t } from '../i18n/t.mjs';
// Route ownership for the current Console. Server routes and browser history share this table.
export const CONSOLE_VIEWS = {
  home: { href: '/', label: t("开始"), title: t("任务工作台"), labelKey: 'nav.home', titleKey: 'nav.home.title' },
  tools: { href: '/tools', label: t("Agent 客户端"), title: t("Agent 客户端"), labelKey: 'nav.tools', titleKey: 'nav.tools.title' },
  routing: { href: '/routing', label: t("模型路由"), title: t("模型路由"), labelKey: 'nav.routing', titleKey: 'nav.routing.title' },
  // 兼容旧书签；策略从模型路由内部导航进入，不新增侧栏目的地。
  routingConfig: { href: '/routing/config', label: t("模型分配"), title: t("模型分配"), labelKey: 'nav.routingConfig', titleKey: 'nav.routingConfig.title' },
  mcp: { href: '/mcp', label: t("资源库"), title: t("资源库"), labelKey: 'nav.mcp', titleKey: 'nav.mcp.title' },
  memory: { href: '/memory', label: t("记忆"), title: t("项目记忆"), labelKey: 'nav.memory', titleKey: 'nav.memory.title' },
  activity: { href: '/activity', label: t("活动记录"), title: t("活动记录"), labelKey: 'nav.activity', titleKey: 'nav.activity.title' },
  settings: { href: '/settings', label: t("设置"), title: t("应用设置"), labelKey: 'nav.settings', titleKey: 'nav.settings.title' },
} as const;
export type ViewId = keyof typeof CONSOLE_VIEWS;
/** 导航 id：内置 ViewId 或插件贡献的 `plugin:<id>`。用于跨视图传递，不做 CONSOLE_VIEWS 索引。 */
export type NavId = string;
export const PRIMARY_VIEWS = (Object.keys(CONSOLE_VIEWS) as ViewId[])
  .filter(id => id !== 'settings' && id !== 'routingConfig')
  .map(id => ({ id, ...CONSOLE_VIEWS[id] }));

// Old bookmarks enter the corresponding new view; the retired interface is never rendered.
export const LEGACY_ROUTES: Readonly<Record<string, string>> = {
  '/prototype': '/',
  '/overview': '/',
  '/sessions': '/activity',
  '/usage': '/activity',
  '/matrix': '/tools',
};

export function viewForPath(pathname: string): ViewId | undefined {
  return (Object.keys(CONSOLE_VIEWS) as ViewId[]).find(id => CONSOLE_VIEWS[id].href === pathname);
}

export type ConsoleSubView = {
  sub: string;
  href: string;
  label: string;
  title: string;
};

/**
 * Every path below is a real Console destination.  This table is shared by
 * the server route entries, the client history handler, and the command
 * palette so a deep link never needs a second interpretation.
 */
export const CONSOLE_SUBVIEWS = {
  home: [{ sub: 'overview', href: '/', label: t('开始'), title: t('任务工作台') }],
  tools: [{ sub: 'list', href: '/tools', label: t('客户端列表'), title: t('Agent 客户端') }],
  routing: [
    { sub: 'overview', href: '/routing', label: t('总览'), title: t('模型路由') },
    { sub: 'providers', href: '/routing/providers', label: t('供应商与模型'), title: t('供应商与模型') },
    { sub: 'config', href: '/routing/config', label: t('分配'), title: t('模型分配') },
    { sub: 'requests', href: '/routing/requests', label: t('请求记录'), title: t('请求记录') },
  ],
  mcp: [
    { sub: 'mcp', href: '/mcp', label: 'MCP', title: t('MCP 服务') },
    { sub: 'skills', href: '/mcp/skills', label: 'Skills', title: t('Skills') },
    { sub: 'subagents', href: '/mcp/subagents', label: 'Subagents', title: t('Subagents') },
  ],
  memory: [
    { sub: 'list', href: '/memory', label: t('列表'), title: t('项目记忆') },
    { sub: 'storage', href: '/memory/storage', label: t('存储与预算'), title: t('存储与预算') },
  ],
  activity: [{ sub: 'overview', href: '/activity', label: t('记录'), title: t('活动记录') }],
  settings: [
    { sub: 'general', href: '/settings', label: t('通用'), title: t('应用设置') },
    { sub: 'diagnostics', href: '/settings/diagnostics', label: t('诊断'), title: t('诊断') },
    { sub: 'about', href: '/settings/about', label: t('关于'), title: t('关于') },
  ],
} as const satisfies Record<string, readonly ConsoleSubView[]>;

export type ConsoleRoute = { view: ViewId | NavId; sub: string };
export type ConsoleRouteResult = ConsoleRoute | { redirect: string };

const SUBVIEW_BY_PATH = Object.values(CONSOLE_SUBVIEWS).flat().reduce((routes, route) => {
  routes.set(route.href, route);
  return routes;
}, new Map<string, ConsoleSubView>());

function queryString(search: string | URLSearchParams | undefined): URLSearchParams {
  if (search instanceof URLSearchParams) return new URLSearchParams(search);
  return new URLSearchParams(search?.startsWith('?') ? search.slice(1) : search ?? '');
}

function withWorkspace(pathname: string, search: string | URLSearchParams | undefined): string {
  const params = queryString(search);
  const ws = params.get('ws');
  return ws ? `${pathname}?ws=${encodeURIComponent(ws)}` : pathname;
}

/** Resolve a pathname exactly; legacy section queries are redirects, not views. */
export function resolveConsoleRoute(pathname: string, search?: string | URLSearchParams): ConsoleRouteResult | null {
  const params = queryString(search);
  if (pathname === '/routing') {
    const legacy = params.get('section');
    if (legacy === 'providers') return { redirect: withWorkspace('/routing/providers', search) };
    if (legacy === 'requests') return { redirect: withWorkspace('/routing/requests', search) };
    if (legacy === 'policy') return { redirect: withWorkspace('/routing/config', search) };
  }

  const exact = SUBVIEW_BY_PATH.get(pathname);
  if (exact) {
    const view = pathname === '/routing/config' ? 'routingConfig' : viewForPath(pathname) ?? Object.keys(CONSOLE_SUBVIEWS).find((id) => CONSOLE_SUBVIEWS[id as keyof typeof CONSOLE_SUBVIEWS].some((item) => item.href === pathname));
    return view ? { view, sub: exact.sub } : null;
  }

  const toolsMatch = pathname.match(/^\/tools\/([^/]+)$/u);
  if (toolsMatch) return { view: 'tools', sub: decodeURIComponent(toolsMatch[1]) };
  return null;
}

export function consoleSubHref(view: string, sub?: string): string {
  if (view === 'tools' && sub && sub !== 'list') return `/tools/${encodeURIComponent(sub)}`;
  if (view === 'routingConfig' || sub === 'policy' || sub === 'config') return '/routing/config';
  const routes = CONSOLE_SUBVIEWS[view as keyof typeof CONSOLE_SUBVIEWS];
  return routes?.find((route) => route.sub === sub)?.href ?? routes?.[0]?.href ?? CONSOLE_VIEWS.home.href;
}

export function legacyDestination(pathname: string): string | undefined {
  return Object.hasOwn(LEGACY_ROUTES, pathname) ? LEGACY_ROUTES[pathname] : undefined;
}
