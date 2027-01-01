<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Checkbox } from '~/components/ui/checkbox'
import { Label } from '~/components/ui/label'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { saveFile } from '~/lib/save-file'
import { casesWords, findingsWords, leftOutWords, publicViewWords, exportWords as words } from '~/lib/words/exports'
import { agreementOfTwo, labelsCard } from '~/lib/words/labels'
import { failureWords } from '~/lib/words/problems'

/**
 * The files of a project, each with what it would hold now. A file is read whole and then given to the browser, and not opened as a
 * link, so that a refusal is said here in the platform's words and a file is said to be downloaded only when it came. The buttons do
 * not wait for the counts, nor go when they did not load; a file that is known to be empty has none.
 */
const props = defineProps<{ project: string }>()

type File = 'findings' | 'tune' | 'held-out'
type Part = 'findings' | 'cases'

const { can } = useSession()
const id = useId()
const suppressed = ref(false)
const fetching = ref<File>()
const saved = ref<{ part: Part, name: string }>()
const refused = ref<{ part: Part, code: string, words: string }>()

const load = useLoad(words.loading, async () => {
  const { data } = await api.GET('/v1/projects/{project}/exports', { params: { path: { project: props.project } } })
  if (data === undefined) {
    throw new Error('the platform answered with nothing')
  }
  return data
})
const held = computed(() => load.data.value)
const failed = computed(() => load.error.value !== undefined)

const noFinding = computed(() => held.value !== undefined && held.value.sarif.results + held.value.sarif.dismissed === 0)
const onlySetAside = computed(() => held.value !== undefined && held.value.sarif.results === 0 && !suppressed.value)
const setAside = computed(() => held.value === undefined || held.value.sarif.dismissed > 0)
const findingsNotes = computed(() => held.value === undefined
  ? []
  : [...leftOutWords('findings', held.value.sarif.leftOut), publicViewWords(held.value.publicViews)].filter(line => line !== ''))

const splits = computed(() => (['tune', 'held-out'] as const).map(split => ({
  split,
  held: split === 'tune' ? held.value?.benchCases.tune : held.value?.benchCases.heldOut,
})))
const noCase = computed(() => splits.value.every(({ held: file }) => file?.cases === 0))
const casesNotes = computed(() => held.value === undefined
  ? []
  : [...leftOutWords('cases', held.value.benchCases.leftOut), ...noCase.value ? [] : [agreementOfTwo(held.value.agreement)]])

async function read(file: File): Promise<Blob | undefined> {
  const path = { project: props.project }
  const { data } = file === 'findings'
    ? await api.GET('/v1/projects/{project}/exports/sarif', { params: { path, query: suppressed.value ? { suppressed: true } : {} }, parseAs: 'blob' })
    : await api.GET('/v1/projects/{project}/exports/bench-cases', { params: { path, query: { split: file } }, parseAs: 'blob' })
  return data
}

async function take(file: File) {
  const part = file === 'findings' ? 'findings' : 'cases'
  fetching.value = file
  saved.value = undefined
  refused.value = undefined
  try {
    const content = await read(file)
    if (content === undefined) {
      throw new Error('the platform answered with nothing')
    }
    const name = file === 'findings' ? `${props.project}.sarif` : `${props.project}-${file}.yaml`
    saveFile(content, name)
    saved.value = { part, name }
  } catch (error) {
    refused.value = error instanceof ApiProblem
      ? { part, code: error.code, words: error.title }
      : { part, code: '', words: failureWords(words.failed, error) }
  } finally {
    fetching.value = undefined
  }
}

const waits = (file: File) => fetching.value !== undefined && fetching.value !== file ? 'true' : undefined
// Nothing until a file came: its region is then out of sight and still there, so that a screen reader announces the words.
const savedWords = (part: Part) => saved.value?.part === part ? words.saved(saved.value.name) : ''
</script>

