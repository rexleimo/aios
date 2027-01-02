'use client';

import { BotProvider } from './flows/home/bot/provider';
import { BotActivity, BotRail, BotTitle } from './flows/home/bot/rail';
import { Conversation } from './flows/home/bot/conversation';
import { Dialogs } from './flows/home/bot/dialogs';
import { useEffect, useLayoutEffect, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  BookOpen,
  Box,
  ChevronDown,
  Clock,
  Folder,
  Home,
  Moon,
  Plug,
  Route,
  Settings2,
  ShieldCheck,
  Sparkles,
  Sun,
  Terminal,
} from 'lucide-react';
import { LocaleProvider as WildLocaleProvider, Theme as WildTheme, type ColorScheme } from 'wild-ui';
import { CONSOLE_VIEWS, CONSOLE_SUBVIEWS, PRIMARY_VIEWS, consoleSubHref, resolveConsoleRoute, viewForPath } from '../../lib/console-navigation';
import { useLocale, useT } from '../../i18n/provider';
import { LocaleSwitcher } from '../../i18n/switcher';
import type { ConsoleFacts } from '../../lib/console-facts';
import { HomeWorkspace, ToolsWorkspace } from './home-workspace';
import { MemoryWorkspace } from './memory-workspace';
import { ResourcesWorkspace } from './resources-workspace';
import { Button, Heading, Panel, Select } from './console-ui';
import { GatewayWorkspace } from './gateway-workspace';
import { PluginPanelView, type PluginPanelItem } from './plugin-panel-view';
import { RecoveryNotice } from './recovery-notice';
import { CommandPalette } from './flows/home/command-palette';
import { SectionDetails, SectionHeader, SubNav } from '../ui/section-shell';

const AIOS_PRO_URL = 'https://aios-pro.rexai.top';

const ICONS: Record<string, typeof Home> = { home: Home, tools: Terminal, routing: Route, routingConfig: Route, mcp: Plug, memory: BookOpen, activity: Activity, settings: Settings2 };
const BASE_NAV = PRIMARY_VIEWS.map(item => ({ ...item, icon: ICONS[item.id] as typeof Home }));

/** 主导航 = 内置视图 + 插件声明式贡献的 panel。插件 id 带 `plugin:` 前缀，不与内置冲突。 */
function buildNav(pluginViews: PluginPanelItem[]) {
  const extra = (pluginViews || []).map((item) => ({
    id: item.id,
    href: item.href,
    label: item.label,
    title: item.title,
    icon: Plug as typeof Home,
  }));
  return [...BASE_NAV, ...extra];
}

/** 采集时间怎么念：刚刚 / N 秒前 / N 分钟前——数据新鲜度是一条事实，不是装饰。 */
function ageLabel(iso: string, now: number, t: (key: string, values?: Record<string, unknown>) => string): string {
  const seconds = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000));
  if (seconds < 5) return t('shell.ageJustNow');
  if (seconds < 60) return t('shell.ageSeconds', { seconds });
  return t('shell.ageMinutes', { minutes: Math.round(seconds / 60) });
}

function CollectionAge({ generatedAt }: { generatedAt: string }) {
  const t = useT();
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    const update = () => setNow(Date.now());
    update();
    const timer = window.setInterval(update, 1000);
    return () => window.clearInterval(timer);
  }, []);
  // Use the supplied timestamp until hydration completes; relative age depends on the live clock.
  return <>{now === null ? generatedAt : ageLabel(generatedAt, now, t)}</>;
}

function withWorkspace(pathname: string, fallbackWs = ''): string {
  const ws = typeof window === 'undefined' ? fallbackWs : new URLSearchParams(window.location.search).get('ws') || fallbackWs;
  return ws ? `${pathname}?ws=${encodeURIComponent(ws)}` : pathname;
}

/** 服务端解析「选了哪个工作区」的结果，递下来给界面说实情（界面自己不算路径）。 */
export interface WorkspaceSelection {
  requested: string;
  ok: boolean;
  reason?: string;
  detail?: string;
}

