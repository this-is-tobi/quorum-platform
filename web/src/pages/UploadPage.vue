<script setup lang="ts">
import type { UploadOutcome } from '~/lib/words/upload'
import { Archive, Upload } from '@lucide/vue'
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { FieldLabel } from '~/components/ui/field'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { useArchiving } from '~/composables/useArchiving'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { uploadResult } from '~/lib/upload'
import { deniedWords as deniedSentence, failureWords, problemTitle } from '~/lib/words/problems'
import { restoreAction } from '~/lib/words/projects'
import { archivedUpload, chooseUploadProject, unknownUploadProject, uploadWords } from '~/lib/words/upload'
import { sizeWords } from '~/lib/words/values'

/**
 * The upload (the design's 5.8): a result of quorum, chosen with the button or dropped on the zone, kept exactly as it
 * is, and what became of it in the platform's own words. At `/projects/<project>/upload` the project is the address's:
 * a project the list does not hold is said and never replaced by another, an archived one takes no new result and an
 * admin may restore it, and a person whose role cannot upload is told which role can, in place of the zone. At
 * `/upload`, which no project owns yet, a select of the projects that take results chooses, and a choice goes to that
 * project's upload.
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
const { restore } = useArchiving()

const routed = computed(() => typeof route.params.project === 'string' ? route.params.project : undefined)
const project = computed(() => routed.value === undefined ? undefined : projects.list.value?.find(listed => listed.slug === routed.value))
// The list loaded and does not hold the address's project: nothing here may be uploaded to another in its place.
const unknown = computed(() => routed.value !== undefined && projects.list.value !== null && project.value === undefined)
const archived = computed(() => project.value?.archivedAt !== undefined)
// What the chooser offers: the projects that take results.
const slugs = computed(() => projects.active.value.map(listed => listed.slug))

watch([() => projects.list.value, routed], ([list, wanted]) => {
  if (list === null) {
    return
  }
  if (list.length === 0) {
    // No project yet: the first run says how to add one.
    void router.replace('/')
  } else if (wanted === undefined && slugs.value.length === 0) {
    // Every project is archived, so none takes a result: the projects page lists them, and an admin restores one there.
    void router.replace(router.hasRoute('projects') ? { name: 'projects' } : '/')
  }
}, { immediate: true })

// The select at `/upload` holds nothing but its prompt: a choice leaves for that project's upload.
const picked = ref('')
watch(picked, (slug) => {
  if (slug !== '') {
    void router.replace({ name: 'upload', params: { project: slug } })
  }
})

const canUpload = computed(() => can('runs.upload'))
const denied = computed(() => ({ role: me.value?.role ?? '', action: 'upload', can: rolesWith('runs.upload') }))
const deniedWords = computed(() => deniedSentence(denied.value))

const phase = ref<Phase>({ state: 'idle' })
// What an upload said is of the project it was made to: another project's page does not carry it.
watch(routed, () => {
  phase.value = { state: 'idle' }
})
// An upload runs from its reading to its answer: the zone and the button wait for it.
const busy = computed(() => phase.value.state === 'reading' || phase.value.state === 'uploading')
const picker = useTemplateRef<HTMLInputElement>('picker')
const chooseButton = useTemplateRef<InstanceType<typeof Button>>('chooseButton')
const over = ref(false)

function unreached(error: unknown): Phase {
  return { state: 'unreached', words: failureWords('The upload did not reach the platform', error) }
}

async function send(file: File) {
  const slug = project.value?.slug
  if (busy.value || slug === undefined) {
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
    const uploaded: UploadOutcome = await uploadResult(slug, file)
    // The list the shell holds has not the run: the sidebar, the switcher and the overview read it again.
    void projects.refresh()
    const { lines, link } = uploadWords(uploaded)
    // The link leads to the project the result went to, whatever the address holds since.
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

const restoring = ref(false)
const restoreRefusal = ref('')

// The project takes results again: the zone is drawn where the sentence was, and the button that was pressed is gone, so the focus goes to the zone's.
async function restoreProject() {
  if (project.value === undefined) {
    return
  }
  restoring.value = true
  restoreRefusal.value = ''
  try {
    await restore(project.value)
    await nextTick()
    chooseButton.value?.$el.focus()
  } catch (error) {
    restoreRefusal.value = error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)
  } finally {
    restoring.value = false
  }
}
</script>

<template>
  <section class="mx-auto flex max-w-2xl flex-col gap-6 py-4 sm:py-8">
    <header>
      <h1 class="text-xl font-semibold tracking-tight">
        Upload a result
      </h1>
      <p class="text-muted-foreground mt-1 text-sm">
        Run quorum anywhere with -f json, then drop its result here, or choose the file.
      </p>
    </header>

    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" />
    <div v-else-if="unknown && routed !== undefined" class="flex flex-col items-start gap-2" role="status">
      <p><ShownText :text="unknownUploadProject(routed)" /></p>
      <RouterLink :to="{ name: 'upload-chooser' }" class="inline-flex min-h-6 items-center underline">
        {{ chooseUploadProject }}
      </RouterLink>
    </div>
    <div v-else-if="project || slugs.length > 0" class="bg-card text-card-foreground flex flex-col gap-4 rounded-xl border p-5 shadow-xs sm:p-6">
      <dl v-if="project" class="flex flex-wrap gap-x-2 text-sm">
        <dt class="text-muted-foreground">
          Project
        </dt>
        <dd class="font-medium wrap-anywhere">
          <ShownText :text="project.name" />
        </dd>
      </dl>
      <div v-else class="flex flex-col gap-2">
        <FieldLabel for="upload-project">
          Project
        </FieldLabel>
        <NativeSelect id="upload-project" v-model="picked">
          <NativeSelectOption value="" disabled>
            {{ chooseUploadProject }}
          </NativeSelectOption>
          <NativeSelectOption v-for="slug in slugs" :key="slug" :value="slug">
            {{ slug }}
          </NativeSelectOption>
        </NativeSelect>
      </div>

      <div v-if="project && archived" class="bg-muted flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg border px-4 py-3 text-sm">
        <Archive class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
        <p class="min-w-0 flex-1">
          <ShownText :text="archivedUpload(project.name)" />
        </p>
        <Button v-if="can('projects.write')" type="button" variant="outline" size="sm" :disabled="restoring" @click="restoreProject">
          {{ restoreAction }}
        </Button>
        <p v-if="restoreRefusal" role="alert" class="basis-full">
          <ShownText :text="restoreRefusal" />
        </p>
      </div>
      <p v-else-if="!canUpload" class="bg-muted rounded-lg border px-4 py-3 text-sm">
        {{ deniedWords }}
      </p>
      <div
        v-else-if="project"
        data-testid="drop-zone"
        :aria-disabled="busy"
        class="bg-muted/40 flex flex-col items-center gap-3 rounded-xl border-2 border-dashed p-8 text-center" :class="[over ? 'border-link bg-selected' : 'border-border', { 'opacity-50': busy }]"
        @dragover.prevent="over = !busy"
        @dragleave="over = false"
        @drop.prevent="dropped"
      >
        <Upload class="text-muted-foreground size-6" aria-hidden="true" />
        <p>Drop result.json here</p>
        <Button ref="chooseButton" :disabled="busy" @click="picker?.click()">
          Choose a file
        </Button>
        <input ref="picker" type="file" accept=".json,application/json" class="sr-only" tabindex="-1" aria-hidden="true" :disabled="busy" @change="chosenFile">
      </div>

      <div
        v-if="project && canUpload && !archived"
        role="status"
        class="flex flex-col gap-1 text-sm"
        :class="phase.state === 'idle' ? 'sr-only' : 'bg-card rounded-lg border p-4'"
      >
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
            <RouterLink :to="{ name: 'run', params: { project: phase.project, run: phase.run } }" class="inline-flex min-h-6 items-center underline">
              {{ phase.link }}
            </RouterLink>
          </p>
        </template>
        <p v-else-if="phase.state === 'refused' || phase.state === 'unreached'" class="text-destructive">
          <ShownText :text="phase.words" />
        </p>
      </div>
    </div>
  </section>
</template>
