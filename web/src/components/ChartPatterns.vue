<script setup lang="ts">
/**
 * The hatch of the files a run reviewed in part, once, in the shell (Decision 14): stripes of 1.5px every 4px at
 * 45 degrees, as the legend's swatch has them. `charts.css` gives its two colours, the theme's, and under forced
 * colours the system's. The svg is 0 by 0 and placed apart, never `display: none`, which drops its pattern in some
 * engines. It lives outside `charts/` so that the shell that draws it does not pull in the charts' chunk.
 */
</script>

<template>
  <svg class="qp-patterns pointer-events-none absolute size-0 overflow-hidden" width="0" height="0" aria-hidden="true" focusable="false">
    <defs>
      <pattern id="qp-tx-part" width="4" height="4" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
        <rect class="qp-tx-ground" width="4" height="4" />
        <rect class="qp-tx-line" width="1.5" height="4" />
      </pattern>
    </defs>
  </svg>
</template>
