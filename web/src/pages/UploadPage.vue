<script setup lang="ts">
import type { UploadOutcome } from '~/lib/words/upload'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Select } from '~/components/ui/select'
import { useLoad } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { uploadResult } from '~/lib/upload'
import { deniedWords as deniedSentence, problemTitle } from '~/lib/words/problems'
import { uploadWords } from '~/lib/words/upload'
import { sizeWords } from '~/lib/words/values'

/**
 * The upload (Decision 34): a result of quorum, chosen with the button or dropped on the zone,
 * kept exactly as it is, and what became of it in the platform's own words. A person whose role
 * cannot upload is told which role can, in place of the zone.
 */
type Phase
  = | { state: 'idle' }
    | { state: 'reading', name: string }
    | { state: 'uploading', size: string }
    | { state: 'stored', project: string, lines: string[], run: number, link: string }
    | { state: 'told', lines: string[] }
    | { state: 'refused', words: string }
    | { state: 'unreached', words: string }

const router = useRouter()
const { me, can } = useSession()
const projects = useProjects()
const load = useLoad('the projects', () => projects.load())

const slugs = computed(() => (projects.list.value ?? []).map(project => project.slug))
const chosen = ref('')
watch(slugs, (known) => {
  if (known.length === 0 && projects.list.value) {
    // No project yet: the first run says how to add one.
    void router.replace('/')
  } else if (!known.includes(chosen.value)) {
    chosen.value = known[0] ?? ''
  }
}, { immediate: true })

const canUpload = computed(() => can('runs.upload'))
const denied = computed(() => ({ role: me.value?.role ?? '', action: 'upload', can: rolesWith('runs.upload') }))
const deniedWords = computed(() => deniedSentence(denied.value))

const phase = ref<Phase>({ state: 'idle' })
// An upload runs from its reading to its answer: the zone, the button and the select wait for it.
const busy = computed(() => phase.value.state === 'reading' || phase.value.state === 'uploading')
const picker = useTemplateRef<HTMLInputElement>('picker')
const over = ref(false)
const hasRun = computed(() => router.hasRoute('run'))

function unreached(error: unknown): Phase {
  return { state: 'unreached', words: `The upload did not reach the platform: ${error instanceof Error ? error.message : String(error)}. Try again.` }
}

async function send(file: File) {
  if (busy.value) {
    return
  }
  phase.value = { state: 'reading', name: file.name }
  try {
    // A file the browser cannot read fails here, with its own words, before any request.
    await file.slice(0, 1).arrayBuffer()
  } catch (error) {
    phase.value = unreached(error)
    return
  }
  phase.value = { state: 'uploading', size: sizeWords(file.size) }
  try {
    const uploaded: UploadOutcome = await uploadResult(chosen.value, file)
    const { lines, link } = uploadWords(uploaded)
    // The link leads to the project the result went to, whatever the select holds since.
    phase.value = uploaded.outcome.status === 'read' && link !== undefined
      ? { state: 'stored', project: uploaded.project, lines, run: uploaded.outcome.run.number, link }
      : { state: 'told', lines }
  } catch (error) {
    phase.value = error instanceof ApiProblem
      ? { state: 'refused', words: `Refused: ${problemTitle(error, denied.value)}` }
      : unreached(error)
  }
}

function chosenFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) {
    void send(file)
  }
}

function dropped(event: DragEvent) {
  over.value = false
  const file = event.dataTransfer?.files[0]
  if (file) {
    void send(file)
  }
}
</script>

<template>
  <section class="mx-auto max-w-2xl py-8">
    <h1 class="text-2xl font-semibold">
      Upload a result
    </h1>
    <p class="mt-2 text-muted">
      Run quorum anywhere with -f json, then drop its result here, or choose the file.
    </p>

    <p v-if="load.words.value" role="status" class="mt-4 text-sm text-muted">
      <ShownText :text="load.words.value" />
    </p>
    <template v-else-if="slugs.length > 0">
      <div class="mt-4">
        <Select v-model="chosen" label="Project" :options="slugs" :disabled="busy" />
      </div>

      <p v-if="!canUpload" class="mt-4 rounded border border-border bg-surface p-3">
        {{ deniedWords }}
      </p>
      <div
        v-else
        data-testid="drop-zone"
        :aria-disabled="busy"
        class="mt-4 flex flex-col items-center gap-3 rounded border-2 border-dashed p-8" :class="[over ? 'border-accent bg-surface' : 'border-border', { 'opacity-50': busy }]"
        @dragover.prevent="over = !busy"
        @dragleave="over = false"
        @drop.prevent="dropped"
      >
        <p>Drop result.json here</p>
        <Button variant="primary" :disabled="busy" @click="picker?.click()">
          Choose a file
        </Button>
        <input ref="picker" type="file" accept=".json,application/json" class="sr-only" tabindex="-1" aria-hidden="true" :disabled="busy" @change="chosenFile">
      </div>

      <div class="mt-4 flex flex-col gap-1" role="status">
        <template v-if="phase.state === 'reading'">
          <p>Reading <ShownText :text="phase.name" />…</p>
        </template>
        <template v-else-if="phase.state === 'uploading'">
          <p>Uploading {{ phase.size }}…</p>
        </template>
        <template v-else-if="phase.state === 'stored' || phase.state === 'told'">
          <p v-for="line in phase.lines" :key="line">
            <ShownText :text="line" />
          </p>
          <p v-if="phase.state === 'stored'">
            <RouterLink v-if="hasRun" :to="{ name: 'run', params: { project: phase.project, run: phase.run } }" class="underline">
              {{ phase.link }}
            </RouterLink>
            <template v-else>
              {{ phase.link }}
            </template>
          </p>
        </template>
        <p v-else-if="phase.state === 'refused' || phase.state === 'unreached'">
          <ShownText :text="phase.words" />
        </p>
      </div>
    </template>
  </section>
</template>
