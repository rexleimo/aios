'use client';
import { t as tr } from '../../../../../i18n/t.mjs';

import { useState } from 'react';
import { AlarmClock, BookOpen, Boxes, ChevronRight, Inbox, Menu, MessageSquare, PencilLine, Plus, Search, SquarePen, Trash2 } from 'lucide-react';
import { useT } from '../../../../../i18n/provider';
import { useBot } from './provider';
import { attention, busy, last, stageLabel, workerName } from './state';
import { Btn, IconBtn, StageIcon, Status, focus, input, yellow } from './parts/ui';

export function Sessions({ full = false }: {full?: boolean}) {
  const { desk, current, pick, local } = useBot();
  const [filter, query] = useState('');
  const items = desk.threads.filter(t => !filter || t.title.includes(filter) || t.turns.some(r => r.text.includes(filter)));
  return <>
    {full && <input aria-label={tr('bot.search')} placeholder={tr('bot.searchHint')} className={input + ' mb-3'} value={filter} onChange={e => query(e.target.value)} />}
    <div className={full ? 'max-h-[42dvh] overflow-y-auto' : 'min-h-0 flex-1 overflow-y-auto'}>
      {items.map(t => {
        const run = last(t);
        const stage = run?.status;
        const selected = t.id === current.id;
        return <button type="button" key={t.id} onClick={() => pick(t)} title={t.title}
          aria-current={selected ? 'true' : undefined}
          className={'mb-0.5 flex w-full cursor-pointer items-center gap-2.5 border-l-[3px] px-2.5 py-2.5 text-left text-[13px] ' + focus + (selected
            ? ' border-rex-text bg-rex-bg font-bold' : ' border-transparent text-rex-text-muted hover:bg-rex-bg')}>
          {stage && (busy(stage) || attention(run) || stage === 'paused') ? <StageIcon stage={stage} /> : <MessageSquare className="shrink-0" size={14} />}
          <span className="min-w-0 flex-1 truncate">{t.title}</span>
          {full && stage ? <span className="text-xs">{stageLabel(stage)}</span> : local.drafts[t.id]?.text && <PencilLine className="shrink-0" size={12} />}
        </button>;
      })}
      {full && !items.length && <p className="p-4 text-center text-sm text-rex-text-muted">{tr('bot.noMatch')}</p>}
    </div>
  </>;
}

export function Shortcuts() {
  const { create, show, waiting } = useBot();
  return <>
    <button type="button" onClick={() => create()} className={'mb-3 flex w-full cursor-pointer items-center justify-between gap-2 border-2 border-rex-border px-3 py-2 text-[13px] font-bold shadow-[3px_3px_0_var(--color-rex-border)] hover:brightness-95 active:translate-y-px ' + yellow + ' ' + focus}>
      <span className="flex items-center gap-2"><SquarePen size={16} />{tr('bot.newChat')}</span><Plus size={15} />
    </button>
    {([['inbox', Inbox, tr('bot.inbox')], ['clock', AlarmClock, tr('bot.schedules')], ['plugins', Boxes, tr('bot.plugins')]] as const).map(([id, Icon, title]) =>
      <button key={id} type="button" onClick={() => show(id)}
        className={'flex w-full cursor-pointer items-center gap-2.5 px-3 py-2 text-[13px] font-medium hover:bg-rex-bg ' + focus}>
        <Icon size={16} />{title}
        {id === 'inbox' && waiting.length > 0 && <span className={'ml-auto min-w-5 border border-rex-border text-[11px] font-bold ' + yellow}>{waiting.length}</span>}
      </button>)}
  </>;
}

