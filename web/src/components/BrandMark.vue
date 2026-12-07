<script setup lang="ts">
import { cn } from '~/lib/cn'

/**
 * The platform's mark: three dots on the primary colour, the last an outline, as a quorum of votes
 * has some in and one yet to come. It sits beside the words `quorum-platform`, so it is hidden from
 * a screen reader.
 */
const props = defineProps<{ class?: string }>()
</script>

<template>
  <span
    aria-hidden="true"
    :class="cn('inline-flex size-5.5 shrink-0 items-center justify-center gap-0.5 rounded-md bg-primary', props.class)"
  >
    <span class="size-1 rounded-full bg-primary-foreground" />
    <span class="size-1 rounded-full bg-primary-foreground" />
    <span class="size-1 rounded-full ring-1 ring-primary-foreground ring-inset" />
  </span>
</template>