export function ConsoleWorkspace({
  initialView,
  initialSub,
  facts,
  selection = { requested: '', ok: true },
}: {
  initialView: string;
  initialSub?: string;
  facts: ConsoleFacts;
  selection?: WorkspaceSelection;
}) {
  const t = useT();
  const { locale } = useLocale();
  const wildLocale = locale === 'zh-CN' ? 'zh-CN' : 'en-US';
  const [view, setView] = useState<string>(initialView);
  const [sub, setSub] = useState<string>(initialSub ?? 'overview');
  const pluginViews = facts.pluginViews ?? [];
  const nav = buildNav(pluginViews);
  const labelOf = (item: { id?: string; label: string; title: string; labelKey?: string; titleKey?: string }) => ({
    label: item.labelKey ? t(item.labelKey) : item.label,
    title: item.titleKey ? t(item.titleKey) : item.title,
  });
  const findView = (id: string) => nav.find((item) => item.id === id) ?? CONSOLE_VIEWS[id as keyof typeof CONSOLE_VIEWS] ?? nav[0];
  const findPaletteParent = (id: string) => nav.find((item) => item.id === id) ?? CONSOLE_VIEWS[id as keyof typeof CONSOLE_VIEWS] ?? nav[0];
  const paletteItems = [
    ...nav.map((item) => ({ ...item, ...labelOf(item) })),
    ...Object.entries(CONSOLE_SUBVIEWS).flatMap(([viewId, routes]) => routes
      .filter((route) => route.href !== nav.find((item) => item.id === viewId)?.href)
      .map((route) => ({
        id: `${viewId}:${route.sub}`,
        view: viewId,
        sub: route.sub,
        icon: ICONS[viewId] ?? Route,
        label: `${labelOf(findPaletteParent(viewId)).label} · ${route.label}`,
        title: route.title,
      }))),
  ];
  function navigate(next: string, nextSub?: string) {
    const params = new URLSearchParams();
    const ws = new URLSearchParams(window.location.search).get('ws');
    if (ws) params.set('ws', ws);
    const path = next === 'tools' && nextSub && nextSub !== 'list' ? `/tools/${encodeURIComponent(nextSub)}` : consoleSubHref(next, nextSub);
    const href = `${path}${params.size ? `?${params}` : ''}`;
    if (`${window.location.pathname}${window.location.search}` !== href) {
      window.history.pushState(null, '', href);
    }
    setView(next);
    const route = resolveConsoleRoute(path, params);
    setSub(nextSub ?? (route && !('redirect' in route) ? route.sub : 'overview'));
  }

  useEffect(() => {
    const onBackForward = () => {
      const route = resolveConsoleRoute(window.location.pathname, window.location.search);
      if (route && !('redirect' in route)) {
        setView(route.view);
        setSub(route.sub);
        return;
      }
      const found = buildNav(facts.pluginViews ?? []).find((item) => item.href === window.location.pathname);
      setView(found?.id ?? viewForPath(window.location.pathname) ?? 'home');
      setSub('overview');
    };
    window.addEventListener('popstate', onBackForward);
    return () => window.removeEventListener('popstate', onBackForward);
  }, []);
  const [theme, setTheme] = useState('light');
  // 首页改为路由总览后不再有「首页→某条记忆」的深链；target 保持稳定的空初值，
  // 记忆页用自己的内部选择。保留 useState 是为了引用稳定（避免每次渲染新对象触发其 effect）。
  const [memoryTarget] = useState({ id: '', nonce: 0 });
  // 当前选中的工作区以**服务端事实**为准（facts 就是按哪个根采集的），不是界面本地的一个选择状态：
  // 这样 URL、数据、下拉框三者不可能相互说不同的话。
  const activeProject = facts.projects.find((item) => item.current);
  const selectedWorkspaceKey = activeProject?.key || 'current';
  const projectName = activeProject?.name || facts.rootDir.split(/[\\/]/).filter(Boolean).at(-1) || facts.rootDir;
  function selectWorkspace(key: string) {
    if (!key || key === selectedWorkspaceKey) return;
    // 真实换 URL 并让服务端重采集——这是「选择能改数据」与「选择只是饰品」的分界。
    const url = new URL(window.location.href);
    url.searchParams.set('ws', key);
    window.location.href = url.toString();
  }
  // 面板懒挂载：没打开过的面板不进首屏 HTML，省掉一次采集与一串 DOM。
  const [mounted, setMounted] = useState(() => new Set<string>([initialView]));
  useEffect(() => {
    setMounted((previous) => (previous.has(view) ? previous : new Set([...previous, view])));
  }, [view]);
  const project = activeProject;
  useLayoutEffect(() => {
    const stored = window.localStorage.getItem('rex-theme');
    if (stored === 'light' || stored === 'dark') {
      setTheme(stored);
      document.documentElement.dataset.rexTheme = stored;
      document.documentElement.dataset.rwTheme = stored;
    }
  }, []);
  function changeTheme(value: string) {
    setTheme(value);
    window.localStorage.setItem('rex-theme', value);
    document.documentElement.dataset.rexTheme = value;
    document.documentElement.dataset.rwTheme = value;
  }
  const home = view === 'home';
  const deskKey = selection.ok ? selectedWorkspaceKey : 'invalid';
  const navView = view === 'routingConfig' ? 'routing' : view;
  const scheme: ColorScheme = theme === 'dark' ? 'dark' : 'light';
  return (
    <WildLocaleProvider locale={wildLocale}>
      <WildTheme data-aios-app-root lang={locale} scheme={scheme} wildness="wild" recipe="product" className="min-h-dvh" suppressHydrationWarning>
        <BotProvider key={facts.rootDir} workspace={deskKey} storageId={facts.rootDir}
          active={home} activity={view === 'activity'} navigate={navigate}>
        <div className="min-h-dvh bg-[var(--rw-canvas,var(--color-rex-bg))] font-rex-body text-[var(--rw-ink,var(--color-rex-text))]">
          <a
            href="#console-content"
            className="fixed top-2 left-2 z-[60] -translate-y-20 rounded-none border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-accent,#ffd43b)] px-4 py-2 font-bold text-[var(--rw-on-accent,#111111)] focus:translate-y-0"
          >
            {t('shell.skipToContent')}
          </a>
          <aside className={'fixed inset-y-0 left-0 z-20 flex w-[68px] flex-col overflow-y-auto border-r-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-sidebar,var(--color-rex-panel))] ' + (home ? 'max-md:hidden md:w-[222px]' : 'md:w-[212px]')}>
            <div className={'flex shrink-0 items-center gap-2.5 px-[18px] md:px-6 ' + (home ? 'h-[clamp(52px,8.6dvh,74px)]' : 'h-[74px]')}>
              <img src="/aios-mark.png" alt="AIOS" width={36} height={36}
                className="size-9 shrink-0 border-2 border-[var(--rw-strong,var(--color-rex-border))] shadow-[2px_2px_0_var(--rw-strong,var(--color-rex-border))]" />
              <span className="hidden md:block">
                <span className="block font-rex-display text-lg leading-5 font-black tracking-tight">AIOS</span>
                <span className="text-[10px] tracking-wide text-rex-text-muted">{t('shell.tagline')}</span>
              </span>
            </div>
            {home ? <BotRail /> : <div className="mx-3 hidden rounded-none border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-paper,var(--color-rex-bg))] px-3 py-2 md:block">
              <div className="flex items-center gap-2 text-xs font-bold">
                <Box size={14} className="shrink-0 text-rex-text" />
                <span className="truncate">{projectName}</span>
              </div>
            </div>}
            <nav aria-label={t('shell.navAria')} className={home ? 'px-3 [&>button]:cursor-pointer [&>button]:py-[clamp(3px,calc(1.5dvh-6px),6px)]' : 'mt-5 space-y-1 px-3'}>
              {nav.filter(item => !home || item.id !== 'home').map((item) => (
                  <button
                    key={item.id}
                    title={labelOf(item).label}
                    aria-label={labelOf(item).label}
                    onClick={() => navigate(item.id)}
                    aria-current={navView === item.id ? 'page' : undefined}
                    className={`flex w-full items-center gap-3 rounded-none border-2 px-3 py-2 text-[13px] transition-colors duration-150 motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-rex-cyan ${navView === item.id ? 'border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-selection,var(--color-rex-panel-strong))] font-bold text-[var(--rw-selection-ink,var(--color-rex-text))] shadow-[2px_2px_0_var(--rw-strong,var(--color-rex-border))]' : 'border-transparent text-rex-text-muted hover:border-[var(--rw-strong,var(--color-rex-border))] hover:bg-[var(--rw-paper,var(--color-rex-bg))] hover:text-rex-text'}`}
                  >
                    <item.icon
                      size={17}
                      strokeWidth={1.9}
                      className="shrink-0"
                    />
                    <span className="hidden md:inline">{labelOf(item).label}</span>
                    {item.id === 'mcp' && facts.issues.length > 0 && (
                      <span className="ml-auto hidden size-4 items-center justify-center border border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-accent,#ffd43b)] text-[10px] font-bold text-[var(--rw-on-accent,#111111)] md:flex">
                        {facts.issues.length}
                      </span>
                    )}
                  </button>
              ))}
            </nav>
            {!home && <><div className="mx-3 mt-auto mb-2.5 hidden rounded-none border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-paper,var(--color-rex-bg))] p-3 md:block">
              <div className="flex items-center gap-2">
                <BookOpen size={15} className="shrink-0 text-rex-text" />
                <p className="text-xs font-bold">{t('shell.knowledgeTitle')}</p>
              </div>
              <p className="mt-1 text-[11px] leading-4 text-rex-text-muted">
                {t('shell.knowledgeBody', { count: facts.memories.length })}
              </p>
              <button
                onClick={() => navigate('memory')}
                className="mt-2 flex items-center gap-1 text-[11px] font-semibold text-rex-cyan hover:underline focus-visible:outline-2 focus-visible:outline-rex-cyan"
              >
                {t('shell.openMemory')}
                <ArrowUpRight size={12} />
              </button>
            </div>
            <div className="mx-3 mb-3 hidden rounded-none border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-accent,#ffd43b)] p-3 text-[var(--rw-on-accent,#111111)] shadow-[3px_3px_0_var(--rw-strong,var(--color-rex-border))] md:block">
              <div className="flex items-center gap-1.5">
                <Sparkles size={14} className="shrink-0" />
                <p className="text-xs font-black tracking-tight">{t('shell.proTitle')}</p>
              </div>
              <p className="mt-1 text-[11px] leading-4 opacity-90">
                {t('shell.proBody')}
              </p>
              <a
                href={AIOS_PRO_URL}
                target="_blank"
                rel="noreferrer"
                className="mt-2 inline-flex items-center gap-1 border-b-2 border-[var(--rw-on-accent,#111111)] text-[11px] font-bold hover:opacity-80 focus-visible:outline-2 focus-visible:outline-rex-cyan"
              >
                {t('shell.openPro')}
                <ArrowUpRight size={12} />
              </a>
            </div>
            </>}
            <div className="mt-auto border-t-2 border-[var(--rw-strong,var(--color-rex-border))] px-3 py-2.5 md:mt-0">
              <a
                href={AIOS_PRO_URL}
                target="_blank"
                rel="noreferrer"
                title={t('shell.proTitle')}
                aria-label={t('shell.proTitle')}
                className="mb-1.5 flex w-full items-center justify-center rounded-none border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-accent,#ffd43b)] p-2 text-[var(--rw-on-accent,#111111)] shadow-[2px_2px_0_var(--rw-strong,var(--color-rex-border))] focus-visible:outline-2 focus-visible:outline-rex-cyan md:hidden"
              >
                <Sparkles size={16} className="shrink-0" />
              </a>
              <button
                title={t('shell.settings')}
                onClick={() => navigate('settings')}
                className="flex w-full items-center gap-3 rounded-none border-2 border-transparent px-3 py-2 text-xs font-medium text-rex-text-muted hover:border-[var(--rw-strong,var(--color-rex-border))] hover:bg-[var(--rw-paper,var(--color-rex-bg))] hover:text-rex-text focus-visible:outline-2 focus-visible:outline-rex-cyan"
              >
                <Settings2 size={17} className="shrink-0" />
                <span className="hidden md:inline">{t('shell.settings')}</span>
              </button>
            </div>
          </aside>
          <div className={home ? 'flex h-dvh min-w-0 flex-col overflow-hidden md:ml-[222px]' : 'ml-[68px] min-w-0 md:ml-[212px]'}>
            <div className="sticky top-0 z-10 border-b-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-paper,var(--color-rex-bg))]">
              <div className={home ? 'flex min-h-[60px] flex-wrap items-center gap-2 px-3 py-2 md:px-5' : 'flex min-h-[60px] flex-wrap items-center gap-3 px-4 lg:px-8'}>
                {home ? <BotTitle /> : <>
                <span className="hidden text-xs text-rex-text-muted sm:inline">{t('shell.localWorkspace')}</span>
                <span className="hidden text-rex-text-muted sm:inline">/</span>
                <span className="text-xs font-bold">{labelOf(findView(view)).title}</span></>}
                <div className={home ? 'ml-auto flex min-w-0 max-w-full items-center gap-2 text-xs max-sm:w-full max-sm:justify-between' : 'ml-auto flex min-w-0 max-w-full items-center gap-2 text-xs'}>
                  <Folder size={14} className="hidden text-rex-text-muted sm:block" />
                  <label htmlFor="console-workspace" className="sr-only">
                    {t('shell.selectWorkspace')}
                  </label>
                  {/* 中文注释：选完直接换 URL 让**服务端重新采集**。旧版只 setProjectId，
                      而没有任何东西读它：切项目后下面所有数字还是服务自己那个根，
                      界面在暗示它在按选择过滤。现在 key 是唯一回传量，路径不由页面交出。 */}
                  <Select
                    size="sm"
                    aria-label={t('shell.selectWorkspace')}
                    value={selectedWorkspaceKey}
                    onValueChange={selectWorkspace}
                    className="max-w-[170px] sm:max-w-[220px]"
                    options={[...(activeProject ? [] : [{ value:'current', label:projectName + t('shell.workspaceSelectCurrent') }]), ...facts.projects.map((item) => ({
                      value: item.key,
                      label: `${item.name}${item.current ? t('shell.workspaceSelectCurrent') : item.missing ? t('shell.workspaceSelectMissing') : ''}${t('shell.workspaceSelectMemos', { count: item.memos })}`,
                    }))]}
                  />
                  <LocaleSwitcher />
                  <ChevronDown size={12} className="hidden" />
                </div>
              </div>
              {(!home || !selection.ok) && <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-[var(--rw-grid,var(--color-rex-border))] bg-[var(--rw-recessed,var(--color-rex-panel))] px-4 py-2 text-[11px] leading-5 text-rex-text-muted lg:px-8">
                <span className="inline-flex items-center gap-1.5 font-medium text-rex-text-body">
                  <Clock size={13} />
                  <CollectionAge generatedAt={facts.generatedAt} />
                </span>
                <span>
                  {t('shell.workspace')} <strong className="font-medium text-rex-text-body">{project?.name ?? facts.rootDir}</strong>
                </span>
                {!selection.ok && (
                  <span className="inline-flex items-center gap-1.5 text-rex-danger">
                    <AlertTriangle size={13} />
                    {t('shell.workspaceNotApplied', { reason: selection.reason, detail: selection.detail })}
                  </span>
                )}
                {facts.degraded.length > 0 && (
                  <span className="inline-flex items-center gap-1.5 text-rex-danger">
                    <AlertTriangle size={13} />
                    {t('shell.unread', { count: facts.degraded.length })}
                  </span>
                )}
                <a className="ml-auto text-rex-cyan hover:underline" href={withWorkspace('/settings/diagnostics', selection.requested)}>{t('shell.diagnostics')}</a>
              </div>}
            </div>
            <main id="console-content" className={home ? 'flex min-h-0 flex-1 flex-col' : 'mx-auto max-w-[1440px] px-4 py-7 lg:px-8 lg:py-9'} tabIndex={-1}>
              {home && <>
                <Conversation project={projectName} />
                <Dialogs guide={<HomeWorkspace facts={facts} navigate={navigate} active={home} />} />
              </>}
              {mounted.has('tools') && (
                <div hidden={view !== 'tools'}>
                  <ToolsWorkspace facts={facts} onMcp={() => navigate('mcp')} navigate={navigate} sub={sub} />
                </div>
              )}
              {(mounted.has('routing') || mounted.has('routingConfig')) && (
                <div hidden={view !== 'routing' && view !== 'routingConfig'}>
                  <GatewayWorkspace facts={facts} active={view === 'routing' || view === 'routingConfig'} view={view} sub={sub} navigate={navigate} />
                </div>
              )}
              {mounted.has('mcp') && (
                <div hidden={view !== 'mcp'}>
                  <ResourcesWorkspace facts={facts} sub={sub} navigate={(next, nextSub) => navigate(next, nextSub)} />
                </div>
              )}
              {mounted.has('memory') && (
                <div hidden={view !== 'memory'}>
                  <MemoryWorkspace facts={facts} target={memoryTarget} sub={sub} navigate={(next, nextSub) => navigate(next, nextSub)} />
                </div>
              )}
              <div hidden={view !== 'activity'}>
                <Heading
                  eyebrow={t('console.eyebrow.activity')}
                  title={t('shell.activityTitle')}
                  description={t('shell.activityDesc')}
                />
                {view === 'activity' && <BotActivity />}
                <Panel className="divide-y divide-rex-border px-5">
                  {facts.sessions.map((session) => (
                    <div key={session.sessionId} className="flex gap-3 py-5">
                      <span className="mt-0.5 size-2 shrink-0 rounded-full bg-rex-text-muted" />
                      <div>
                        <h2 className="text-sm font-medium">{session.goal || session.sessionId}</h2>
                        <p className="mt-2 text-xs leading-5 text-rex-text-muted">
                          {session.project} · {session.agent} · {session.status} · {session.events} {t('shell.events')}
                        </p>
                      </div>
                      <span className="ml-auto shrink-0 text-[10px] text-rex-text-muted">{session.updatedAt}</span>
                    </div>
                  ))}
                  {facts.sessions.length === 0 && (
                    <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-6">
                      <p className="text-sm text-rex-text-muted">{t('shell.noSessions')}</p>
                      <Button size="sm" onClick={() => navigate('home')}>{t('shell.startWork')} <ArrowUpRight size={14} /></Button>
                    </div>
                  )}
                </Panel>
                <SectionDetails>
                  {facts.sessionsAudit?.ok === true && facts.sessionsAudit.withoutMeta.length > 0 ? <p>{t('shell.sessionsAudit', { count: facts.sessions.length, skipped: facts.sessionsAudit.withoutMeta.length })}</p> : <p>{t('shell.activityAuditClear')}</p>}
                </SectionDetails>
              </div>
              {pluginViews.map((item) => (
                <PluginPanelView key={item.id} item={item} active={view === item.id} />
              ))}
              <div hidden={view !== 'settings'}><SettingsWorkspace facts={facts} project={project} sub={sub} navigate={(next) => navigate('settings', next)} theme={theme} onThemeChange={changeTheme} /></div>
            </main>
            <CommandPalette
              items={paletteItems}
              navigate={navigate}
            />
            {!home && <footer className="mx-4 mt-2 flex flex-wrap items-center gap-2 border-t-2 border-[var(--rw-strong,var(--color-rex-border))] py-4 text-[10px] leading-5 text-rex-text-muted lg:mx-8">
              <LockHint />
            </footer>}
          </div>
        </div>
        </BotProvider>
      </WildTheme>
    </WildLocaleProvider>
  );
}

