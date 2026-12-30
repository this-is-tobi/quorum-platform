<script setup lang="ts">
import { computed } from 'vue'
import { inRem } from '~/lib/rem'

/**
 * How far a run can be relied on, as a shape: a disc with a check for one read whole, a triangle for one with gaps,
 * a ring for one stored and not read, a disc with a cross for one refused. A step that is done takes the disc with a
 * check too. It is `aria-hidden`: the words beside it say which.
 */
const props = withDefaults(defineProps<{ state: 'whole' | 'gaps' | 'unread' | 'refused', size?: number }>(), { size: 18 })

const side = computed(() => inRem(props.size))

const colours = {
  whole: 'text-(--qp-good)',
  gaps: 'text-(--qp-undecided)',
  unread: 'text-muted-foreground',
  refused: 'text-(--qp-true)',
}

// The sign stands on a filled shape, so it takes the colour made to be read on one.
const sign = 'stroke-(--qp-on) forced-colors:stroke-[Canvas]'
</script>

<template>
  <svg class="qp-glyph shrink-0 forced-colors:text-[CanvasText]" :class="colours[state]" :width="side" :height="side" viewBox="0 0 18 18" aria-hidden="true">
    <template v-if="state === 'gaps'">
      <path d="M9 1.2L17.4 16H.6z" fill="currentColor" />
      <path d="M9 6.2v4.6M9 12.4v1.8" fill="none" :class="sign" stroke-width="2" />
    </template>
    <circle v-else-if="state === 'unread'" cx="9" cy="9" r="7.6" fill="none" stroke="currentColor" stroke-width="2.8" />
    <template v-else>
      <circle cx="9" cy="9" r="9" fill="currentColor" />
      <path v-if="state === 'whole'" d="M5 9.3l2.8 2.8L13 6.7" fill="none" :class="sign" stroke-width="2" />
      <path v-else d="M5.6 5.6l6.8 6.8M12.4 5.6l-6.8 6.8" fill="none" :class="sign" stroke-width="2" />
    </template>
  </svg>
</template>
