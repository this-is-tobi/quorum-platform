<script setup lang="ts">
import type { Seating } from '~/lib/seats'
import { computed } from 'vue'
import HalfCircle from '~/components/HalfCircle.vue'

/**
 * The head of a project's dashboard: a half circle with a figure in its middle and what it counts under it, and
 * beside it, under 940px below it, what the page says of it. The `under` slot lies under the circle, and the `below`
 * slot under both. Faded, the seats are a room nothing is known of yet, and are hidden from a screen reader.
 */
const props = defineProps<{ seating: Seating, label: string, figure?: string, faded?: boolean }>()

// The inner seats leave the figure a room as wide as the half circle makes it, so it is sized by that width: a number
// past three characters is drawn smaller, past five smaller still.
const size = computed(() => {
  const length = props.figure?.length ?? 0
  if (length > 5) {
    return 'text-[min(64px,10cqw)]'
  }
  return length > 3 ? 'text-[min(80px,12cqw)]' : 'text-[min(88px,15cqw)]'
})
</script>

<template>
  <div class="pt-2">
    <div class="grid items-center gap-x-15 gap-y-7 min-[940px]:grid-cols-[minmax(0,1.2fr)_minmax(300px,1fr)]">
      <div class="min-w-0">
        <HalfCircle :seating="seating" :label="label" class="@container mx-auto max-w-160" :class="faded && 'opacity-45'" :aria-hidden="faded || undefined">
          <template v-if="figure !== undefined" #caption>
            <strong class="block leading-[.82] font-[680] tracking-[-.045em] [font-stretch:112%]" :class="size">{{ figure }}</strong>
            <span class="mt-2 block text-sm text-muted-foreground min-[940px]:mt-3"><slot name="caption" /></span>
          </template>
        </HalfCircle>
        <slot name="under" />
      </div>
      <div class="min-w-0">
        <slot />
      </div>
    </div>
    <slot name="below" />
  </div>
</template>
