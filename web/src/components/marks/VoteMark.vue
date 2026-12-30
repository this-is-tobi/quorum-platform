<script setup lang="ts">
import { computed } from 'vue'
import { inRem } from '~/lib/rem'

/**
 * One lens's vote as a shape: a disc for a vote that keeps, a ring for one that rejects, a struck ring for one that
 * failed. A vote is no judgement, so it wears the text colour, quiet for one that gave no answer; its stroke leans
 * the other way from a false judgement's, so that the colour is not all that tells the two apart. It is
 * `aria-hidden`: the words beside it carry the vote.
 */
const props = withDefaults(defineProps<{ kind: 'keep' | 'reject' | 'failed', size?: number }>(), { size: 18 })

const side = computed(() => inRem(props.size))
</script>

<template>
  <svg class="qp-glyph shrink-0 forced-colors:text-[CanvasText]" :class="kind === 'failed' ? 'text-muted-foreground' : 'text-foreground'" :width="side" :height="side" viewBox="0 0 20 20" aria-hidden="true">
    <circle v-if="kind === 'keep'" cx="10" cy="10" r="10" fill="currentColor" />
    <template v-else>
      <circle cx="10" cy="10" r="8.5" fill="none" stroke="currentColor" stroke-width="3" />
      <path v-if="kind === 'failed'" d="M5 5L15 15" stroke="currentColor" stroke-width="3" />
    </template>
  </svg>
</template>
