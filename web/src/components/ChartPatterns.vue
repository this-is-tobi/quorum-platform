<script setup lang="ts">
/**
 * The textures that tell the judgements apart where a colour cannot (Decision 14), once, in the shell. Two draw the
 * pieces of the charts in their own colour: dots for not exploitable, strikes for false, each on the card. Three of 6 by
 * 6 pixels stand in under forced colours, with the lines at 45 degrees for true, at -45 for false and both for not
 * exploitable, on the system's `Canvas` and `CanvasText`. The svg is 0 by 0 and placed apart, never `display: none`,
 * which drops its patterns in some engines. It lives outside `charts/` so that the shell that draws it does not pull
 * in the charts' chunk.
 */
const patterns = [
  { id: 'qp-tx-true', angles: [45] },
  { id: 'qp-tx-false', angles: [-45] },
  { id: 'qp-tx-not-exploitable', angles: [45, -45] },
]
</script>

<template>
  <svg class="qp-patterns pointer-events-none absolute size-0 overflow-hidden" width="0" height="0" aria-hidden="true" focusable="false">
    <defs>
      <pattern id="qp-fill-not-exploitable" width="7" height="7" patternUnits="userSpaceOnUse">
        <rect class="qp-tx-ground" width="7" height="7" />
        <circle class="qp-tx-dot" cx="3.5" cy="3.5" r="1.6" />
      </pattern>
      <pattern id="qp-fill-false" width="5" height="5" patternUnits="userSpaceOnUse" patternTransform="rotate(-45)">
        <rect class="qp-tx-ground" width="5" height="5" />
        <rect class="qp-tx-strike" width="5" height="1.5" />
      </pattern>
      <pattern v-for="pattern in patterns" :id="pattern.id" :key="pattern.id" width="6" height="6" patternUnits="userSpaceOnUse">
        <rect width="6" height="6" fill="Canvas" />
        <line
          v-for="angle in pattern.angles"
          :key="angle"
          x1="-3"
          y1="3"
          x2="9"
          y2="3"
          stroke="CanvasText"
          stroke-width="1.5"
          :transform="`rotate(${angle} 3 3)`"
        />
      </pattern>
    </defs>
  </svg>
</template>
