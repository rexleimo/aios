'use client';
import { t as tr } from '../../../../../i18n/t.mjs';
import { Clipboard, FileCode2, FolderGit2, ListChecks, SquareTerminal, X } from 'lucide-react';
import { useBot } from './provider';
import { canApply, pending, problem, workerName, type Turn } from './state';
import { Btn, IconBtn, Status, focus, muted } from './parts/ui';
import { RegressionScope } from './parts/regression';

export function Diff({turn}:{turn:Turn}) {
  const { notify }=useBot();
  const diff=turn.diff;
  if(!diff) return <p className="p-4 text-sm text-rex-text-muted">{tr('bot.noDiff')}</p>;
  return <>
    <div className="flex items-center justify-between gap-2 px-4 py-2 text-xs">
      <span className="font-semibold break-all">{turn.changed?.join(' · ')}</span>
      <IconBtn label={tr('bot.copy')} onClick={async()=>{
        try {await navigator.clipboard.writeText(diff);notify(tr('bot.copied'));}
        catch {notify(tr('bot.copyFailed'));}
      }}><Clipboard size={14}/></IconBtn>
    </div>
    <div className="overflow-x-auto border-y border-rex-border/20 bg-rex-bg py-2 font-rex-mono text-[12px] leading-[22px]">
      {diff.split('\n').map((line,index)=>{
        const style=/^(\+\+\+ |--- |@@)/.test(line)?'bg-rex-panel font-bold':line.startsWith('-')?'bg-red-500/10 text-rex-danger':line.startsWith('+')?'bg-green-500/10 text-rex-green':'';
        return <div className={'min-w-max px-3 whitespace-pre '+style} key={index}>{line || ' '}</div>;
      })}
    </div>
  </>;
}

function Timeline({turn:r}:{turn:Turn}) {
  const {act,submitting,run,show}=useBot();
  return <div className="space-y-4 p-4">
    <div className="flex justify-between gap-2 text-sm"><strong>{workerName(r.workerId)}</strong><Status stage={r.status}/></div>
    <p className={muted}>{new Date(r.createdAt).toLocaleString()}<br/>{r.id}</p>
    {!!r.files?.length && <p className="text-xs break-all">{tr('bot.attach')} · {r.files.join(', ')}</p>}
    {r.workspace && !r.check?.regression && <div className="space-y-2 border-y border-rex-border/20 py-3">
      <strong className="text-xs">{tr('bot.isolatedPath')}</strong>
      <code className="block text-xs break-all select-all">{r.workspace}</code>
      <Btn tone="plain" onClick={()=>show('handoff')}>{tr('bot.takeover')}</Btn>
    </div>}
    {r.check && <div className="space-y-2">
      <strong className="text-xs">{tr(r.check.regression?'bot.regression':'bot.localCheck')} · {r.check.status}</strong>
      <code className="block text-xs break-all">{r.check.command.join(' ')}</code>
      {r.check.regression && <>
        <code className="block text-xs break-all">node scripts/run-test-suite.mjs regression --desktop</code>
        <RegressionScope check={r.check}/>
      </>}
    </div>}
    {r.mode==='task' && !r.check?.regression && r.status==='completed' && run?.id===r.id && !r.appliedAt && <>
      <p className={muted}>{tr('bot.requestCheck')}</p>
      {['status --short','diff --check','diff --stat'].map(args=>
        <Btn key={args} tone="plain" className="mr-1 font-rex-mono" disabled={submitting}
          onClick={()=>act(r,'check',{command:['git',...args.split(' ')]})}>git {args}</Btn>)}
    </>}
    {r.error && <p className="text-sm text-rex-danger">{problem(r.error)}</p>}
    {r.appliedAt && <span className={muted}>{tr('bot.applied')} · {new Date(r.appliedAt).toLocaleString()}</span>}
  </div>;
}

