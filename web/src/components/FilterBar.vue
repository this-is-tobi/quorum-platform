<script setup lang="ts">
import type { FilterState } from '~/lib/filters'
import { CircleAlert, X } from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, ref, useId, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { Input } from '~/components/ui/input'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { Switch } from '~/components/ui/switch'
import { defaultQ, isFiltered, parseQ, parseSort, queueQuery, wordsOf, writeQ } from '~/lib/filters'
import { focusLost } from '~/lib/focus'
import { shownText } from '~/lib/shown-text'
import { allOption, chips as chipWords, filterLabels, judgementOptions, levelOptions, pathPlaceholder, removeFilter, showDiscarded, shownOf, sortOptions, statusOptions } from '~/lib/words/queue'

/**
 * The queue's filter bar (the design's 5.4): the filter line as text, which Enter applies, and the controls that write
 * the same line: each change replaces the address' `q` and is one step of the history, the path after 300 ms of no typing.
 * The line is the platform's (PF22): the bar draws the words it knows, keeps the others as they are, and shows the title of
 * a line the platform refused in an alert under the line. What a link carries that no control draws (`folder`, `run`,
 * `new`, `age`, `identity` and `suppression`) is a chip, removed by its button. Across projects the `Project` select comes
 * first. A chip's button and `Clear filters` leave the page when they are used: the focus goes to the next chip's button,
 * else the previous one's, else the `Filter` line, so that it is never left on the body.
 */
const props = defineProps<{
  scope: 'project' | 'org'
  /** The profiles a project's findings come from, which the `Profile` select offers. */
  profiles: string[]
  /** The projects the `Project` select offers, across projects; the one the filter names is offered too, an archived one. */
  projects: Array<{ slug: string, name: string }>
  shown?: number
  total?: number
  /** The title of the filter the platform refused, to be shown under the line. */
  problem?: string
}>()

const route = useRoute()
const router = useRouter()
const id = useId()

const q = computed(() => typeof route.query.q === 'string' && route.query.q.trim() !== '' ? route.query.q : defaultQ)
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
const filterLine = () => root.value?.querySelector<HTMLElement>(`[id="${id}-line"]`)

async function removeChip(change: Partial<FilterState>, index: number) {
  await write(change)
  await nextTick()
  if (focusLost()) {
    const buttons = [...root.value?.querySelectorAll<HTMLElement>('[data-chip] button') ?? []]
    ;(buttons[index] ?? buttons[index - 1] ?? filterLine())?.focus()
  }
}

async function clearFilters() {
  await go(defaultQ)
  await nextTick()
  if (focusLost()) {
    filterLine()?.focus()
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
  /** Puts the focus on the filter line. */
  focusLine: () => filterLine()?.focus(),
})

const label = 'text-muted-foreground'
const control = 'h-8 py-1'
// Under 640 px each control takes the width its label leaves, so that every one ends at the card's right edge.
const field = 'flex items-center gap-2 max-sm:w-full max-sm:*:data-[slot=native-select-wrapper]:min-w-0 max-sm:*:data-[slot=native-select-wrapper]:flex-1'
</script>

