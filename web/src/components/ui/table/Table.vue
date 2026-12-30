<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '~/lib/cn'

const props = defineProps<{
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <!-- The box clips what a link draws outside itself: it keeps the focus ring's room (3px, 2px away) around the table,
       and takes it back in its margin, so that no word and no rule moves. -->
  <div data-slot="table-container" class="relative -m-[5px] w-[calc(100%+10px)] overflow-auto p-[5px]">
    <table data-slot="table" :class="cn('w-full caption-bottom text-sm', props.class)">
      <slot />
    </table>
  </div>
</template>
