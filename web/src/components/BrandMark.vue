<script setup lang="ts">
import { cn } from '~/lib/cn'

/**
 * The platform's mark: three seats, two taken and the last still to be taken, a ring in the colour
 * of what is undecided, as a quorum has some votes in and one yet to come. It sits beside the words
 * `quorum-platform`, so it is hidden from a screen reader.
 */
const props = defineProps<{ class?: string }>()
</script>

<template>
  <svg
    aria-hidden="true"
    viewBox="0 0 30 18"
    :class="cn('qp-glyph h-4.5 w-7.5 shrink-0 text-foreground', props.class)"
  >
    <circle cx="4.5" cy="13" r="3.6" class="fill-current" />
    <circle cx="15" cy="5" r="3.6" class="fill-current" />
    <circle cx="25.5" cy="13" r="2.8" stroke-width="2" class="fill-none stroke-(--qp-undecided) forced-colors:stroke-current" />
  </svg>
</template>
