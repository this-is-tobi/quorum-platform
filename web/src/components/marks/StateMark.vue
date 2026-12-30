<script setup lang="ts">
import { computed } from 'vue'
import { inRem } from '~/lib/rem'
import { judgementColours } from './colours'
import StateShape from './StateShape.vue'

/**
 * A judgement as a shape: a ring for undecided, a disc for true, a ring with a dot for not exploitable and a struck
 * ring for false, so that the four are told apart without their colours. It is `aria-hidden`: the words beside it
 * carry the judgement. A judgement a later version adds is drawn as undecided. An svg that sets its own colour keeps
 * it under forced colours, so each mark names `CanvasText` there: the person's palette, not the page's.
 */
const props = withDefaults(defineProps<{ judgement: string, size?: number }>(), { size: 18 })

const side = computed(() => inRem(props.size))

const kind = computed(() => (Object.hasOwn(judgementColours, props.judgement) ? props.judgement : 'undecided') as keyof typeof judgementColours)
</script>

<template>
  <svg class="qp-glyph shrink-0 forced-colors:text-[CanvasText]" :class="judgementColours[kind]" :width="side" :height="side" viewBox="0 0 20 20" aria-hidden="true">
    <StateShape :kind="kind" :x="10" :y="10" :radius="10" />
  </svg>
</template>
