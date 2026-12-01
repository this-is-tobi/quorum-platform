<script setup lang="ts">
import { DialogDescription } from 'reka-ui'
import { cn } from '~/lib/cn'

/** The dialog's description, which a screen reader reads after its name. */
const props = defineProps<{ class?: string }>()
</script>

<template>
  <DialogDescription :class="cn('mt-1 text-sm text-muted', props.class)">
    <slot />
  </DialogDescription>
</template>
