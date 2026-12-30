<script setup lang="ts">
/**
 * One box of a `BoxChain`: its title, and under it what it says. A box `joined` to the one before it has the short line
 * that arrives at it with a ring: down to it on a narrow page, across on a wide one.
 */
defineProps<{ joined?: boolean }>()

const joint = 'absolute -top-5 left-6.5 h-4.5 border-l-2 border-input after:absolute after:top-3.5 after:-left-1.75 after:size-3 after:rounded-full after:border-2 after:border-input after:bg-card min-[58.75rem]:top-1/2 min-[58.75rem]:right-full min-[58.75rem]:left-auto min-[58.75rem]:mr-1.5 min-[58.75rem]:h-0 min-[58.75rem]:w-10.5 min-[58.75rem]:border-t-2 min-[58.75rem]:border-l-0 min-[58.75rem]:after:-top-1.75 min-[58.75rem]:after:left-auto min-[58.75rem]:after:-right-1.5'
</script>

<template>
  <li class="relative min-w-0 rounded-[18px] border-[1.5px] border-border bg-card px-4.5 py-3.25 text-card-foreground">
    <span v-if="joined" data-joint aria-hidden="true" :class="joint" />
    <p class="flex items-center gap-2 font-semibold">
      <slot name="title" />
    </p>
    <div class="mt-1.5 text-[0.84375rem]/[1.55] text-muted-foreground wrap-anywhere empty:hidden">
      <slot />
    </div>
  </li>
</template>
