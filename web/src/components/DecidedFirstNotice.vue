<script setup lang="ts">
import type { DecidedFirst } from '~/lib/decision'
import { Info } from '@lucide/vue'
import { onMounted, useTemplateRef, watch } from 'vue'
import StateMark from '~/components/marks/StateMark.vue'
import ShownText from '~/components/ShownText.vue'
import { focusLost } from '~/lib/focus'
import { decidedFirstWords } from '~/lib/words/judgement'

/**
 * What the form and the dialogs of one finding say, above their button, when it was decided meanwhile: that decision with the
 * mark of their judgement, and that what was chosen and typed is still there. An alert, so that it is said once as it comes,
 * and again when a newer decision takes its place. After a press, the button keeps the focus, whose new words it then says;
 * where the press left the focus nowhere (Safari gives a clicked button none, and a dialog's box takes it) the button is
 * given it. A person who has put it elsewhere, a caret in a field with it, keeps it there.
 */
const props = defineProps<{ first: DecidedFirst }>()

const notice = useTemplateRef<HTMLElement>('noticeElement')

function keepButton() {
  const form = notice.value?.closest('form')
  if (props.first.pressed && form && (focusLost() || document.activeElement === form.closest('[role="dialog"]'))) {
    form.querySelector<HTMLElement>('[type="submit"]')?.focus()
  }
}

onMounted(keepButton)
watch(() => props.first, keepButton, { flush: 'post' })
</script>

<template>
  <div ref="noticeElement" role="alert" data-slot="decided-first" class="border-input bg-muted grid grid-cols-[1.125rem_minmax(0,1fr)] gap-x-3 rounded-lg border-[1.5px] px-4 py-3 text-[0.9375rem]">
    <!-- The mark stands at the first line of the words, centred in a box one line high. -->
    <span class="flex h-[1lh] items-center">
      <StateMark v-if="first.theirs?.axis === 'judgement'" :judgement="first.theirs.value" />
      <Info v-else class="size-[1.125rem]" aria-hidden="true" />
    </span>
    <div class="min-w-0 wrap-anywhere">
      <template v-if="first.theirs">
        <p class="font-semibold">
          <ShownText :text="decidedFirstWords.theirs(first.theirs)" />
        </p>
        <p v-if="!first.barred">
          {{ decidedFirstWords.kept }}
        </p>
      </template>
      <p v-else>
        {{ decidedFirstWords.unnamed }}
      </p>
    </div>
  </div>
</template>
