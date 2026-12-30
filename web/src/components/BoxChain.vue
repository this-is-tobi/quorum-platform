<script setup lang="ts">
/**
 * Three boxes wired one to the next: a row from 940 pixels, and a column below. Its boxes are `ChainBox`es, and a
 * screen reader reads it as a list, under the name the page gives it, if any.
 */
</script>

<template>
  <ol role="list" class="grid gap-5 min-[58.75rem]:grid-cols-3 min-[58.75rem]:gap-x-13.5">
    <slot />
  </ol>
</template>
