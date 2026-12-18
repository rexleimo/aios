// Panel / Badge / Input / Select / Textarea — the shared shapes every console page uses.
//
// Backed by Wild UI 2.2.0 primitives (`recipe="product"` Classic Neo-Brutalism) while
// preserving the Radix Select single-registry contract and existing Console prop APIs.
import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import * as RadixSelect from '@radix-ui/react-select';
import { Check, ChevronDown } from 'lucide-react';
import {
  Badge as WildBadge,
  Input as WildInput,
  Textarea as WildTextarea,
  type BadgeProps as WildBadgeProps,
} from 'wild-ui';

import { cn } from '../../lib/cn';

export function Panel({ children, className = '' }: { children: React.ReactNode; className?: string }) {
  return (
    <section
      className={cn(
        'rounded-rex-lg border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-paper,var(--color-rex-bg))] shadow-[var(--rw-card-shadow,none)]',
        className,
      )}
    >
      {children}
    </section>
  );
}

const badgeVariants = cva(
  'inline-flex items-center gap-1 rounded-none px-2 py-0.5 text-[11px] font-semibold whitespace-nowrap',
  {
    variants: {
      tone: {
        neutral: 'bg-rex-panel text-rex-text-muted',
        info: 'bg-rex-cyan/10 text-rex-cyan',
        ok: 'bg-rex-green/10 text-rex-green',
        warn: 'bg-rex-orange/10 text-rex-orange',
        danger: 'bg-rex-danger/10 text-rex-danger',
        violet: 'bg-rex-violet/10 text-rex-violet',
      },
    },
    defaultVariants: { tone: 'neutral' },
  },
);

const WILD_BADGE_TONE: Record<NonNullable<BadgeProps['tone']>, NonNullable<WildBadgeProps['tone']>> = {
  neutral: 'neutral',
  info: 'info',
  ok: 'success',
  warn: 'warning',
  danger: 'danger',
  violet: 'info',
};

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

export function Badge({ className, tone = 'neutral', ...props }: BadgeProps) {
  const resolvedTone = tone ?? 'neutral';
  return (
    <WildBadge
      tone={WILD_BADGE_TONE[resolvedTone]}
      className={cn(
        'rounded-none px-2 py-px whitespace-nowrap text-[11px]',
        resolvedTone === 'violet' && 'border-[var(--rw-plot-comparison-ink,var(--color-rex-violet))] text-rex-violet',
        className,
      )}
      {...props}
    />
  );
}

// Input and Select share one field shape so a form reads the same everywhere; `size`
// is the only axis of variation (compact table rows vs full-width forms).
const fieldVariants = cva(
  'min-h-0 w-full min-w-0 rounded-rex-sm border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-field-face,var(--color-rex-bg))] text-[var(--rw-ink,var(--color-rex-text))] placeholder:text-rex-text-soft focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-rex-cyan disabled:pointer-events-none disabled:opacity-50',
  {
    variants: {
      size: {
        default: 'h-9 px-3 text-sm',
        sm: 'h-8 px-2.5 text-xs',
      },
    },
    defaultVariants: { size: 'default' },
  },
);

export interface InputProps
  extends Omit<React.InputHTMLAttributes<HTMLInputElement>, 'size'>,
    VariantProps<typeof fieldVariants> {}

export const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({ className, size, ...props }, ref) => (
    <WildInput ref={ref} className={cn(fieldVariants({ size }), className)} {...props} />
  ),
);
Input.displayName = 'Input';

export interface SelectOption {
  value: string;
  label: string;
}

export interface SelectProps {
  value: string;
  onValueChange: (value: string) => void;
  options: SelectOption[];
  placeholder?: string;
  size?: 'default' | 'sm';
  className?: string;
  disabled?: boolean;
  'aria-label'?: string;
}

// Radix reserves the empty string for clearing; our forms use it as an explicit "automatic" choice.
const EMPTY_SELECT_VALUE = '__rex_empty_option__';

export const Select = ({ value, onValueChange, options, placeholder, size = 'default', className, disabled, 'aria-label': ariaLabel }: SelectProps) => (
  <RadixSelect.Root disabled={disabled} value={value || EMPTY_SELECT_VALUE} onValueChange={(next) => onValueChange(next === EMPTY_SELECT_VALUE ? '' : next)}>
    <RadixSelect.Trigger
      aria-label={ariaLabel}
      className={cn(
        fieldVariants({ size }),
        'flex items-center justify-between gap-2 text-left',
        className,
      )}
    >
      {/* Select.Value intentionally ignores className; its wrapper owns truncation. */}
      <span className="min-w-0 flex-1 truncate">
        <RadixSelect.Value placeholder={placeholder || 'Select…'} />
      </span>
      <RadixSelect.Icon className="shrink-0">
        <ChevronDown size={12} className="text-rex-text-muted" />
      </RadixSelect.Icon>
    </RadixSelect.Trigger>
    <RadixSelect.Portal>
      <RadixSelect.Content
        className="z-50 w-[var(--radix-select-trigger-width)] min-w-[8rem] max-w-[calc(100vw-2rem)] overflow-hidden rounded-rex-sm border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-paper,var(--color-rex-bg))] shadow-[var(--rw-overlay-shadow,none)]"
        position="popper"
        sideOffset={4}
      >
        <RadixSelect.Viewport className="max-h-[min(20rem,var(--radix-select-content-available-height))] overflow-y-auto p-1">
          {options.map((opt) => (
            <RadixSelect.Item
              key={opt.value}
              value={opt.value || EMPTY_SELECT_VALUE}
              className="relative flex cursor-pointer select-none items-center rounded-none px-2 py-1.5 text-xs text-rex-text outline-none data-[highlighted]:bg-[var(--rw-selection,var(--color-rex-panel-strong))] data-[highlighted]:text-[var(--rw-selection-ink,var(--color-rex-text))] data-[state=checked]:font-bold"
            >
              <span className="min-w-0 flex-1 truncate">
                <RadixSelect.ItemText>{opt.label}</RadixSelect.ItemText>
              </span>
              <RadixSelect.ItemIndicator className="ml-2 shrink-0">
                <Check size={12} />
              </RadixSelect.ItemIndicator>
            </RadixSelect.Item>
          ))}
        </RadixSelect.Viewport>
      </RadixSelect.Content>
    </RadixSelect.Portal>
  </RadixSelect.Root>
);
Select.displayName = 'Select';

// Textarea shares the same field surface; its height comes from `rows`, not a `size` axis.
export const Textarea = React.forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(
  ({ className, ...props }, ref) => (
    <WildTextarea ref={ref} className={cn(fieldVariants(), 'h-auto py-3', className)} {...props} />
  ),
);
Textarea.displayName = 'Textarea';
