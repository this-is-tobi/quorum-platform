<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { RouterLink } from 'vue-router'
import ShownText from '~/components/ShownText.vue'

/**
 * The line above the title of one page among many: a link back to them all, which page this is, and at its end what
 * steps to another.
 */
defineProps<{ back: { label: string, to: RouteLocationRaw }, here: string }>()
defineSlots<{ end?: () => unknown }>()
</script>

<template>
  <div class="text-muted-foreground flex flex-wrap items-center gap-x-4.5 gap-y-2">
    <RouterLink :to="back.to" class="inline-flex min-h-6 min-w-6 items-center font-semibold underline underline-offset-3">
      {{ back.label }}
    </RouterLink>
    <ShownText :text="here" data-here class="min-w-0 wrap-anywhere" />
    <div v-if="$slots.end" class="ml-auto">
      <slot name="end" />
    </div>
  </div>
</template>
