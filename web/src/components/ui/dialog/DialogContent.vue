<script setup lang="ts">
import type { DialogContentEmits, DialogContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { X } from '@lucide/vue'
import { reactiveOmit } from '@vueuse/core'
import {
  DialogClose,
  DialogContent,
  DialogPortal,
  useForwardPropsEmits,
} from 'reka-ui'
import { cn } from '~/lib/cn'
import { revealFocused } from '~/lib/focus'
import { keepForToast } from '~/lib/toast-press'
import DialogOverlay from './DialogOverlay.vue'

defineOptions({
  inheritAttrs: false,
})

const props = withDefaults(defineProps<DialogContentProps & { class?: HTMLAttributes['class'], showCloseButton?: boolean }>(), {
  showCloseButton: true,
})
const emits = defineEmits<DialogContentEmits>()

const delegatedProps = reactiveOmit(props, 'class')

const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <DialogPortal>
    <DialogOverlay />
    <DialogContent
      data-slot="dialog-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'bg-card text-card-foreground data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 fixed top-[50%] left-[50%] z-50 grid max-h-[calc(100dvh-2rem)] w-full max-w-[calc(100%-2rem)] scroll-py-3 overflow-y-auto translate-x-[-50%] translate-y-[-50%] gap-4 rounded-[28px] border border-(--qp-sheet-edge) p-6 shadow-[0_24px_80px_rgb(0_0_0/0.4)] duration-200 sm:max-w-[38.75rem] sm:px-7.5 sm:pt-7 sm:pb-6.5 cramped:max-w-[calc(100%-0.5rem)] cramped:p-3',
          props.class,
        )"
      @focusin="revealFocused"
      @interact-outside="keepForToast"
    >
      <slot />

      <DialogClose
        v-if="showCloseButton"
        data-slot="dialog-close"
        class="text-muted-foreground hover:bg-muted hover:text-foreground absolute top-5.25 right-4 inline-flex size-8 items-center justify-center rounded-full transition-colors sm:top-6.5 sm:right-5.5 md:top-7 cramped:top-2.25 cramped:right-2 disabled:pointer-events-none [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4"
      >
        <X />
        <span class="sr-only">Close</span>
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>
