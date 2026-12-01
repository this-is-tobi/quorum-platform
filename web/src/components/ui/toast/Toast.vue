<script setup lang="ts">
import { ToastProvider, ToastRoot, ToastTitle, ToastViewport } from 'reka-ui'
import { cn } from '~/lib/cn'

/**
 * A toast host with its viewport at the bottom right, showing `text` while its
 * `open` model is true, and closing itself after a few seconds. Reka UI announces
 * each toast to a screen reader in a live region of its own.
 */
const props = defineProps<{
  text: string
  class?: string
}>()

const open = defineModel<boolean>('open', { default: false })
</script>

<template>
  <ToastProvider>
    <ToastRoot v-model:open="open" :class="cn('rounded border border-border bg-surface px-3 py-2 text-sm shadow', props.class)">
      <ToastTitle>{{ props.text }}</ToastTitle>
    </ToastRoot>
    <ToastViewport class="fixed right-4 bottom-4 z-50 m-0 flex w-80 max-w-[calc(100vw-2rem)] list-none flex-col gap-2 p-0 outline-none" />
  </ToastProvider>
</template>
