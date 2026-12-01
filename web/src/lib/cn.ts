import type { ClassValue } from 'clsx'
import { clsx } from 'clsx'
import { twMerge } from 'tailwind-merge'

/**
 * Merge class values with Tailwind-aware conflict resolution.
 *
 * `clsx` handles conditional and array inputs, and `tailwind-merge` drops the
 * utilities a later one overrides, so a caller can override a component's
 * defaults: `cn('p-2', 'p-4')` is `'p-4'`. Every vendored primitive of
 * `components/ui` builds its class list through it.
 */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs))
}
