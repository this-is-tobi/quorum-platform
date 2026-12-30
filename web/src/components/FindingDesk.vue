<script setup lang="ts">
import type { VoteLine } from '~/lib/words/finding'
import { useTemplateRef } from 'vue'
import PanelWires from '~/components/PanelWires.vue'
import { useWires } from '~/composables/useWires'

/**
 * A finding's code with its panel beside it, after it under 940px: the slot holds the code, `panel` what stands in the
 * panel's place. From the cited line, or from the claim where none is cited, a wire runs to the mark of each vote of `votes`
 * that says something, and none where the panel is under the code or says nothing yet. A finding's page and a blind label's
 * stand alike.
 */
defineProps<{ votes: VoteLine[] }>()
defineSlots<{ default: () => unknown, panel: () => unknown }>()

const desk = useTemplateRef<HTMLElement>('deskElement')
const wires = useWires(
  desk,
  () => desk.value?.querySelector('[aria-current="location"]') ?? desk.value?.querySelector('[data-claim]') ?? null,
  () => [...desk.value?.querySelectorAll('[data-seat]:not([data-seat="failed"])') ?? []],
)
</script>

<template>
  <div ref="deskElement" class="relative grid items-start gap-7.5 min-[58.75rem]:grid-cols-[minmax(0,1fr)_20.375rem] min-[58.75rem]:gap-17.5">
    <slot />
    <div data-slot="panel" class="min-w-0 pt-1">
      <slot name="panel" />
    </div>
    <PanelWires :wires="wires" :votes="votes" />
  </div>
</template>
