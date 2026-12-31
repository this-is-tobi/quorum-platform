<script setup lang="ts">
import type { Judged } from '~/lib/seats'
import type { components } from '~/types/api'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { filterLink } from '~/lib/filters'
import { countedOf, judged } from '~/lib/seats'
import { judgementNames } from '~/lib/words/graphs'
import { suppressedWord, unreviewedWord } from '~/lib/words/seats'
import { count } from '~/lib/words/values'
import StateMark from './marks/StateMark.vue'

/**
 * What the seats of a half circle stand for, as text: each judgement's count and words, then what is suppressed, which
 * has no seat, and what is unreviewed, which sits with the judgements, where there is any. A count is a link to the
 * queue of exactly those findings, and text where it is nothing or no filter lists it.
 */
const props = defineProps<{ group: components['schemas']['OpenGroup'] }>()

type Counted = components['schemas']['Counted']

const router = useRouter()

function entryOf(counted: Counted, words: string, judgement?: Judged) {
  return { words, judgement, count: counted.count, to: counted.count > 0 ? filterLink(counted.filter, router) : undefined }
}

const judgements = computed(() => {
  const counted = countedOf(props.group)
  return judged.map(judgement => entryOf(counted[judgement], judgementNames[judgement], judgement))
})

const others = computed(() => [entryOf(props.group.suppressed, suppressedWord), entryOf(props.group.unreviewed, unreviewedWord)].filter(entry => entry.count > 0))

// An item for each judgement, then one for both of the others, set apart by a rule, which a narrow screen has no room for.
const items = computed(() => [
  ...judgements.value.map(entry => ({ key: entry.words, apart: false, entries: [entry] })),
  ...(others.value.length > 0 ? [{ key: 'others', apart: true, entries: others.value }] : []),
])
</script>

<template>
  <ul class="flex flex-wrap gap-x-6 gap-y-1.5">
    <li v-for="item in items" :key="item.key" class="flex flex-wrap gap-x-6 gap-y-1.5" :class="item.apart && 'border-l border-border pl-6 max-[58.75rem]:border-l-0 max-[58.75rem]:pl-0'">
      <component :is="entry.to ? RouterLink : 'span'" v-for="entry in item.entries" :key="entry.words" :to="entry.to" class="flex min-h-6 items-center gap-2 text-inherit hover:no-underline">
        <StateMark v-if="entry.judgement" :judgement="entry.judgement" />
        <b class="font-[650]">{{ count(entry.count) }}</b> <span :class="entry.to && 'underline underline-offset-3'">{{ entry.words }}</span>
      </component>
    </li>
  </ul>
</template>
