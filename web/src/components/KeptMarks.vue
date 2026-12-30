<script setup lang="ts">
import { computed } from 'vue'
import { drawsSeats } from '~/components/charts/scale'

/**
 * What a profile kept, as a shape beside its figure: a seat for each finding while every profile of the result can be
 * counted by eye, else, for each that kept any, a bar as long as its share of the most that one kept, on a track as
 * long as a full row of seats. The figure beside says it, so this is `aria-hidden`.
 */
const props = defineProps<{ kept: number, all: readonly number[] }>()

const seated = computed(() => drawsSeats(props.all))
const width = computed(() => `${props.kept / Math.max(...props.all) * 100}%`)
</script>

<template>
  <span v-if="kept > 0 && seated" aria-hidden="true" class="flex flex-wrap gap-0.75">
    <span v-for="seat in kept" :key="seat" data-seat class="qp-run-seen size-3 rounded-full" />
  </span>
  <span v-else-if="kept > 0" aria-hidden="true" class="w-51.75 max-w-full">
    <span data-bar class="qp-run-seen block h-3 min-w-1.5 rounded-[3px]" :style="{ width }" />
  </span>
</template>