<template>
  <div class="grid gap-5 text-[0.9375rem]">
    <ProblemNotice v-if="failed" bare :message="load.words.value" @reload="load.reload()" />
    <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
    <p v-else-if="held === undefined" role="status" class="min-h-5 text-muted-foreground">
      {{ load.words.value }}
    </p>

    <section :aria-labelledby="`${id}-findings`" class="border-t border-border pt-5">
      <h3 :id="`${id}-findings`" class="qp-heading">
        {{ words.findings.title }}
      </h3>
      <p class="text-muted-foreground">
        {{ words.findings.use }}
      </p>
      <p v-if="noFinding" class="mt-3.5">
        {{ words.findings.none }}
      </p>
      <template v-else>
        <div class="mt-3.5 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
          <p v-if="held" class="min-w-0">
            {{ findingsWords(held.sarif, suppressed) }}
          </p>
          <Button v-if="!onlySetAside" type="button" variant="outline" class="ml-auto h-auto min-h-10 py-1 whitespace-normal max-sm:w-full" :busy="fetching === 'findings'" :aria-disabled="waits('findings')" @click="take('findings')">
            {{ words.findings.download }}
          </Button>
        </div>
        <template v-if="setAside">
          <Label :for="`${id}-suppressed`" class="mt-3 cursor-pointer items-start gap-2.5 text-[0.9375rem] leading-5">
            <Checkbox :id="`${id}-suppressed`" :model-value="suppressed" :aria-describedby="`${id}-suppressed-note`" class="size-6" @update:model-value="suppressed = $event === true" />
            <span class="pt-0.5">{{ words.findings.suppressed(held?.sarif.dismissed) }}</span>
          </Label>
          <p :id="`${id}-suppressed-note`" class="mt-0.5 pl-[2.125rem] text-muted-foreground">
            {{ words.findings.suppressedNote }}
          </p>
        </template>
      </template>
      <p v-if="refused?.part === 'findings'" role="alert" class="mt-2 text-destructive">
        <ShownText :text="refused.words" />
      </p>
      <p role="status" :class="savedWords('findings') ? 'mt-2' : 'sr-only'">
        {{ savedWords('findings') }}
      </p>
      <ul v-if="findingsNotes.length > 0" class="mt-4 grid list-disc gap-[0.1875rem] pl-[1.125rem] text-muted-foreground">
        <li v-for="line in findingsNotes" :key="line">
          <ShownText :text="line" />
        </li>
      </ul>
    </section>

    <section :aria-labelledby="`${id}-cases`" class="border-t border-border pt-5">
      <h3 :id="`${id}-cases`" class="qp-heading">
        {{ words.cases.title }}
      </h3>
      <p class="text-muted-foreground">
        {{ words.cases.use }}
      </p>
      <template v-if="noCase">
        <p class="mt-3.5">
          {{ words.cases.none }}
        </p>
        <RouterLink v-if="can('decisions.write', project)" :to="{ name: 'blind-labels', params: { project } }" class="inline-flex min-h-6 items-center font-medium">
          {{ labelsCard.go }}
        </RouterLink>
      </template>
      <template v-else>
        <div v-for="file in splits" :key="file.split" class="mt-3.5 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
          <p v-if="file.held" class="min-w-0">
            {{ casesWords(file.split, file.held) }}
          </p>
          <Button v-if="file.held?.cases !== 0" type="button" variant="outline" class="ml-auto h-auto min-h-10 py-1 whitespace-normal max-sm:w-full" :busy="fetching === file.split" :aria-disabled="waits(file.split)" @click="take(file.split)">
            {{ words.cases.downloads[file.split] }}
          </Button>
        </div>
      </template>
      <template v-if="refused?.part === 'cases'">
        <p role="alert" class="mt-2 text-destructive">
          <ShownText :text="refused.words" />
        </p>
        <RouterLink v-if="refused.code === 'export.no-repository' && can('projects.write', project)" :to="{ name: 'project-settings', params: { project } }" class="inline-flex min-h-6 items-center font-medium">
          {{ words.settings }}
        </RouterLink>
      </template>
      <p role="status" :class="savedWords('cases') ? 'mt-2' : 'sr-only'">
        {{ savedWords('cases') }}
      </p>
      <ul v-if="!noCase || casesNotes.length > 0" class="mt-4 grid list-disc gap-[0.1875rem] pl-[1.125rem] text-muted-foreground">
        <li v-if="!noCase">
          {{ words.cases.heldOutNote }}
        </li>
        <li v-for="line in casesNotes" :key="line">
          <ShownText :text="line" />
        </li>
      </ul>
    </section>
  </div>
</template>
