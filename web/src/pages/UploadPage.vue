<script setup lang="ts">
import type { UploadOutcome } from '~/lib/words/upload'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Select } from '~/components/ui/select'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { uploadResult } from '~/lib/upload'
import { deniedWords as deniedSentence, failureWords, problemTitle } from '~/lib/words/problems'
import { chooseUploadProject, unknownUploadProject, uploadWords } from '~/lib/words/upload'
import { sizeWords } from '~/lib/words/values'

/**
 * The upload (Decision 34): a result of quorum, chosen with the button or dropped on the zone,
 * kept exactly as it is, and what became of it in the platform's own words. A person whose role
 * cannot upload is told which role can, in place of the zone. At `/projects/<project>/upload` the project is the
 * address's, and a choice in the select moves the address, while a project the list does not hold is said and
 * never replaced by another; at `/upload`, which no project owns yet, the select chooses.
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
const route = useRoute()
const { me, can } = useSession()
const projects = useProjects()

const chosen = ref('')
const routed = computed(() => typeof route.params.project === 'string' ? route.params.project : undefined)
// What the chooser offers: the projects that take results, and the archived one the address names, which the platform refuses in its words.
const slugs = computed(() => (projects.list.value ?? []).filter(project => project.archivedAt === undefined || project.slug === routed.value).map(project => project.slug))
watch([slugs, routed], ([known, wanted]) => {
  if (known.length === 0 && projects.list.value) {
    // No project yet: the first run says how to add one.
    void router.replace('/')
  } else if (wanted !== undefined) {
    // A project the list does not hold is never swapped for another: the page says so (`unknown`).
    chosen.value = known.includes(wanted) ? wanted : ''
  } else if (!known.includes(chosen.value)) {
    chosen.value = known[0] ?? ''
  }
}, { immediate: true })

// The list loaded and does not hold the address's project: nothing here may be uploaded to another in its place.
const unknown = computed(() => routed.value !== undefined && projects.list.value !== null && !slugs.value.includes(routed.value))

// A choice of the person's, which a project's address follows, so that the crumbs and the sidebar say the same.
function choose(slug: string) {
  chosen.value = slug
  if (routed.value !== undefined && slug !== routed.value) {
    void router.replace({ name: 'upload', params: { project: slug } })
  }
}

const canUpload = computed(() => can('runs.upload'))
const denied = computed(() => ({ role: me.value?.role ?? '', action: 'upload', can: rolesWith('runs.upload') }))
const deniedWords = computed(() => deniedSentence(denied.value))

const phase = ref<Phase>({ state: 'idle' })
// An upload runs from its reading to its answer: the zone, the button and the select wait for it.
const busy = computed(() => phase.value.state === 'reading' || phase.value.state === 'uploading')
const picker = useTemplateRef<HTMLInputElement>('picker')
const over = ref(false)

function unreached(error: unknown): Phase {
  return { state: 'unreached', words: failureWords('The upload did not reach the platform', error) }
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
    // The list the shell holds has not the run: the sidebar, the switcher and the overview read it again.
    void projects.refresh()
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
    <p class="mt-2 text-muted-foreground">
      Run quorum anywhere with -f json, then drop its result here, or choose the file.
    </p>

    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" class="mt-4" />
    <div v-else-if="routed !== undefined && unknown" class="mt-4 flex flex-col items-start gap-2" role="status">
      <p><ShownText :text="unknownUploadProject(routed)" /></p>
      <RouterLink :to="{ name: 'upload-chooser' }" class="underline">
        {{ chooseUploadProject }}
      </RouterLink>
    </div>
    <template v-else-if="slugs.length > 0">
      <div class="mt-4">
        <Select :model-value="chosen" label="Project" :options="slugs" :disabled="busy" @update:model-value="choose" />
      </div>

      <p v-if="!canUpload" class="mt-4 rounded-md border border-border bg-card p-3">
        {{ deniedWords }}
      </p>
      <div
        v-else
        data-testid="drop-zone"
        :aria-disabled="busy"
        class="mt-4 flex flex-col items-center gap-3 rounded border-2 border-dashed p-8" :class="[over ? 'border-link bg-selected' : 'border-border', { 'opacity-50': busy }]"
        @dragover.prevent="over = !busy"
        @dragleave="over = false"
        @drop.prevent="dropped"
      >
        <p>Drop result.json here</p>
        <Button :disabled="busy" @click="picker?.click()">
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
            <RouterLink :to="{ name: 'run', params: { project: phase.project, run: phase.run } }" class="underline">
              {{ phase.link }}
            </RouterLink>
          </p>
        </template>
        <p v-else-if="phase.state === 'refused' || phase.state === 'unreached'">
          <ShownText :text="phase.words" />
        </p>
      </div>
    </template>
  </section>
</template>
