<script setup lang="ts">
import type { Judged } from '~/lib/seats'
import { computed } from 'vue'

/**
 * A judgement's shape around a centre, in the current colour: a ring for undecided, a disc for true, a ring with a dot
 * for not exploitable and a struck ring for false. `StateMark` draws it in a box of its own and `HalfCircle` draws one a
 * seat, so a mark and a seat cannot come to differ.
 */
const props = defineProps<{ kind: Judged, x: number, y: number, radius: number }>()

// Shares of the radius, multiplied before they are divided so that a mark's radius of 10 gives 3 and 3.6 exactly.
const stroke = computed(() => props.radius * 3 / 10)
const dot = computed(() => props.radius * 36 / 100)
const reach = computed(() => props.radius / 2)
</script>

<template>
  <circle v-if="kind === 'true'" :cx="x" :cy="y" :r="radius" fill="currentColor" />
  <template v-else>
    <circle :cx="x" :cy="y" :r="radius - stroke / 2" fill="none" stroke="currentColor" :stroke-width="stroke" />
    <circle v-if="kind === 'not-exploitable'" :cx="x" :cy="y" :r="dot" fill="currentColor" />
    <path v-else-if="kind === 'false'" :d="`M${x - reach} ${y + reach}L${x + reach} ${y - reach}`" stroke="currentColor" :stroke-width="stroke" />
  </template>
</template>
