<script setup lang="ts">
import { useResizeObserver } from '@vueuse/core'
import { nextTick, ref, useTemplateRef } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { cards } from '~/lib/words/finding'

/**
 * A long text cut after six lines (Decision 21) with a `Show all` that shows the rest, for a vote's reasoning, which a model
 * wrote at whatever length. The button is there only while the text is cut, which the element's own height says, so a short text
 * has none. It is a result's text, drawn through `ShownText`. The button goes when it is pressed: the focus goes to the text it
 * revealed.
 */
defineProps<{ text: string }>()

const paragraph = useTemplateRef<HTMLElement>('paragraph')
const expanded = ref(false)
const cut = ref(false)

function measure() {
  const element = paragraph.value
  cut.value = !expanded.value && element !== null && element.scrollHeight > element.clientHeight + 1
}
useResizeObserver(paragraph, measure)

async function showAll() {
  expanded.value = true
  cut.value = false
  await nextTick()
  paragraph.value?.focus({ preventScroll: true })
}
</script>

<template>
  <div>
    <p ref="paragraph" tabindex="-1" class="whitespace-pre-wrap outline-none" :class="{ 'line-clamp-6': !expanded }">
      <ShownText :text="text" />
    </p>
    <Button v-if="cut" type="button" variant="link" size="xs" class="h-6 px-0" @click="showAll">
      {{ cards.showAll }}
    </Button>
  </div>
</template>