<template>
  <div ref="root" class="flex flex-col gap-2.5 border-b px-5 py-3.5">
    <form class="flex flex-wrap items-center gap-x-2 gap-y-1" @submit.prevent="apply">
      <label :for="`${id}-line`" :class="label">{{ filterLabels.filter }}</label>
      <Input :id="`${id}-line`" v-model="line" type="search" autocomplete="off" spellcheck="false" class="h-8 min-w-0 flex-1 font-mono sm:max-w-xl" :aria-invalid="problem ? true : undefined" />
    </form>
    <Alert v-if="problem" variant="destructive">
      <CircleAlert />
      <AlertDescription>
        <ShownText :text="problem" />
      </AlertDescription>
    </Alert>

    <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
      <div v-if="scope === 'org'" :class="field">
        <label :for="`${id}-project`" :class="label">{{ filterLabels.project }}</label>
        <NativeSelect :id="`${id}-project`" :model-value="state.project ?? 'all'" class="min-w-34" :class="[control]" @update:model-value="write({ project: $event === 'all' ? undefined : String($event) })">
          <NativeSelectOption value="all">
            {{ allOption }}
          </NativeSelectOption>
          <NativeSelectOption v-for="project in projectOptions" :key="project.slug" :value="project.slug">
            {{ shownText(project.name) }}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <div :class="field">
        <label :for="`${id}-status`" :class="label">{{ filterLabels.status }}</label>
        <NativeSelect :id="`${id}-status`" :model-value="state.status" class="min-w-34" :class="[control]" @update:model-value="write({ status: String($event) as FilterState['status'] })">
          <NativeSelectOption v-for="option in statusOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <div :class="field">
        <label :for="`${id}-judgement`" :class="label">{{ filterLabels.judgement }}</label>
        <NativeSelect :id="`${id}-judgement`" :model-value="state.judgement" class="min-w-34" :class="[control]" @update:model-value="write({ judgement: String($event) as FilterState['judgement'] })">
          <NativeSelectOption v-for="option in judgementOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <div :class="field">
        <label :for="`${id}-profile`" :class="label">{{ filterLabels.profile }}</label>
        <NativeSelect :id="`${id}-profile`" :model-value="state.profile" class="min-w-34" :class="[control]" @update:model-value="write({ profile: String($event) })">
          <NativeSelectOption value="all">
            {{ allOption }}
          </NativeSelectOption>
          <NativeSelectOption v-for="profile in profileOptions" :key="profile" :value="profile">
            {{ shownText(profile) }}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <div :class="field">
        <label :for="`${id}-level`" :class="label">{{ filterLabels.level }}</label>
        <NativeSelect :id="`${id}-level`" :model-value="state.level" class="min-w-34" :class="[control]" @update:model-value="write({ level: String($event) as FilterState['level'] })">
          <NativeSelectOption v-for="option in levelOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <div :class="field">
        <label :for="`${id}-path`" :class="label">{{ filterLabels.path }}</label>
        <Input :id="`${id}-path`" :model-value="path" :placeholder="pathPlaceholder" autocomplete="off" spellcheck="false" class="w-52 max-sm:w-auto max-sm:min-w-0 max-sm:flex-1" :class="[control]" @update:model-value="typePath" />
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
      <div class="flex items-center gap-2">
        <Switch :id="`${id}-discarded`" class="h-6 w-10 px-1" :model-value="state.discarded" @update:model-value="write({ discarded: $event })" />
        <label :for="`${id}-discarded`">{{ showDiscarded }}</label>
      </div>
      <div :class="field">
        <label :for="`${id}-sort`" :class="label">{{ filterLabels.sort }}</label>
        <NativeSelect :id="`${id}-sort`" :model-value="sort" class="min-w-48" :class="[control]" @update:model-value="go(q, parseSort($event))">
          <NativeSelectOption v-for="option in sortOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <p v-if="shown !== undefined && total !== undefined" class="text-muted-foreground ml-auto tabular-nums max-sm:ml-0" aria-live="polite">
        {{ shownOf(shown, total) }}
      </p>
      <Button v-if="filtered" type="button" variant="link" size="sm" class="h-6 px-1" @click="clearFilters">
        {{ chipWords.clear }}
      </Button>
    </div>

    <div v-if="chips.length > 0" class="flex flex-wrap gap-2">
      <span v-for="(chip, index) in chips" :key="chip.key" data-chip class="bg-muted inline-flex h-7 items-center gap-1 rounded-sm pr-1 pl-2.5 text-xs/4 font-medium">
        {{ chip.words }}
        <button type="button" :aria-label="removeFilter(chip.words)" class="text-muted-foreground hover:bg-card hover:text-foreground inline-grid size-6 place-items-center rounded-sm" @click="removeChip(chip.change, index)">
          <X class="size-3.5" aria-hidden="true" />
        </button>
      </span>
    </div>
  </div>
</template>
