<script setup lang="ts">
import type { components } from '~/types/api'
import { Archive } from '@lucide/vue'
import { computed, nextTick, ref } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useArchiving } from '~/composables/useArchiving'
import { useSession } from '~/composables/useSession'
import { ApiProblem } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { archivedBanner, restoreAction } from '~/lib/words/projects'

/**
 * The banner on every page of an archived project (the design's 5.2): it reads as it was and takes no new result,
 * and an admin may `Restore` it, which acts at once. The page that holds the banner drops it once the shared list says
 * the project is active again, and the focus goes to the page's heading when the button that held it has left with the banner.
 * A refusal is shown under the sentence, as the text it is. A page that says it in words of its own gives them (`words`), and
 * one that draws something in the banner's place puts the focus there (`restored`).
 */
const props = defineProps<{ project: components['schemas']['Project'], words?: string, restored?: () => void }>()

const { can } = useSession()
const { restore } = useArchiving()
const mayRestore = computed(() => can('projects.manage'))
const refusal = ref('')
const busy = ref(false)

// The banner leaves once the project is active, and the button that held the focus with it: the page's heading takes it, which
// the page's own heading does not offer until it is made a place the focus may go to.
async function placeFocus() {
  await nextTick()
  // Called rather than emitted: the banner has left by now, and a component that has left emits nothing.
  props.restored?.()
  if (focusLost()) {
    const heading = document.querySelector<HTMLElement>('#main h1')
    heading?.setAttribute('tabindex', '-1')
    ;(heading ?? document.getElementById('main'))?.focus({ preventScroll: true })
  }
}

async function restoreProject() {
  busy.value = true
  refusal.value = ''
  try {
    await restore(props.project)
    await placeFocus()
  } catch (error) {
    refusal.value = error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div data-slot="archive-banner" class="qp-sheet text-card-foreground flex flex-wrap items-center gap-x-4 gap-y-3 px-7 py-4 text-[0.9375rem]">
    <Archive class="text-muted-foreground size-[1.125rem] shrink-0" aria-hidden="true" />
    <p class="min-w-0 flex-[1_1_13.75rem] wrap-anywhere">
      <ShownText :text="words ?? archivedBanner" />
    </p>
    <Button v-if="mayRestore" type="button" variant="outline" size="sm" :busy="busy" @click="restoreProject">
      {{ restoreAction }}
    </Button>
    <p v-if="refusal" role="alert" class="basis-full">
      <ShownText :text="refusal" />
    </p>
  </div>
</template>
