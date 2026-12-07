<script setup lang="ts">
/**
 * The textures that tell the judgements apart where a colour cannot (Decision 14): once, in the shell, three
 * patterns of 6 by 6 pixels, the lines at 45 degrees for true, at -45 for false and both for not exploitable.
 * The svg is 0 by 0 and placed apart, never `display: none`, which drops its patterns in some engines; the
 * system's `Canvas` and `CanvasText` colours keep them visible under forced colours. It lives outside
 * `charts/` so that the shell that draws it does not pull in the charts' chunk.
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
