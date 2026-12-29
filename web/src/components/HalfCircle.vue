<script setup lang="ts">
import type { Seating } from '~/lib/seats'
import { judgementColours } from './marks/colours'
import StateShape from './marks/StateShape.vue'

/**
 * Findings as seats in a half circle, one image with a name, in which nothing takes the focus: what is clicked is the
 * `SeatKey` beside it. The name is the wrapper's, and the svg is hidden from a reader and carries the class by which
 * the app's own drawings are told from one a result's text could make. It fills its place, in the proportions of its
 * room, and the `caption` slot lies over the foot of it.
 */
defineProps<{ seating: Seating, label: string }>()
</script>

<template>
  <figure class="relative">
    <div role="img" :aria-label="label">
      <svg class="qp-glyph block h-auto w-full" :viewBox="`0 0 ${seating.width} ${seating.height}`" aria-hidden="true">
        <template v-for="(seat, at) in seating.seats" :key="at">
          <g v-if="seat.judgement === 'free'" class="text-(--input) forced-colors:text-[GrayText]">
            <circle :cx="seat.x" :cy="seat.y" :r="seating.radius * 85 / 100" fill="none" stroke="currentColor" :stroke-width="seating.radius * 22 / 100" />
          </g>
          <g v-else class="forced-colors:text-[CanvasText]" :class="judgementColours[seat.judgement]">
            <StateShape :kind="seat.judgement" :x="seat.x" :y="seat.y" :radius="seating.radius" />
          </g>
        </template>
      </svg>
    </div>
    <figcaption v-if="$slots.caption" class="absolute inset-x-0 bottom-0 text-center">
      <slot name="caption" />
    </figcaption>
  </figure>
</template>
