<script setup lang="ts">
import type { Bus } from '~/composables/useWires'

/**
 * A team's wires, as `useBus` measured them, drawn over its two sheets. They say nothing the two headings do not, so they are
 * `aria-hidden`.
 */
defineProps<{ bus: Bus }>()
</script>

<template>
  <svg v-if="bus.paths.length > 0" data-wires class="qp-glyph pointer-events-none absolute inset-0 size-full overflow-visible" aria-hidden="true">
    <path v-for="(path, at) in bus.paths" :key="at" :d="path" class="fill-none stroke-input stroke-2 forced-colors:stroke-[CanvasText]" stroke-linecap="round" />
    <circle v-for="(ring, at) in bus.rings" :key="at" :cx="ring.x" :cy="ring.y" r="6" class="fill-card stroke-input stroke-2 forced-colors:fill-[Canvas] forced-colors:stroke-[CanvasText]" />
  </svg>
</template>
