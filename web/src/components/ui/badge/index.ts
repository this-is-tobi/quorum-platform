// Vendored from shadcn-vue v2.9.0 (39cb0b277f009e47de2dc62c4217755fb9a27eec), new-york-v4; changes: a pill of 13px with a 1.5px edge and no focus halo; the variants `judgement`, whose words keep the text colour beside a mark that draws its own, and `status`, with a `tone` prop (`badgeTones`) that colours its icon; a destructive badge that is a link darkens under the pointer in the dark themes, as the button's does, where the kit's `hover:bg-destructive/90` lightens it under the contrast.
import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Badge } from './Badge.vue'

export const badgeVariants = cva(
  'inline-flex items-center justify-center rounded-full border-[1.5px] px-2.5 py-px text-[0.8125rem] font-semibold w-fit whitespace-nowrap shrink-0 gap-1.5 [&>svg]:pointer-events-none aria-invalid:border-destructive transition-colors overflow-hidden',
  {
    variants: {
      variant: {
        default:
          'border-transparent bg-primary text-primary-foreground [a&]:hover:bg-primary/90 [&>svg]:size-3',
        secondary:
          'border-transparent bg-secondary text-secondary-foreground [a&]:hover:bg-secondary/90 [&>svg]:size-3',
        destructive:
         'border-transparent bg-destructive text-white [a&]:hover:bg-destructive/90 dark:bg-destructive/60 dark:[a&]:hover:bg-destructive/50 [&>svg]:size-3',
        outline:
          'border-input text-foreground [a&]:hover:bg-accent [a&]:hover:text-accent-foreground [&>svg]:size-3',
        judgement:
          'border-input text-foreground [&>svg]:size-3.5',
        status:
          'border-input text-foreground [&>svg]:size-3',
      },
    },
    defaultVariants: {
      variant: 'default',
    },
  },
)
export type BadgeVariants = VariantProps<typeof badgeVariants>

/** The colour of the icon of a status badge: the words keep the text colour. */
export const badgeTones = {
  warning: '[&>svg]:text-(--qp-undecided)',
  critical: '[&>svg]:text-(--qp-true)',
} as const
/** A tone a badge colours its icon with. */
export type BadgeTone = keyof typeof badgeTones
