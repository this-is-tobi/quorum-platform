<script setup lang="ts">
import type { FilterState } from '~/lib/filters'
import { ChevronDownIcon, X } from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, ref, useId, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Checkbox } from '~/components/ui/checkbox'
import { Input } from '~/components/ui/input'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { defaultQ, isFiltered, parseQ, parseSort, queueQuery, wordsOf, writeQ } from '~/lib/filters'
import { focusLost } from '~/lib/focus'
import { shownText } from '~/lib/shown-text'
import { anyProfile, chips as chipWords, everyProject, filterLabels, judgementCounted, judgementOptions, levelOptions, moreFilters, moreFiltersHeld, pathPlaceholder, removeFilter, sentence, showDiscarded, shownOf, sortOptions, statusOptions } from '~/lib/words/queue'

/**
 * The queue's filter (the design's 5.4), as a sentence of choices: `Show [undecided] from [any profile] at [any confidence]
 * by [file]`, across projects with `in [every project]`. `More filters` holds the status, a part of the path, the
 * discarded findings and the filter line as text, which Enter applies; it is open while the address sets one of them,
 * and on a line the platform refused, whose title stands under the typed line. Each change replaces the address' `q` and
 * is one step of the history, the path after 300 ms of no typing. The line is the platform's (PF22): the bar draws the
 * words it knows and keeps the others as they are. What a link carries that no control draws (`folder`, `run`, `new`,
 * `age`, `identity` and `suppression`) is a chip, removed by its button. A chip's button and `Clear filters` leave the
 * page when they are used: the focus goes to the next chip's button, else the previous one's, else the first choice, so
 * that it is never left on the body.
 */
const props = defineProps<{
  scope: 'project' | 'org'
  /** The profiles a project's findings come from, which the `Profile` choice offers. */
  profiles: string[]
  /** The projects the `Project` choice offers, across projects; the one the filter names is offered too, an archived one. */
  projects: Array<{ slug: string, name: string }>
  shown?: number
  total?: number
  /** How many the chosen judgement lists, when the page holds that count for the line the address names now. */
  selectedCount?: number
  /** The title of the filter the platform refused, to be shown under the typed line. */
  problem?: string
}>()

const route = useRoute()
const router = useRouter()
const id = useId()

// A line of white space alone is no line, as the server reads it.
const q = computed(() => typeof route.query.q === 'string' && wordsOf(route.query.q).length > 0 ? route.query.q : defaultQ)
const sort = computed(() => parseSort(route.query.sort))
const state = computed(() => parseQ(q.value))
const filtered = computed(() => isFiltered(q.value))

const line = ref(q.value)
const path = ref(state.value.file)
watch(q, (now) => {
  line.value = now
})
watch(() => state.value.file, (now) => {
  path.value = now
})

const words = (text: string) => wordsOf(text).join(' ')

function go(text: string, order = sort.value) {
  return router.push({ path: route.path, query: queueQuery(text, order) })
}

function write(change: Partial<FilterState>) {
  return go(writeQ({ ...state.value, ...change }))
}

const root = useTemplateRef<HTMLElement>('root')
// The first choice of the sentence, which is always on the page.
const firstChoice = () => root.value?.querySelector<HTMLElement>(`[id="${id}-judgement"]`)

async function removeChip(change: Partial<FilterState>, index: number) {
  await write(change)
  await nextTick()
  if (focusLost()) {
    const buttons = [...root.value?.querySelectorAll<HTMLElement>('[data-chip] button') ?? []]
    ;(buttons[index] ?? buttons[index - 1] ?? firstChoice())?.focus()
  }
}

async function clearFilters() {
  await go(defaultQ)
  await nextTick()
  if (focusLost()) {
    firstChoice()?.focus()
  }
}

function apply() {
  const typed = words(line.value)
  go(typed === '' || typed === defaultQ ? defaultQ : typed)
}

let timer: ReturnType<typeof setTimeout> | undefined
function typePath(value: string | number) {
  path.value = String(value)
  clearTimeout(timer)
  // A word of the line holds no white space.
  timer = setTimeout(() => write({ file: wordsOf(String(value)).join('') }), 300)
}
onBeforeUnmount(() => clearTimeout(timer))

