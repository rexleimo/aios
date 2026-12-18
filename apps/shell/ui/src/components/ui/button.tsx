'use client';

// Button — Wild UI 2.2.0 tactile primitive preserving the Console variant/size API.
import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { Button as WildButton, type ButtonProps as WildButtonProps } from 'wild-ui';

import { cn } from '../../lib/cn';

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-rex-sm text-sm font-medium transition-colors motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rex-cyan disabled:pointer-events-none disabled:opacity-50 [&_svg]:size-4 [&_svg]:shrink-0',
  {
    variants: {
      variant: {
        default: 'bg-[var(--rw-action-face,#ffd43b)] text-[var(--rw-action-ink,#111111)] border-2 border-[var(--rw-strong,#111111)] hover:brightness-95',
        secondary: 'bg-rex-panel text-rex-text-body border-2 border-rex-border hover:bg-rex-panel-soft',
        outline: 'bg-transparent text-rex-text-body border-2 border-rex-border hover:bg-rex-panel',
        ghost: 'bg-transparent text-rex-text-muted hover:bg-rex-panel hover:text-rex-text',
        danger: 'bg-rex-danger text-white border-2 border-rex-border hover:bg-rex-danger/90',
      },
      size: {
        default: 'h-9 px-3.5',
        sm: 'h-7 px-2.5 text-xs',
        lg: 'h-10 px-5',
        icon: 'size-8',
      },
    },
    defaultVariants: { variant: 'default', size: 'default' },
  },
);

const WILD_VARIANT_MAP: Record<NonNullable<ButtonProps['variant']>, NonNullable<WildButtonProps['variant']>> = {
  default: 'primary',
  secondary: 'secondary',
  outline: 'outline',
  ghost: 'ghost',
  danger: 'danger',
};

const WILD_SIZE_MAP: Record<NonNullable<ButtonProps['size']>, NonNullable<WildButtonProps['size']>> = {
  default: 'md',
  sm: 'sm',
  lg: 'lg',
  icon: 'icon',
};

const WILD_SIZE_CLASSES: Record<NonNullable<ButtonProps['size']>, string> = {
  default: 'min-h-0 h-9 px-3.5 text-sm',
  sm: 'min-h-0 h-7 px-2.5 text-xs',
  lg: 'min-h-0 h-10 px-5',
  icon: 'min-h-0 min-w-0 size-8 p-0',
};

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant = 'default', size = 'default', asChild = false, ...props }, ref) => {
    const resolvedVariant = variant ?? 'default';
    const resolvedSize = size ?? 'default';
    return (
      <WildButton
        ref={ref}
        asChild={asChild}
        variant={WILD_VARIANT_MAP[resolvedVariant]}
        size={WILD_SIZE_MAP[resolvedSize]}
        className={cn(
          'rounded-rex-sm motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rex-cyan',
          WILD_SIZE_CLASSES[resolvedSize],
          resolvedVariant === 'default' && 'font-semibold',
          className,
        )}
        {...props}
      />
    );
  },
);
Button.displayName = 'Button';

export { buttonVariants };
