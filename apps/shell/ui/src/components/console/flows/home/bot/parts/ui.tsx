import type { ButtonHTMLAttributes, ReactNode } from 'react';
import { Check, CircleAlert, CircleDashed, LoaderCircle, Pause, ShieldAlert, X } from 'lucide-react';
import { busy, stageLabel, type Stage } from '../state';

export const focus = 'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rex-cyan disabled:cursor-not-allowed disabled:opacity-45';
export const input = 'w-full min-w-0 border border-rex-border bg-rex-bg px-3 py-2 text-sm ' + focus;
export const muted = 'text-xs leading-5 text-rex-text-muted';
export const yellow = 'bg-[var(--rw-accent,#ffd43b)] text-[var(--rw-on-accent,#111111)]';
const button = {
  primary: yellow + ' border-2 border-rex-border font-bold shadow-[2px_2px_0_var(--color-rex-border)] hover:brightness-95',
  plain: 'border border-rex-border bg-rex-bg hover:bg-rex-panel',
  quiet: 'hover:bg-rex-panel text-rex-text-muted hover:text-rex-text',
  dark: 'bg-rex-text text-rex-bg hover:opacity-85',
};
export function Btn({ tone = 'quiet', className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { tone?: keyof typeof button }) {
  return <button type="button" className={'inline-flex cursor-pointer items-center justify-center gap-1.5 px-2.5 py-1.5 text-xs leading-5 font-medium active:translate-y-px ' + focus + ' ' + button[tone] + ' ' + className} {...props} />;
}
export function IconBtn({ label, children, ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { label: string; children: ReactNode }) {
  return <button type="button" title={label} aria-label={label} className={'inline-grid size-8 shrink-0 cursor-pointer place-items-center text-rex-text-muted hover:bg-rex-panel hover:text-rex-text ' + focus} {...props}>{children}</button>;
}

export function StageIcon({ stage, size = 15 }: {stage: Stage; size?: number}) {
  if (busy(stage)) return <LoaderCircle size={size} className="shrink-0 text-rex-cyan motion-safe:animate-spin" />;
  const Icon = { needs_you: ShieldAlert, completed: Check, failed: CircleAlert, paused: Pause, cancelled: X }[stage as 'needs_you' | 'completed' | 'failed' | 'paused' | 'cancelled'] ?? CircleDashed;
  return <Icon size={size} strokeWidth={2.3} className={'shrink-0 ' + (stage === 'completed' ? 'text-rex-green' : stage === 'needs_you' ? 'text-rex-orange' : stage === 'paused' ? 'text-rex-text-muted' : 'text-rex-danger')} />;
}
export function Status({ stage }: {stage: Stage}) {
  return <span className="inline-flex shrink-0 items-center gap-1 text-xs font-semibold"><StageIcon stage={stage} />{stageLabel(stage)}</span>;
}
export function Logo({ worker }: {worker?: string}) {
  return worker ? <img src={worker === 'claude' ? '/icons/claude.svg' : '/icons/codex.svg'} alt="" className="size-[18px] shrink-0 bg-white p-px" /> :
    <img src="/aios-mark.png" alt="" width={32} height={32} className="size-8 shrink-0 border border-rex-border" />;
}