// More filters is open while the address sets what only it shows, or the platform refuses the line, and its button then
// does nothing; otherwise it is as the person left it.
const needsMore = computed(() => state.value.status !== 'open' || state.value.file !== '' || state.value.discarded || state.value.rest !== '')
const held = computed(() => needsMore.value || Boolean(props.problem))
const byHand = ref(false)
const opened = computed(() => held.value || byHand.value)
const panel = useTemplateRef<HTMLElement>('panel')
// What a person is using does not close under them: a change they make in it may remove what held it open.
watch(held, (now) => {
  if (!now && panel.value?.contains(document.activeElement)) {
    byHand.value = true
  }
})
watch(() => route.params.project, () => {
  byHand.value = false
})
function toggleMore() {
  if (!held.value) {
    byHand.value = !byHand.value
  }
}

const judgements = computed(() => judgementOptions.map(option => ({
  value: option.value,
  label: option.value === state.value.judgement && props.selectedCount !== undefined ? judgementCounted(option.label, props.selectedCount) : option.label,
})))

const profileOptions = computed(() => [...new Set([...props.profiles, ...state.value.profile === 'all' ? [] : [state.value.profile]])].toSorted((a, b) => a.localeCompare(b)))

const projectOptions = computed(() => state.value.project === undefined || props.projects.some(project => project.slug === state.value.project) ? props.projects : [...props.projects, { slug: state.value.project, name: state.value.project }])

const chips = computed(() => [
  ...state.value.folder === undefined ? [] : [{ key: 'folder', words: chipWords.folder(shownText(state.value.folder)), change: { folder: undefined } }],
  ...state.value.run === undefined ? [] : [{ key: 'run', words: chipWords.run(state.value.run), change: { run: undefined } }],
  ...state.value.newIn === undefined ? [] : [{ key: 'new', words: chipWords.newIn(state.value.newIn), change: { newIn: undefined } }],
  ...state.value.age === undefined ? [] : [{ key: 'age', words: chipWords.age(state.value.age.from, state.value.age.to), change: { age: undefined } }],
  ...state.value.identity === undefined ? [] : [{ key: 'identity', words: chipWords.identity, change: { identity: undefined } }],
  ...state.value.suppression === undefined ? [] : [{ key: 'suppression', words: state.value.suppression === 'all' ? chipWords.withSuppressed : chipWords.suppressed, change: { suppression: undefined } }],
])

defineExpose({
  /** Puts the focus on the first choice of the filter. */
  focusFilter: () => firstChoice()?.focus(),
})

// A word of the sentence and its choice wrap as one, so that no word is left at the end of a line without it.
const part = 'inline-flex max-w-full items-center gap-2 cramped:w-full cramped:flex-wrap'
const control = 'h-9 py-0'
const choice = `${control} text-base text-foreground`
// The profiles and the projects are read apart from the list: their choices keep one width, so that nothing under the
// sentence moves when the names arrive.
const named = `${choice} w-44 cramped:w-full`
const field = 'grid gap-1.5 text-[0.9375rem] font-semibold'
</script>