function LockHint() {
  const t = useT();
  return (
    <span className="flex items-center gap-1.5">
      <ShieldCheck size={12} />
      {t('shell.readOnlyHint')}
    </span>
  );
}

function SettingsWorkspace({
  facts,
  project,
  sub,
  navigate,
  theme,
  onThemeChange,
}: {
  facts: ConsoleFacts;
  project: ConsoleFacts['projects'][number] | undefined;
  sub: string;
  navigate: (sub: string) => void;
  theme: string;
  onThemeChange: (value: string) => void;
}) {
  const t = useT();
  const tabs = [
    { id: 'general', label: t('通用'), href: '/settings' },
    { id: 'diagnostics', label: t('诊断'), href: '/settings/diagnostics' },
    { id: 'about', label: t('关于'), href: '/settings/about' },
  ];
  const current = tabs.some((item) => item.id === sub) ? sub : 'general';
  return (
    <>
      <SectionHeader
        eyebrow={t('console.eyebrow.settings')}
        title={current === 'diagnostics' ? t('settings.diagnosticsTitle') : current === 'about' ? t('settings.aboutTitle') : t('shell.settingsTitle')}
        description={current === 'diagnostics' ? t('settings.diagnosticsDescription') : current === 'about' ? t('settings.aboutDescription') : t('shell.settingsDesc')}
      />
      <SubNav ariaLabel={t('设置导航')} items={tabs} current={current} onNavigate={navigate} />
      {current === 'general' && <Panel className="max-w-2xl p-6">
        <h2 className="mb-4 text-sm font-semibold">{t('shell.theme')}</h2>
        <div className="grid grid-cols-2 gap-3">
          {[{ id: 'light', name: t('shell.themeLight'), icon: Sun }, { id: 'dark', name: t('shell.themeDark'), icon: Moon }].map((item) => (
            <button key={item.id} onClick={() => onThemeChange(item.id)} aria-pressed={theme === item.id} className={`flex items-center gap-3 rounded-none border-2 p-4 text-sm focus-visible:outline-2 focus-visible:outline-rex-cyan ${theme === item.id ? 'border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-selection,var(--color-rex-panel-strong))] font-bold text-[var(--rw-selection-ink,var(--color-rex-text))] shadow-[3px_3px_0_var(--rw-strong,var(--color-rex-border))]' : 'border-[var(--rw-grid,var(--color-rex-border))] hover:border-[var(--rw-strong,var(--color-rex-border))]'}`}>
              <item.icon size={18} />{item.name}
            </button>
          ))}
        </div>
      </Panel>}
      {current === 'diagnostics' && <DiagnosticsSettings facts={facts} project={project} />}
      {current === 'about' && <AboutSettings facts={facts} />}
    </>
  );
}

