import { cn } from '~/lib/cn'

/** How a button looks: the accent for the one action of a page, the border alone for the rest. */
export type ButtonVariant = 'primary' | 'secondary'

/**
 * The classes of a button, which a link that acts as one wears too. A target is at
 * least 24 by 24 CSS pixels, and it keeps the focus ring the stylesheet draws.
 */
export function buttonClass(variant: ButtonVariant = 'secondary', extra?: string): string {
  return cn(
    'inline-flex h-8 min-w-8 items-center justify-center rounded border px-3 text-sm disabled:cursor-not-allowed disabled:opacity-50',
    variant === 'primary' ? 'border-accent bg-accent text-bg' : 'border-border bg-surface text-text',
    extra,
  )
}
