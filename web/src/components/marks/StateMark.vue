<script setup lang="ts">
import { computed } from 'vue'

/**
 * A judgement as a shape: a ring for undecided, a disc for true, a ring with a dot for not exploitable and a struck
 * ring for false, so that the four are told apart without their colours. It is `aria-hidden`: the words beside it
 * carry the judgement. A judgement a later version adds is drawn as undecided. An svg that sets its own colour keeps
 * it under forced colours, so each mark names `CanvasText` there: the person's palette, not the page's.
 */
const props = withDefaults(defineProps<{ judgement: string, size?: number }>(), { size: 18 })

const colours = {
  undecided: 'text-(--qp-undecided)',
  true: 'text-(--qp-true)',
  'not-exploitable': 'text-(--qp-not-exploitable)',
  false: 'text-(--qp-false)',
}

const kind = computed(() => (Object.hasOwn(colours, props.judgement) ? props.judgement : 'undecided') as keyof typeof colours)
</script>

<template>
  <svg class="qp-glyph shrink-0 forced-colors:text-[CanvasText]" :class="colours[kind]" :width="size" :height="size" viewBox="0 0 20 20" aria-hidden="true">
    <circle v-if="kind === 'true'" cx="10" cy="10" r="10" fill="currentColor" />
    <template v-else>
      <circle cx="10" cy="10" r="8.5" fill="none" stroke="currentColor" stroke-width="3" />
      <circle v-if="kind === 'not-exploitable'" cx="10" cy="10" r="3.6" fill="currentColor" />
      <path v-else-if="kind === 'false'" d="M5 15L15 5" stroke="currentColor" stroke-width="3" />
    </template>
  </svg>
</template>