function DiagnosticsSettings({ facts, project }: { facts: ConsoleFacts; project: ConsoleFacts['projects'][number] | undefined }) {
  const t = useT();
  return (
    <div className="space-y-5">
      {facts.degraded.length > 0 && <RecoveryNotice
        title={t('recovery.diagnostics.title')}
        message={t('recovery.diagnostics.message')}
        details={facts.degraded.map((entry) => `${entry.item}: ${entry.error}`).join('\n')}
        onRetry={() => window.location.reload()}
      />}
      <SectionDetails>
        <div className="space-y-2">
          <p>{t('settings.rootDir')}: <span className="break-all font-rex-mono">{facts.rootDir}</span></p>
          <p>{t('shell.oneCollection')} · {facts.totalMs}ms · {facts.services.rows.length} {t('shell.serviceInstances')}</p>
          <p>{facts.memories.length < (project?.memos ?? 0) ? t('shell.readBack', { read: facts.memories.length, total: project?.memos }) : t('common.memoryCount', { count: project?.memos ?? facts.memories.length })}</p>
          {facts.sessionsAudit?.ok === true && <p>{t('shell.sessionsAudit', { count: facts.sessions.length, skipped: facts.sessionsAudit.withoutMeta.length })}</p>}
          <p>{t('shell.readItems')}{facts.timings.map((entry) => `${entry.item} ${entry.ms}ms`).join(' · ')}</p>
        </div>
      </SectionDetails>
    </div>
  );
}

