<script setup lang="ts">
import HalfCircle from '~/components/HalfCircle.vue'
import { doorSeats } from '~/lib/seats'
import { productName } from '~/lib/words/shell'

/**
 * What the sign-in pages open on: the half circle of free seats with the reader's own filled, saying nothing, and the
 * product's name in its hollow. Where the seats are too narrow to hold the name, or the letters too large, it stands
 * under them: the width is asked in rem, which grows with the letters.
 */
const seating = doorSeats()
</script>

<template>
  <div class="@container relative w-full max-w-lg shrink-0">
    <HalfCircle :seating="seating" aria-hidden="true" />
    <p class="@min-[19rem]:absolute @min-[19rem]:inset-x-0 @min-[19rem]:bottom-[7cqw] text-[length:clamp(1rem,4.7cqw,1.5rem)] leading-tight font-bold tracking-[-0.012em]">
      {{ productName }}
    </p>
  </div>
</template>
