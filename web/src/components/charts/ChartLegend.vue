<script setup lang="ts">
import type { LegendEntry } from './types'
import ShownText from '~/components/ShownText.vue'

/** A legend (Decision 14): a swatch and the words, one entry for each mark. */
defineProps<{ entries: LegendEntry[] }>()
</script>

<template>
  <ul class="qp-legend mb-3.5 flex flex-wrap gap-x-4 gap-y-1.5 text-xs/4 text-muted-foreground">
    <li v-for="entry in entries" :key="`${entry.mark}-${entry.label}`" class="inline-flex items-center gap-1.5">
      <span class="qp-sw" :class="`qp-sw-${entry.mark}`" aria-hidden="true" />
      <ShownText :text="entry.label" />
    </li>
  </ul>
</template>
