<script setup lang="ts">
/**
 * The texture that tells the middle step of a chart's ramp apart under forced colours (Decision 14), once, in the
 * shell: lines at 45 degrees, 6 by 6 pixels, on the system's `Canvas` and `CanvasText`. The svg is 0 by 0 and placed
 * apart, never `display: none`, which drops its pattern in some engines. It lives outside `charts/` so that the shell
 * that draws it does not pull in the charts' chunk.
 */
</script>

<template>
  <svg class="qp-patterns pointer-events-none absolute size-0 overflow-hidden" width="0" height="0" aria-hidden="true" focusable="false">
    <defs>
      <pattern id="qp-tx-ramp-2" width="6" height="6" patternUnits="userSpaceOnUse">
        <rect width="6" height="6" fill="Canvas" />
        <line x1="-3" y1="3" x2="9" y2="3" stroke="CanvasText" stroke-width="1.5" transform="rotate(45 3 3)" />
      </pattern>
    </defs>
  </svg>
</template>
