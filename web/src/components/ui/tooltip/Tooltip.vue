<script setup lang="ts">
import {
  TooltipArrow,
  TooltipContent,
  TooltipPortal,
  TooltipProvider,
  TooltipRoot,
  TooltipTrigger,
} from 'reka-ui'
import { cn } from '~/lib/cn'

/**
 * A tooltip with `text` on the one element of its slot, which is its trigger,
 * so the element should be one a keyboard reaches: a button or a link.
 */
const props = withDefaults(defineProps<{
  text: string
  side?: 'top' | 'right' | 'bottom' | 'left'
  class?: string
}>(), { side: 'bottom' })
</script>

<template>
  <TooltipProvider :delay-duration="300">
    <TooltipRoot>
      <TooltipTrigger as-child>
        <slot />
      </TooltipTrigger>
      <TooltipPortal>
        <TooltipContent
          :side="props.side"
          :side-offset="4"
          :class="cn('z-20 rounded border border-border bg-surface px-2 py-1 text-sm shadow', props.class)"
        >
          {{ props.text }}
          <TooltipArrow class="fill-border" />
        </TooltipContent>
      </TooltipPortal>
    </TooltipRoot>
  </TooltipProvider>
</template>
