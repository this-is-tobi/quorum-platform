<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '~/lib/cn'

const props = defineProps<{
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    data-slot="empty"
    :class="cn(
      'qp-sheet flex min-w-0 flex-1 flex-col items-center justify-center gap-4 text-balance px-7 pt-[3.25rem] pb-12 text-center',
      props.class,
    )"
  >
    <slot />
  </div>
</template>
