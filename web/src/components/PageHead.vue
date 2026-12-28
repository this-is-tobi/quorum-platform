<script setup lang="ts">
import { useTemplateRef } from 'vue'
import ShownText from '~/components/ShownText.vue'

/** A page's head: its title, a line or two under it (`lead`), and what can be done with the whole page beside it (`actions`). */
defineProps<{ title: string }>()
defineSlots<{ lead?: () => unknown, actions?: () => unknown }>()

const heading = useTemplateRef<HTMLElement>('heading')
// A page whose control left with what it did puts the focus on its title.
defineExpose({ focus: () => heading.value?.focus() })
</script>

<template>
  <header class="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 first:pt-3">
    <div class="min-w-0">
      <h1 ref="heading" tabindex="-1" class="qp-title wrap-anywhere">
        <ShownText :text="title" />
      </h1>
      <div v-if="$slots.lead" class="text-muted-foreground mt-2.5 grid max-w-[62ch] gap-1 text-base wrap-anywhere empty:hidden">
        <slot name="lead" />
      </div>
    </div>
    <div v-if="$slots.actions" class="flex flex-wrap items-center gap-2 empty:hidden">
      <slot name="actions" />
    </div>
  </header>
</template>
