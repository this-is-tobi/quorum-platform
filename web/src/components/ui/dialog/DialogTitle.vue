<script setup lang="ts">
import { DialogTitle } from 'reka-ui'
import { cn } from '~/lib/cn'

/** The dialog's title, which names it for a screen reader. */
const props = defineProps<{ class?: string }>()
</script>

<template>
  <DialogTitle :class="cn('text-lg font-semibold', props.class)">
    <slot />
  </DialogTitle>
</template>
