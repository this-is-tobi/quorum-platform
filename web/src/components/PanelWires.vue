<script setup lang="ts">
import type { Wire } from '~/composables/useWires'
import type { VoteLine } from '~/lib/words/finding'
import { computed } from 'vue'
import { voteKind } from '~/lib/words/finding'

/**
 * The wires `useWires` measured, drawn over the desk: a vote that keeps has a full line, one that rejects a dashed one, and one
 * that failed none, so `wires` are those of the votes that did not fail, in order. They say nothing the panel's words do not, so
 * they are `aria-hidden`.
 */
const props = defineProps<{ wires: Wire[], votes: VoteLine[] }>()

const kinds = computed(() => props.votes.map(vote => voteKind(vote.answer)).filter(kind => kind !== 'failed'))
</script>

<template>
  <svg v-if="wires.length > 0" data-wires class="qp-glyph pointer-events-none absolute inset-0 size-full overflow-visible" aria-hidden="true">
    <path
      v-for="(wire, at) in wires"
      :key="at"
      :d="wire.d"
      class="fill-none stroke-input stroke-2 forced-colors:stroke-[CanvasText]"
      stroke-linecap="round"
      :stroke-dasharray="kinds[at] === 'reject' ? '2 5' : undefined"
    />
    <circle :cx="wires[0]!.end.x" :cy="wires[0]!.end.y" r="6" class="fill-card stroke-input stroke-2 forced-colors:fill-[Canvas] forced-colors:stroke-[CanvasText]" />
  </svg>
</template>
