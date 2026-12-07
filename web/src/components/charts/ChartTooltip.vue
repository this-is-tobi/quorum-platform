<script setup lang="ts">
import type { Tip } from './types'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { shownText } from '~/lib/shown-text'

/**
 * A chart's tooltip (Decision 14): text only, its first line the title. It is placed from the pointer's
 * coordinates by the one object style binding of the charts. It stays while the pointer is over its mark or
 * over it, and Escape hides it (WCAG 1.4.13), so it listens to the document only while it shows.
 */
const props = defineProps<{ tip: Tip | null, x: number, y: number }>()
const emit = defineEmits<{ hold: [], release: [], dismiss: [] }>()

const dismissed = ref(false)
const shown = computed(() => props.tip !== null && !dismissed.value)
let listening = false

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    dismissed.value = true
    emit('dismiss')
  }
}

function listen(on: boolean) {
  if (on === listening) {
    return
  }
  listening = on
  if (on) {
    document.addEventListener('keydown', onKeydown)
  } else {
    document.removeEventListener('keydown', onKeydown)
  }
}

// A tip that comes after the pointer left or moved on shows again, whether or not Escape hid the one before.
watch(() => props.tip, () => {
  dismissed.value = false
})
watch(shown, listen)
listen(shown.value)
onBeforeUnmount(() => listen(false))
</script>

<template>
  <div
    v-if="shown && tip"
    role="tooltip"
    class="fixed z-50 -mt-3 max-w-72 -translate-x-1/2 -translate-y-full rounded-md bg-foreground px-3 py-1.5 text-background"
    :style="{ left: `${x}px`, top: `${y}px` }"
    @pointerenter="emit('hold')"
    @pointerleave="emit('release')"
  >
    <p v-for="(line, index) in tip" :key="index" :class="index === 0 ? 'text-sm/5 font-semibold' : 'text-xs/4'">
      {{ shownText(line) }}
    </p>
  </div>
</template>