<template>
  <div ref="root" class="flex flex-col gap-3">
    <div data-sentence class="text-muted-foreground flex flex-wrap items-center gap-x-2.5 gap-y-2 text-base">
      <span :class="part">
        {{ sentence.show }}
        <label :for="`${id}-judgement`" class="sr-only">{{ filterLabels.judgement }}</label>
        <NativeSelect :id="`${id}-judgement`" :model-value="state.judgement" :class="choice" @update:model-value="write({ judgement: String($event) as FilterState['judgement'] })">
          <NativeSelectOption v-for="option in judgements" :key="option.value" :value="option.value">
            {{ option.label }}
          </NativeSelectOption>
        </NativeSelect>
      </span>
      <span :class="part">
        {{ sentence.from }}
        <label :for="`${id}-profile`" class="sr-only">{{ filterLabels.profile }}</label>
        <NativeSelect :id="`${id}-profile`" :model-value="state.profile" :class="named" @update:model-value="write({ profile: String($event) })">
          <NativeSelectOption value="all">
            {{ anyProfile }}
          </NativeSelectOption>
          <NativeSelectOption v-for="profile in profileOptions" :key="profile" :value="profile">
            {{ shownText(profile) }}
          </NativeSelectOption>
        </NativeSelect>
      </span>
      <span :class="part">
        {{ sentence.at }}
        <label :for="`${id}-level`" class="sr-only">{{ filterLabels.level }}</label>
        <NativeSelect :id="`${id}-level`" :model-value="state.level" :class="choice" @update:model-value="write({ level: String($event) as FilterState['level'] })">
          <NativeSelectOption v-for="option in levelOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </NativeSelectOption>
        </NativeSelect>
      </span>
      <span v-if="scope === 'org'" :class="part">
        {{ sentence.in }}
        <label :for="`${id}-project`" class="sr-only">{{ filterLabels.project }}</label>
        <NativeSelect :id="`${id}-project`" :model-value="state.project ?? 'all'" :class="named" @update:model-value="write({ project: $event === 'all' ? undefined : String($event) })">
          <NativeSelectOption value="all">
            {{ everyProject }}
          </NativeSelectOption>
          <NativeSelectOption v-for="project in projectOptions" :key="project.slug" :value="project.slug">
            {{ shownText(project.name) }}
          </NativeSelectOption>
        </NativeSelect>
      </span>
      <span :class="part">
        {{ sentence.by }}
        <label :for="`${id}-sort`" class="sr-only">{{ filterLabels.sort }}</label>
        <NativeSelect :id="`${id}-sort`" :model-value="sort" :class="choice" @update:model-value="go(q, parseSort($event))">
          <NativeSelectOption v-for="option in sortOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </NativeSelectOption>
        </NativeSelect>
      </span>
      <button
        type="button"
        class="border-input bg-card text-foreground aria-expanded:border-foreground inline-flex h-9 items-center gap-1.5 rounded-full border-[1.5px] px-3.5 text-sm font-semibold aria-disabled:cursor-default aria-disabled:opacity-50 aria-expanded:[&_svg]:rotate-180"
        :aria-expanded="opened"
        :aria-controls="`${id}-more`"
        :aria-disabled="held || undefined"
        :aria-describedby="held ? `${id}-held` : undefined"
        @click="toggleMore"
      >
        {{ moreFilters }}
        <ChevronDownIcon class="size-4" aria-hidden="true" />
      </button>
      <span v-if="held" :id="`${id}-held`" hidden>{{ moreFiltersHeld }}</span>
      <p v-if="shown !== undefined && total !== undefined" class="ml-auto text-[0.9375rem] tabular-nums" aria-live="polite">
        {{ shownOf(shown, total) }}
      </p>
    </div>

    <div v-show="opened" :id="`${id}-more`" ref="panel" class="qp-sheet grid gap-x-6 gap-y-4 p-5 sm:grid-cols-[12rem_minmax(0,1fr)_auto] sm:items-end">
      <div :class="field">
        <label :for="`${id}-status`">{{ filterLabels.status }}</label>
        <NativeSelect :id="`${id}-status`" :model-value="state.status" class="w-full" @update:model-value="write({ status: String($event) as FilterState['status'] })">
          <NativeSelectOption v-for="option in statusOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <div :class="field">
        <label :for="`${id}-path`">{{ filterLabels.path }}</label>
        <Input :id="`${id}-path`" :model-value="path" :placeholder="pathPlaceholder" autocomplete="off" spellcheck="false" class="h-10 min-w-0 font-mono font-normal" @update:model-value="typePath" />
      </div>
      <div class="flex min-h-10 items-center gap-2.5 text-[0.9375rem]">
        <Checkbox :id="`${id}-discarded`" class="size-6" :model-value="state.discarded" @update:model-value="write({ discarded: $event === true })" />
        <label :for="`${id}-discarded`">{{ showDiscarded }}</label>
      </div>
      <form class="sm:col-span-3" :class="field" @submit.prevent="apply">
        <label :for="`${id}-line`">{{ filterLabels.filter }}</label>
        <Input :id="`${id}-line`" v-model="line" type="search" autocomplete="off" spellcheck="false" class="h-10 min-w-0 font-mono font-normal" :aria-invalid="problem ? true : undefined" :aria-describedby="problem ? `${id}-problem` : undefined" />
        <p v-if="problem" :id="`${id}-problem`" role="alert" class="text-destructive wrap-anywhere">
          <ShownText :text="problem" />
        </p>
      </form>
    </div>

    <div v-if="chips.length > 0 || filtered" class="flex flex-wrap items-center gap-x-4 gap-y-2">
      <span v-for="(chip, index) in chips" :key="chip.key" data-chip class="border-input bg-card inline-flex items-center gap-1 rounded-full border-[1.5px] py-0.5 pr-1 pl-3.5 text-sm font-semibold wrap-anywhere">
        {{ chip.words }}
        <button type="button" :aria-label="removeFilter(chip.words)" class="text-muted-foreground hover:bg-muted hover:text-foreground inline-grid size-6 shrink-0 place-items-center rounded-full" @click="removeChip(chip.change, index)">
          <X class="size-3.5" aria-hidden="true" />
        </button>
      </span>
      <Button v-if="filtered" type="button" variant="link" size="sm" class="h-6 px-1" @click="clearFilters">
        {{ chipWords.clear }}
      </Button>
    </div>
  </div>
</template>
