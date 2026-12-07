<script setup lang="ts">
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import { useTemplateRef } from 'vue'
import { cn } from '~/lib/cn'

/**
 * A popover composed from Reka UI's parts: the one element of the `trigger` slot opens it, its
 * `open` model says whether it is, and Escape or a click outside closes it. The panel takes the
 * focus when it opens, so that the keys of what it holds act at once, and hands the keys typed
 * in it to its owner as `keydown`. `label` names the dialog for a screen reader, in place of its trigger. When it closes the
 * focus goes back to the trigger, unless its owner says where with `restoreFocus`.
 */
const props = defineProps<{
  label: string
  class?: string
  restoreFocus?: () => void
}>()

const emit = defineEmits<{ keydown: [event: KeyboardEvent] }>()

const open = defineModel<boolean>('open', { default: false })
const panel = useTemplateRef<HTMLElement>('panel')

function closed(event: Event) {
  if (props.restoreFocus) {
    event.preventDefault()
    props.restoreFocus()
  }
}

// Reka names its content by the trigger (`aria-labelledby`), which wins over `aria-label` and has a dialog read
// as `f false` where its heading says `Why false?`. A caller's `aria-labelledby` loses the merge, so the
// attribute is taken off once the panel is open and the label names it.
function opened(event: Event) {
  event.preventDefault()
  panel.value?.closest('[role="dialog"]')?.removeAttribute('aria-labelledby')
  panel.value?.focus()
}
</script>

<template>
  <PopoverRoot v-model:open="open">
    <PopoverTrigger as-child>
      <slot name="trigger" />
    </PopoverTrigger>
    <PopoverPortal>
      <PopoverContent
        align="start"
        :side-offset="4"
        :aria-label="props.label"
        :class="cn('z-30 w-[min(90vw,30rem)] rounded-lg border border-border bg-popover p-3 text-popover-foreground shadow-lg', props.class)"
        @open-auto-focus="opened"
        @close-auto-focus="closed"
      >
        <div ref="panel" tabindex="-1" class="outline-none" @keydown="emit('keydown', $event)">
          <slot />
        </div>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
