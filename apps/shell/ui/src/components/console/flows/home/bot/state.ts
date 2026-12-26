import { t as tr } from '../../../../../i18n/t.mjs';

export type Stage = 'queued' | 'running' | 'checkpoint' | 'needs_you' | 'completed' | 'failed' | 'paused' | 'cancelled';
export type Mode = 'task' | 'chat' | 'plugin';
export type AccelerationMode = 'analysis' | 'work';
export type AccelerationOverride = 'inherit' | 'off' | AccelerationMode;
export type AccelerationPolicy = {
  enabled:boolean; profileId:string; workerId:string; mode:AccelerationMode; scope:string; reason?:string;
};
export type Tab = 'track' | 'diff' | 'log';
export type Sheet = 'sessions' | 'inbox' | 'clock' | 'plugins' | 'handoff' | 'memory' | 'guide' | 'apply' | 'context' | 'rename' | 'remove' | 'about';
export type Check = {
  id: string; status: 'pending' | 'executing' | 'passed' | 'failed' | 'denied' | 'interrupted';
  cwd: string; decidedAt?: string; finishedAt?: string;
  regression?: {
    phase?: 'waiting' | 'running' | 'finished'; startedAt?: string;
    total: number; completed: number; concurrency: number; active: string[];
    passed: number; failed: number; skipped: number; cancelled: number; todo: number;
    logs: string[]; failures: string[];
  };
  command: string[]; outcome?: {ok: boolean; status: number | null; stdout:string; stderr:string};
};
export type Turn = {
  id:string; text:string; mode:Mode; status:Stage; workerId:string; model:string;
  createdAt:string; updatedAt?:string; appliedAt?:string; files?:string[]; changed?:string[];
  summary?:string; error?:string; diff?:string; workspace?:string; digest?:string;
  check?:Check; approval?:{id:string;kind:string;path:string};
  events?: {type:string;at:string;message?:string;decision?:string;ok?:boolean}[];
};
export type Thread = { id:string; title:string; turns:Turn[] };
export type Plugin = { id:string; permissions:string[]; runtime:string; sha256:string; warning?:string; error?:string };
export type Desk = {
  threads:Thread[]; selected?:string; models:string[];
  workers:{id:string;admitted:boolean;reason?:string;source?:string}[];
  acceleration:AccelerationPolicy;
  inbox:{id:string;title:string;body:string;taskId?:string;approvalId?:string;createdAt:string}[];
  schedules:{id:string;title:string;dueAt:string;enabled:boolean;repeat:string;lastFiredAt?:string}[];
  plugins:Plugin[]; inspected?:Plugin;
  notes:{id:string;content:string;source:string}[];
};
export type Draft = { text:string; files:string[]; noteId?:string; mode: Mode; plugin?:string; accelerationOverride?:AccelerationOverride };
export type Dispatch = Record<string,unknown> & {action:string};
export const emptyDraft = ():Draft => ({text:'',files:[],mode:'chat'});
export const emptyDesk = ():Desk => ({threads:[],models:['default'],workers:[],inbox:[],schedules:[],plugins:[],notes:[],
  acceleration:{enabled:false,profileId:'',workerId:'',mode:'work',scope:'project'}});
export function stageLabel(stage: Stage) {
  return tr('bot.'+({queued:'queued',running:'working',checkpoint:'working',needs_you:'approval',
    failed:'failed',completed:'done',paused:'paused',cancelled:'denied'} as const)[stage]);
}
export const last = (t:Thread) => t.turns.at(-1);
export const busy = (stage?:Stage) => stage==='running'||stage==='checkpoint'||stage==='queued';
export const pending = (run?:Turn) => busy(run?.status)||run?.status==='needs_you';
export const attention = (turn?:Turn) => turn?.status==='needs_you'||turn?.status==='failed';
export const workerName = (id:string) => id==='claude'?'Claude Code':id==='codex'?'Codex':id;
export const modelName = (id:string) => id==='default'?tr('bot.defaultModel'):id.replace('auto/','');
export const titleFor = (t:Thread) => t.title || tr('bot.newChat');
export const canApply = (run:Turn) => !!run.digest && !run.appliedAt && run.status==='completed'
  && !run.check?.regression && (!run.check || run.check.status==='passed');
export function needsDecision(run:Turn) {
  return run.status==='needs_you' && (run.check?.status==='pending' ? run.check.id : run.approval?.id);
}
export function listWaiting(desk:Desk) {
  const items=desk.threads.filter(t=>attention(last(t)) || t.turns.some(r=>r.status==='needs_you')).map(t=>({thread:t,item:null}));
  const messages=desk.inbox.filter(i=>!i.taskId).map(item=>({thread:null,item}));
  return [...items,...messages];
}

export function problem(message:string) {
  const key='bot.problem.'+message;
  const label=tr(key);
  return label===key?message:label;
}