function Log({turn:r}:{turn:Turn}) {
  const check=r.check;
  return <div className="p-3"><div className="space-y-2 break-words whitespace-pre-wrap bg-[#181916] p-4 font-rex-mono text-[12px] leading-5 text-[#f4f3ee]">
    <p className="text-[#ffdb55]">{workerName(r.workerId)} · {r.id}</p>
    {check?.regression && <div className="space-y-1 break-all">
      <p>{check.cwd}</p>
      <p>node scripts/run-test-suite.mjs regression --desktop</p>
      {check.regression.logs.length>0 && <p className="text-[#ffdb55]">{tr('bot.regressionLogs')} · UTC</p>}
      {[...check.regression.logs].reverse().map((line,i)=>
        <p key={check.regression!.logs.length-i} className={line.includes('✗')?'text-red-300':line.includes('✓')?'text-green-300':''}>{line}</p>)}
    </div>}
    {r.events?.map(({type,at,message,decision,ok},i)=><p key={i}>
      {new Date(at).toLocaleTimeString()} {type} {message||decision||(ok===false?'failed':'')}
    </p>)}
    {check && <p>{check.status} · {check.command.join(' ')}</p>}
    {check?.status==='pending' && <p className="text-yellow-200">{tr(check.regression?'bot.regressionScope':'bot.pendingLog')}</p>}
    {check?.status==='denied' && <p>{tr('bot.deniedLog')}</p>}
    {check?.outcome && <>
      <p>{check.outcome.stdout}</p><p className="text-red-300">{check.outcome.stderr}</p>
      <p className={check.outcome.ok?'text-green-300':'text-red-300'}>exit {check.outcome.status??'—'}</p>
    </>}
    {r.error && <p className="text-red-300">{problem(r.error)}</p>}
    {r.appliedAt && <p className="text-green-300">{tr('bot.applied')}</p>}
  </div></div>;
}

export function Inspector({project}:{project:string}) {
  const {detail,run,tab,setTab,expand,show}=useBot();
  if(!detail) return null;
  return <>
    <button onClick={()=>expand(false)} aria-label={tr('bot.closeAside')} className="absolute inset-0 z-20 bg-black/20 min-[1120px]:hidden"/>
    <section aria-label={tr('bot.details')} className="absolute inset-y-0 right-0 z-20 flex w-[min(386px,95%)] shrink-0 flex-col border-l border-rex-border/30 bg-rex-bg min-[1120px]:static min-[1120px]:w-[clamp(330px,28vw,480px)]">
      <div className="flex h-12 shrink-0 items-center gap-1 border-b border-rex-border/15 px-3">
        {([['track',ListChecks],['diff',FileCode2],['log',SquareTerminal]] as const).map(([id,Icon])=>
          <button key={id} onClick={()=>setTab(id)} aria-pressed={id===tab}
            className={'inline-flex h-full cursor-pointer items-center gap-1.5 border-b-2 px-2 text-[13px] '+focus+(id===tab?' border-rex-text font-bold':' border-transparent text-rex-text-muted hover:bg-rex-panel')}>
            <Icon size={15}/>{tr('bot.'+id)}</button>)}
        <div className="ml-auto"><IconBtn label={tr('bot.close')} onClick={()=>expand(false)}><X size={16}/></IconBtn></div>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="flex items-center gap-2 border-b border-rex-border/15 px-4 py-3 text-xs text-rex-text-muted">
          <FolderGit2 size={15}/><span className="truncate">{project}</span>
          <span className="shrink-0 font-rex-mono text-[11px]">/ {detail.id.slice(0,14)}</span>
        </div>
        {tab==='track'?<Timeline turn={detail}/>:tab==='diff'?<Diff turn={detail}/>:<Log turn={detail}/>}
        {tab==='diff'&&canApply(detail)&&!pending(run)&&<Btn className="m-4" tone="primary" onClick={()=>show('apply')}>{tr('bot.reviewApply')}</Btn>}
      </div>
    </section>
  </>;
}
