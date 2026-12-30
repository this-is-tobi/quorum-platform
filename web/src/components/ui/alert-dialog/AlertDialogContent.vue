<script setup lang="ts">
import type { AlertDialogContentEmits, AlertDialogContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import {
  AlertDialogContent,
  AlertDialogOverlay,
  AlertDialogPortal,
  useForwardPropsEmits,
} from 'reka-ui'
import { cn } from '~/lib/cn'
import { revealFocused } from '~/lib/focus'

defineOptions({
  inheritAttrs: false,
})

const props = defineProps<AlertDialogContentProps & { class?: HTMLAttributes['class'] }>()
const emits = defineEmits<AlertDialogContentEmits>()

const delegatedProps = reactiveOmit(props, 'class')

const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <AlertDialogPortal>
    <AlertDialogOverlay
      data-slot="alert-dialog-overlay"
      class="data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 fixed inset-0 z-50 bg-[#1f232899] dark:bg-[#010409c0] backdrop-blur-xs [@media(prefers-reduced-transparency:reduce)]:backdrop-blur-none"
    />
    <AlertDialogContent
      data-slot="alert-dialog-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'bg-card text-card-foreground data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 fixed top-[50%] left-[50%] z-50 grid max-h-[calc(100dvh-2rem)] w-full max-w-[calc(100%-2rem)] scroll-py-3 overflow-y-auto translate-x-[-50%] translate-y-[-50%] gap-4 rounded-[28px] border border-(--qp-sheet-edge) p-6 shadow-[0_24px_80px_rgb(0_0_0/0.4)] duration-200 sm:max-w-[38.75rem] sm:px-7.5 sm:pt-7 sm:pb-6.5 cramped:max-w-[calc(100%-0.5rem)] cramped:p-3',
          props.class,
        )
      "
      @focusin="revealFocused"
    >
      <slot />
    </AlertDialogContent>
  </AlertDialogPortal>
</template>
