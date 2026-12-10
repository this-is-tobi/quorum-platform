<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, nextTick, ref, useTemplateRef } from 'vue'
import { RouterLink } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { historyParts, historyShown, showAllRuns } from '~/lib/words/history'

/**
 * A finding's history, one line for each run of its profile, the newest first (the design's 5.5): the first ten, then a
 * `Show all <r> runs` for the rest. Each line is 0.1.0's words for it, its `#<run>` a link to that run and its paths in mono, each
 * drawn as the text it is.
 * A run it was not seen in is a hollow dot, and one that found it a filled one. The button goes when it is pressed: the focus
 * goes to the first line it revealed.
 */
const props = defineProps<{ project: string, items: components['schemas']['HistoryItem'][], runs: number }>()

const all = ref(false)
const list = useTemplateRef<HTMLElement>('list')
// The page lists the runs oldest first; a person reads the newest first.
const newest = computed(() => props.items.toReversed())
const shown = computed(() => all.value ? newest.value : newest.value.slice(0, historyShown))

async function showAll() {
  all.value = true
  await nextTick()
  list.value?.querySelectorAll<HTMLElement>('li')[historyShown]?.focus({ preventScroll: true })
}
</script>

<template>
  <div>
    <ul ref="list" class="grid">
      <li
        v-for="(item, index) in shown"
        :key="item.run"
        :tabindex="index === historyShown ? -1 : undefined"
        class="relative pb-3.5 pl-5.5 outline-none last:pb-0 before:absolute before:top-1.5 before:left-0.75 before:size-2.25 before:rounded-full after:absolute after:top-4.75 after:bottom-px after:left-1.75 after:w-px after:bg-border last:after:hidden"
        :class="item.state === 'found' ? 'before:bg-foreground' : 'before:bg-card before:shadow-[inset_0_0_0_1.5px_var(--muted-foreground)]'"
      >
        <template v-for="(part, at) in historyParts(item)" :key="at">
          <RouterLink v-if="part.kind === 'run'" :to="{ name: 'run', params: { project, run: item.run } }" class="inline-flex min-h-6 min-w-6 items-center justify-center font-medium text-foreground underline-offset-2 hover:text-link hover:underline">
            <ShownText :text="part.text" />
          </RouterLink>
          <ShownText v-else-if="part.kind === 'path'" :text="part.text" class="font-mono text-xs/4" />
          <ShownText v-else :text="part.text" />
        </template>
      </li>
    </ul>
    <Button v-if="!all && items.length > historyShown" type="button" variant="outline" size="sm" class="mt-3" @click="showAll">
      {{ showAllRuns(runs) }}
    </Button>
  </div>
</template>
