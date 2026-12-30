<script setup lang="ts">
/**
 * One box of a `BoxChain`: its title, and under it what it says. A box `joined` to the one before it has the short line
 * that arrives at it with a ring: down to it on a narrow page, across on a wide one.
 */
defineProps<{ joined?: boolean }>()

const joint = 'absolute -top-5 left-6.5 h-4.5 border-l-2 border-input after:absolute after:top-3.5 after:-left-1.75 after:size-3 after:rounded-full after:border-2 after:border-input after:bg-card min-[940px]:top-1/2 min-[940px]:right-full min-[940px]:left-auto min-[940px]:mr-1.5 min-[940px]:h-0 min-[940px]:w-10.5 min-[940px]:border-t-2 min-[940px]:border-l-0 min-[940px]:after:-top-1.75 min-[940px]:after:left-auto min-[940px]:after:-right-1.5'
</script>

<template>
  <li class="relative min-w-0 rounded-[18px] border-[1.5px] border-border bg-card px-4.5 py-3.25 text-card-foreground">
    <span v-if="joined" data-joint aria-hidden="true" :class="joint" />
    <p class="flex items-center gap-2 font-semibold">
      <slot name="title" />
    </p>
    <div class="mt-1.5 text-[13.5px]/[1.55] text-muted-foreground wrap-anywhere empty:hidden">
      <slot />
    </div>
  </li>
</template>
