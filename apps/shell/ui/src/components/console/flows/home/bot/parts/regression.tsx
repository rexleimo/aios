'use client';
import { useEffect, useState } from 'react';
import { t as tr } from '../../../../../../i18n/t.mjs';
import { CheckCircle2, CircleAlert, LoaderCircle, SquareTerminal } from 'lucide-react';
import { type Check, type Turn } from '../state';
import { useBot } from '../provider';
import { Btn, muted } from './ui';

export function RegressionScope({check}:{check:Check}) {
  const run = check.regression;
  if (!run) return null;
  return <div className="space-y-2 text-[13px] leading-5">
    <p>{tr('bot.regressionScope')}</p>
    <code className="block text-xs break-all select-all">{check.cwd}</code>
    <p className={muted}>{tr('bot.regressionSize',{count:run.total,workers:run.concurrency})}</p>
  </div>;
}

function Duration({start,end}:{start:string;end?:string}) {
  const [now, tick] = useState(Date.now);
  useEffect(()=>{
    if (end) return;
    const timer = window.setInterval(()=>tick(Date.now()),1000);
    return ()=>window.clearInterval(timer);
  },[end]);
  const elapsed = Math.max(0,Math.floor(((end ? Date.parse(end) : now) - Date.parse(start))/1000));
  return <span className="font-rex-mono text-xs tabular-nums">
    {Math.floor(elapsed/60)}:{String(elapsed%60).padStart(2,'0')}
  </span>;
}

export function RegressionProgress({turn}:{turn:Turn}) {
  const { inspect, act, submitting } = useBot();
  const check = turn.check;
  const run = check?.regression;
  if (!check || !run || check.status==='pending') return null;
  if (check.status==='denied') return <p className="mt-3 text-sm">{tr('bot.deniedLog')}</p>;
  const active = check.status==='executing';
  const success = check.status==='passed';
  const label = active && run.phase==='waiting' ? 'waiting' : check.status;
  const color = active ? 'text-rex-text' : success ? 'text-rex-green' : 'text-rex-danger';
  return <section className="mt-4 space-y-3 border border-rex-border/40 bg-rex-bg p-4 text-[13px]" aria-label={tr('bot.regression')}>
    <div className="flex flex-wrap items-center gap-2">
      {active ? <LoaderCircle size={16} className="animate-spin"/> : success ?
        <CheckCircle2 size={16} className={color}/> : <CircleAlert size={16} className={color}/>}
      <strong>{tr('bot.regression')}</strong>
      <span role="status" className={color}>{tr('bot.regression.'+label)}</span>
      <span className="ml-auto"/>
      {!active && <code>exit {check.outcome?.status ?? '—'}</code>}
      {check.decidedAt && <Duration start={run.startedAt || check.decidedAt} end={active ? undefined : check.finishedAt || turn.updatedAt}/>}
    </div>
    <p className={'break-all '+muted}>{check.cwd}</p>
    <div className="flex items-center gap-3">
      <progress className="h-2 min-w-0 flex-1 accent-rex-green" value={run.completed} max={run.total} aria-label={tr('bot.regressionFiles')}/>
      <strong className="tabular-nums">{run.completed} / {run.total} {tr('bot.regressionFiles')}</strong>
    </div>
    <div className="flex flex-wrap gap-x-4 gap-y-1 tabular-nums">
      {(['passed','failed','skipped','cancelled','todo'] as const).map(key=>
        (run[key]>0 || !['cancelled','todo'].includes(key)) &&
        <span key={key} className={key==='failed' && run.failed ? 'text-rex-danger':''}>
          {tr('bot.count.'+key)} <strong>{run[key]}</strong>
        </span>)}
    </div>
    {active && run.active.map(file=><code key={file} className="block text-xs break-all">→ {file}</code>)}
    {run.failures.slice(0,3).map((line,i)=><code key={i} className="block text-xs break-all text-rex-danger">{line}</code>)}
    <div className="flex flex-wrap items-center gap-2 border-t border-rex-border/20 pt-2">
      <Btn tone="plain" onClick={()=>inspect('log',turn.id)}><SquareTerminal size={14}/>{tr('bot.seeLogs')}</Btn>
      <span className="flex-1 truncate font-rex-mono text-[11px] text-rex-text-muted" title={run.logs.at(-1)}>{run.logs.at(-1)}</span>
      {active && <Btn disabled={submitting} onClick={()=>act(turn,'interrupt')}>{tr('bot.interrupt')}</Btn>}
    </div>
  </section>;
}
