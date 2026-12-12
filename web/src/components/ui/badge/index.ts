// Vendored from shadcn-vue v2.9.0 (39cb0b277f009e47de2dc62c4217755fb9a27eec), new-york-v4; changes: the variants `judgement` and `status`, and a `tone` prop (`badgeTones`) that colours the icon while the words keep the text colour; a destructive badge that is a link darkens under the pointer in the dark themes, as the button's does, where the kit's `hover:bg-destructive/90` lightens it under the contrast.
import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Badge } from './Badge.vue'

export const badgeVariants = cva(
  'inline-flex items-center justify-center rounded-full border px-2 py-0.5 text-xs font-medium w-fit whitespace-nowrap shrink-0 [&>svg]:size-3 gap-1 [&>svg]:pointer-events-none focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-3 aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive transition-[color,box-shadow] overflow-hidden',
  {
    variants: {
      variant: {
        default:
          'border-transparent bg-primary text-primary-foreground [a&]:hover:bg-primary/90',
        secondary:
          'border-transparent bg-secondary text-secondary-foreground [a&]:hover:bg-secondary/90',
        destructive:
         'border-transparent bg-destructive text-white [a&]:hover:bg-destructive/90 focus-visible:ring-destructive/20 dark:focus-visible:ring-destructive/40 dark:bg-destructive/60 dark:[a&]:hover:bg-destructive/50',
        outline:
          'text-foreground [a&]:hover:bg-accent [a&]:hover:text-accent-foreground',
        judgement:
          'text-foreground',
        status:
          'text-foreground',
      },
    },
    defaultVariants: {
      variant: 'default',
    },
  },
)
export type BadgeVariants = VariantProps<typeof badgeVariants>

/**
 * The colour of the icon of a judgement or a status badge: the words keep the text colour. A table and not a cva
 * variant, since cva reads the keys `true` and `false` as a boolean variant, which a tone is not.
 */
export const badgeTones = {
  undecided: '[&>svg]:text-(--qp-undecided)',
  true: '[&>svg]:text-(--qp-true)',
  'not-exploitable': '[&>svg]:text-(--qp-not-exploitable)',
  false: '[&>svg]:text-(--qp-false)',
  warning: '[&>svg]:text-(--qp-status-warning)',
  critical: '[&>svg]:text-(--qp-status-critical)',
} as const
/** A tone a badge colours its icon with. */
export type BadgeTone = keyof typeof badgeTones
