<script setup lang="ts">
import type { ButtonVariants } from '~/components/ui/button'
import { Check, Copy } from '@lucide/vue'
import { onBeforeUnmount, ref, useId } from 'vue'
import { Button } from '~/components/ui/button'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { copied, copyLabel, notCopied, theIdentity } from '~/lib/words/settings'

/**
 * Copies a text to the clipboard (the design's 5.9 and 5.10): the button says `Copy`, and its accessible name, which
 * begins with that word (WCAG 2.5.3), says what it copies and does not change after a press. The answer is said once in
 * the app's polite region. A success is drawn beside the button for two seconds, the icon a check meanwhile; a glance is
 * all it needs, so the drawn copy is hidden from assistive technology, since the region says it. A clipboard the browser
 * does not give (a page on plain HTTP is no secure context) or refuses is no silent failure: the words say to select the
 * text, `what` it is (the identity, unless the page says), and copy it, which the page makes possible by drawing the text
 * whole and selectable with one click (`select-all`). That is an instruction to act on, so it stays, readable and named by
 * the button (`aria-describedby`), until the next press or until the page leaves. Where the button is one of a row, `below`
 * puts its answers on a line of their own under the row, so that the others do not move apart.
 */
const props = withDefaults(defineProps<{ text: string, name: string, what?: string, variant?: ButtonVariants['variant'], size?: ButtonVariants['size'], below?: boolean }>(), { what: theIdentity, variant: 'outline', size: 'xs' })

/** How long the answer stays beside the button. */
const shownFor = 2000

const announcer = useAnnouncer()
const answer = ref<{ words: string, worked: boolean }>()
let timer: ReturnType<typeof setTimeout> | undefined

const failureId = useId()

async function copy() {
  // A press answers again: the last answer goes, and so does its sentence in the region, so that this one is heard.
  forget()
  let worked = true
  try {
    if (navigator.clipboard === undefined) {
      throw new Error('there is no clipboard here')
    }
    await navigator.clipboard.writeText(props.text)
  } catch {
    worked = false
  }
  const words = worked ? copied : notCopied(props.what)
  answer.value = { words, worked }
  announcer.say(words)
  if (worked) {
    timer = setTimeout(forget, shownFor)
  }
}

// The answer goes, and with it the sentence in the region if it is still this one, so that the next one is a change a screen reader hears.
function forget() {
  clearTimeout(timer)
  if (announcer.message.value === answer.value?.words) {
    announcer.reset()
  }
  answer.value = undefined
}

onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <!-- No box of its own: the button and the sentence take part in the line of the place that draws them, which wraps the sentence under the button rather than let it push the place wider. -->
  <span class="contents">
    <Button type="button" :variant="variant" :size="size" class="shrink-0 align-middle" :aria-label="name" :aria-describedby="answer?.worked === false ? failureId : undefined" @click="copy">
      <Check v-if="answer?.worked" class="size-3.5" aria-hidden="true" />
      <Copy v-else class="size-3.5" aria-hidden="true" />
      {{ copyLabel }}
    </Button>
    <span v-if="answer?.worked" aria-hidden="true" class="text-muted-foreground text-sm" :class="below && 'order-last basis-full text-center'">{{ ' ' }}{{ answer.words }}</span>
    <span v-else-if="answer" :id="failureId" class="text-muted-foreground w-0 min-w-full text-sm wrap-anywhere" :class="below ? 'order-last basis-full text-center' : 'text-start'">{{ ' ' }}{{ answer.words }}</span>
  </span>
</template>
