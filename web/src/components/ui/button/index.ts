// Vendored from shadcn-vue v2.9.0 (39cb0b277f009e47de2dc62c4217755fb9a27eec), new-york-v4; changes: a button that is no link and names no type is type="button", so that inside a form it submits only when it says type="submit"; a `busy` prop and an `aria-disabled` button look disabled and ignore a press while keeping the focus, which `disabled` drops to `body` in every engine; every variant is a pill with no shadow and no focus halo, the app's one focus outline being its cue; `default` is filled in the text colour, `outline` has a 1.5px edge in it, `destructive` draws its edge and words in `--destructive` with no red fill, under white text of which the dark themes read under 4.5:1; `link` is in the link's colour; no `secondary` variant; an outline button has no fill of `--input` in the dark themes, where muted and coloured words on it read under 4.5:1; the sizes are larger, the default 44px, and `xl` is 52px, its words wrapping rather than being cut; where the window is cramped (`cramped:`) every size wraps its words and grows with them, its corners and side room smaller; a small button is in 600, the others in 650.
import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Button } from './Button.vue'

export const buttonVariants = cva(
  'inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-full text-sm font-[650] transition-all disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg:not([class*=\'size-\'])]:size-4 shrink-0 [&_svg]:shrink-0 aria-invalid:border-destructive cramped:max-w-full cramped:shrink cramped:rounded-2xl cramped:text-center cramped:whitespace-normal',
  {
    variants: {
      variant: {
        default:
          'border-[1.5px] border-primary bg-primary text-primary-foreground hover:border-link hover:bg-link hover:text-(--qp-on)',
        destructive:
          'border-[1.5px] border-destructive bg-transparent text-destructive hover:bg-muted',
        outline:
          'border-[1.5px] border-foreground bg-transparent text-foreground hover:bg-accent hover:text-accent-foreground',
        ghost:
          'hover:bg-accent hover:text-accent-foreground',
        link: 'text-link underline-offset-4 hover:underline',
      },
      size: {
        default: 'h-11 px-4.75 text-[0.9375rem] has-[>svg]:px-4 cramped:h-auto cramped:min-h-11 cramped:px-3 cramped:py-2',
        xs: 'h-6 gap-1 px-2 text-xs has-[>svg]:px-1.5 [&_svg:not([class*=\'size-\'])]:size-3 cramped:h-auto cramped:min-h-6',
        sm: 'h-8 gap-1.5 px-3.5 font-semibold has-[>svg]:px-3 cramped:h-auto cramped:min-h-8 cramped:px-2.5 cramped:py-1',
        lg: 'h-12 px-6 text-[0.9375rem] has-[>svg]:px-5 cramped:h-auto cramped:min-h-12 cramped:px-3 cramped:py-2',
        xl: 'min-h-13 px-[1.6875rem] py-2 text-base whitespace-normal text-center has-[>svg]:px-5 cramped:px-3',
        icon: 'size-11',
        'icon-xs': 'size-6 [&_svg:not([class*=\'size-\'])]:size-3',
        'icon-sm': 'size-8',
        'icon-lg': 'size-12',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
)
export type ButtonVariants = VariantProps<typeof buttonVariants>
