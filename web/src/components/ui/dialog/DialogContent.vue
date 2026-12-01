<script setup lang="ts">
import { DialogClose, DialogContent, DialogOverlay, DialogPortal } from 'reka-ui'
import { cn } from '~/lib/cn'

/** The dialog's panel over its overlay, with a button that closes it. The attributes that are not props go to the panel. */
defineOptions({ inheritAttrs: false })

const props = defineProps<{ class?: string }>()
</script>

<template>
  <DialogPortal>
    <DialogOverlay class="fixed inset-0 z-30 bg-black/40" />
    <DialogContent
      v-bind="$attrs"
      :class="cn('fixed top-1/2 left-1/2 z-40 max-h-[85vh] w-[min(90vw,44rem)] -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded border border-border bg-bg p-4 shadow-lg', props.class)"
    >
      <slot />
      <DialogClose class="absolute top-4 right-4 h-8 min-w-8 rounded border border-border px-2 text-sm">
        Close
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>
