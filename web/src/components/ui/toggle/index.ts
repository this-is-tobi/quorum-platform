// Vendored from shadcn-vue v2.9.0 (39cb0b277f009e47de2dc62c4217755fb9a27eec), new-york-v4; changes: a quiet pill with no shadow or focus halo, the pressed one told by its weight and, when outlined, its edge instead of a fill, which in the dark themes is darker than the sheet around it; under forced colours the pressed one alone has an edge, in `Highlight`; `sm` is 28px high.
import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Toggle } from './Toggle.vue'

export const toggleVariants = cva(
  'inline-flex items-center justify-center gap-2 rounded-full border-[1.5px] border-transparent text-sm font-medium text-muted-foreground hover:text-foreground disabled:pointer-events-none disabled:opacity-50 data-[state=on]:font-[650] data-[state=on]:text-foreground forced-colors:border-[Canvas] forced-colors:data-[state=on]:border-[Highlight] [&_svg]:pointer-events-none [&_svg:not([class*=\'size-\'])]:size-4 [&_svg]:shrink-0 transition-colors aria-invalid:border-destructive whitespace-nowrap',
  {
    variants: {
      variant: {
        default: '',
        outline: 'data-[state=on]:border-input',
      },
      size: {
        default: 'h-9 px-3 min-w-9',
        sm: 'h-7 px-3 min-w-7',
        lg: 'h-10 px-3.5 min-w-10',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
)

export type ToggleVariants = VariantProps<typeof toggleVariants>