function AboutSettings({ facts }: { facts: ConsoleFacts }) {
  const t = useT();
  const version = typeof (facts as unknown as { version?: unknown }).version === 'string' ? (facts as unknown as { version: string }).version : null;
  return (
    <Panel className="max-w-2xl p-6">
      <h2 className="text-sm font-bold">AIOS</h2>
      <div className="mt-4 flex flex-wrap items-center gap-4">
        <a className="inline-flex items-center gap-1 text-sm font-medium text-rex-cyan hover:underline" href="https://cli.rexai.top/zh/" target="_blank" rel="noreferrer">{t('settings.documentation')}</a>
        <a className="inline-flex items-center gap-1 border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-accent,#ffd43b)] px-3 py-1 text-xs font-bold text-[var(--rw-on-accent,#111111)] shadow-[2px_2px_0_var(--rw-strong,var(--color-rex-border))] hover:bg-[var(--rw-selection,var(--color-rex-panel-strong))] hover:text-[var(--rw-selection-ink,var(--color-rex-text))]" href={AIOS_PRO_URL} target="_blank" rel="noreferrer">
          {t('settings.aiosPro')}
          <ArrowUpRight size={13} />
        </a>
      </div>
      {version && <p className="mt-3 text-xs text-rex-text-muted">{t('settings.version')}: {version}</p>}
    </Panel>
  );
}