export function BotRail() {
  const { show } = useBot();
  const t = useT();
  return <div className="mx-3 flex min-h-[315px] flex-1 flex-col">
    <Shortcuts />
    <div className="mt-4 mb-1 flex items-center justify-between border-t border-rex-border/20 pt-2 pl-3 text-xs text-rex-text-muted">
      <button className="flex cursor-pointer items-center gap-1 font-medium hover:underline" onClick={() => show('sessions')}>{tr('bot.recent')}<ChevronRight size={12} /></button>
      <IconBtn label={tr('bot.search')} onClick={() => show('sessions')}><Search size={15} /></IconBtn>
    </div>
    <Sessions />
    <div className="mt-2 flex items-center justify-between border-t border-rex-border/20 px-3 pt-3 pb-1 text-xs font-medium text-rex-text-muted">
      {tr('bot.manage')}
      <button title={t('home.workspaceTitle')} className="cursor-pointer hover:underline" onClick={() => show('guide')}>{tr('bot.guideLink')}</button>
    </div>
  </div>;
}

export function BotTitle() {
  const { show, current, online, offline } = useBot();
  return <div className="flex min-w-0 flex-1 items-center gap-2">
    <div className="md:hidden"><IconBtn label={tr('bot.menu')} onClick={() => show('sessions')}><Menu size={19} /></IconBtn></div>
    <h1 className="min-w-0 truncate text-[15px] font-bold">{current.title}</h1>
    <span className="hidden sm:inline-flex"><IconBtn disabled={!current.id} label={tr('bot.renameChat')} onClick={() => show('rename')}><PencilLine size={14} /></IconBtn></span>
    <button onClick={() => show('about')} title={tr('bot.connection')} className="shrink-0 cursor-pointer border border-rex-border/35 bg-rex-panel px-1.5 py-0.5 text-[11px] font-medium text-rex-text-muted hover:border-rex-border">{online?tr('bot.connected'):offline?tr('bot.offline'):tr('bot.connecting')}</button>
  </div>;
}

export function SessionActions() {
  const { show, create, go, current } = useBot();
  const t = useT();
  return <>
    <div className="mb-3 flex flex-wrap gap-2 md:hidden">
      <Btn onClick={() => create()} tone="primary"><Plus size={14}/>{tr('bot.newChat')}</Btn>
      <Btn onClick={() => show('inbox')}><Inbox size={14}/>{tr('bot.inbox')}</Btn>
      <Btn onClick={() => show('clock')}>{tr('bot.schedules')}</Btn><Btn onClick={() => show('plugins')}>{tr('bot.plugins')}</Btn>
    </div>
    <Sessions full />
    <div className="mt-3 flex flex-wrap gap-1 md:hidden">
      {['tools', 'routing', 'memory', 'activity', 'mcp', 'settings'].map(id =>
        <Btn key={id} onClick={() => go(id)}>{t('nav.' + id)}</Btn>)}
    </div>
    <div className="mt-4 flex flex-wrap gap-1 border-t border-rex-border/25 pt-3">
      <Btn disabled={!current.id} onClick={() => show('rename')}><PencilLine size={14}/>{tr('bot.rename')}</Btn>
      <Btn disabled={!current.id} onClick={() => show('remove')}><Trash2 size={14}/>{tr('bot.deleteChat')}</Btn>
      <Btn title={t('home.workspaceTitle')} onClick={() => show('guide')}><BookOpen size={14}/>{tr('bot.guide')}</Btn>

    </div>
  </>;
}

export function BotActivity() {
  const { desk, go, pick } = useBot();
  const sessions = desk.threads.filter(t => last(t));
  if (!sessions.length) return null;
  return <details open className="mb-5 border border-rex-border/30 bg-rex-bg">
    <summary className="cursor-pointer bg-rex-panel px-4 py-3 text-[13px] font-bold">{tr('bot.activity', { count: sessions.length })}</summary>
    {sessions.map(t => {
      const run = last(t)!;
      return <button key={t.id} onClick={() => { pick(t); go('home'); }}
        className="flex w-full cursor-pointer items-center gap-3 border-t border-rex-border/15 px-4 py-3 text-left hover:bg-rex-panel">
        <span className="min-w-0 flex-1 truncate text-sm font-semibold">{t.title}</span>
        <span className="hidden text-xs text-rex-text-muted sm:block">{workerName(run.workerId)} · {t.turns.length} {tr('bot.turns')}</span>
        <Status stage={run.status}/><ChevronRight size={14}/>
      </button>;
    })}
  </details>;
}
