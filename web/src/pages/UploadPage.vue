<script setup lang="ts">
import type { ComponentPublicInstance } from 'vue'
import type { UploadOutcome, UploadWords } from '~/lib/words/upload'
import { Archive, CircleAlert, Upload } from '@lucide/vue'
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardFooter, CardHeader } from '~/components/ui/card'
import { FieldLabel } from '~/components/ui/field'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { Skeleton } from '~/components/ui/skeleton'
import { useAddressProject } from '~/composables/useAddressProject'
import { useArchiving } from '~/composables/useArchiving'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { ApiProblem } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { uploadResult } from '~/lib/upload'
import { lookingForProject, projectUnchecked } from '~/lib/words/dashboard'
import { deniedWords as deniedSentence, failureWords, problemTitle } from '~/lib/words/problems'
import { restoreAction } from '~/lib/words/projects'
import { archivedUpload, chooseUploadProject, unknownUploadProject, uploadAnother, uploadWords } from '~/lib/words/upload'
import { sizeWords } from '~/lib/words/values'

/**
 * The upload (the design's 5.8): a result of quorum, chosen with the button or dropped on the zone, kept exactly as it
 * is, and what became of it in the platform's own words. At `/projects/<project>/upload` the project is the address's:
 * a project the list does not hold is said and never replaced by another, an archived one takes no new result and an
 * admin may restore it, and a person whose role cannot upload is told which role can, in place of the zone. At
 * `/upload`, which no project owns yet, a select of the projects that take results chooses, and a choice goes to that
 * project's upload. Each answer is a card headed by what became of the result, with `Open run #<n>` where it names a run and
 * `Upload another`, which takes the card away and brings the zone back with the focus on its button (the zone's button
 * that was pressed is gone, so the page names the next place); a refusal is the kit's destructive alert. When an answer
 * takes the zone away under the focus, the focus goes to the card's first action, or to the alert.
 */
type Phase
  = | { state: 'idle' }
    | { state: 'reading', name: string }
    | { state: 'uploading', size: string }
    | { state: 'answered', words: UploadWords, project: string, run: number }
    | { state: 'refused', words: string }
    | { state: 'unreached', words: string }

const router = useRouter()
const route = useRoute()
const { can, canSomewhere, role } = useSession()
const projects = useProjects()
const { restore } = useArchiving()

const routed = computed(() => typeof route.params.project === 'string' ? route.params.project : undefined)
// The list loaded and does not hold the address's project: nothing here may be uploaded to another in its place, and the
// project is said unknown only once a read of the list that was asked for after the address was reached lacks it.
const address = useAddressProject(routed)
const project = address.project
const archived = computed(() => project.value?.archivedAt !== undefined)
// What the chooser offers: the projects that take results, and of those the ones the person may upload to, when there are any.
const active = computed(() => projects.active.value.map(listed => listed.slug))
const slugs = computed(() => canSomewhere('runs.upload') ? active.value.filter(slug => can('runs.upload', slug)) : active.value)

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

const canUpload = computed(() => routed.value === undefined ? canSomewhere('runs.upload') : can('runs.upload', routed.value))
// What the page holds a zone for: a project that takes results, and a person who may send one.
const takesResults = computed(() => project.value !== undefined && canUpload.value && !archived.value)
const denied = computed(() => ({ role: role(routed.value ?? active.value[0]), action: 'upload', can: rolesWith('runs.upload') }))
const deniedWords = computed(() => deniedSentence(denied.value))

const phase = ref<Phase>({ state: 'idle' })
// What an upload said is of the project it was made to: another project's page does not carry it.
watch(routed, () => {
  phase.value = { state: 'idle' }
})
// An upload runs from its reading to its answer: the zone and the button wait for it.
const busy = computed(() => phase.value.state === 'reading' || phase.value.state === 'uploading')
// An answer takes the zone's place until `Upload another`.
const answered = computed(() => phase.value.state === 'answered' || phase.value.state === 'refused' || phase.value.state === 'unreached')
const answerCard = useTemplateRef<ComponentPublicInstance>('answerCard')
const answerAlert = useTemplateRef<ComponentPublicInstance>('answerAlert')

// The zone leaves with the answer, and the `Choose a file` that held the focus (or that WebKit's click would have left it on the page) with it:
// the focus goes to the card's first action, else to the alert, unless the person has put it somewhere that stays.
watch(answered, async (now) => {
  if (!now) {
    return
  }
  await nextTick()
  if (focusLost()) {
    const card = answerCard.value?.$el as HTMLElement | undefined
    const target = card?.querySelector<HTMLElement>('a, button') ?? answerAlert.value?.$el as HTMLElement | undefined
    target?.focus()
  }
})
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
    // The words name the project as the rest of the app does, and the link leads to the project the result went to, whatever the address holds since.
    const name = projects.list.value?.find(listed => listed.slug === uploaded.project)?.name ?? uploaded.project
    phase.value = { state: 'answered', words: uploadWords(uploaded, name), project: uploaded.project, run: uploaded.outcome.run.number }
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

// The card's button is gone with the card: the zone is back, and the focus goes to its button.
async function uploadAnotherResult() {
  phase.value = { state: 'idle' }
  await nextTick()
  chooseButton.value?.$el.focus()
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
      <p v-if="takesResults" class="text-muted-foreground mt-1 text-sm">
        Run quorum anywhere with -f json, then drop its result here, or choose the file.
      </p>
    </header>

    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" />
    <div v-else-if="address.state.value === 'unknown' && routed !== undefined" class="flex flex-col items-start gap-2" role="status">
      <p><ShownText :text="unknownUploadProject(routed)" /></p>
      <RouterLink :to="{ name: 'upload-chooser' }" class="inline-flex min-h-6 items-center underline">
        {{ chooseUploadProject }}
      </RouterLink>
    </div>
    <ProblemNotice v-else-if="address.state.value === 'unread' && routed !== undefined" :message="projectUnchecked(routed)" @reload="address.check()" />
    <div v-else-if="address.state.value === 'looking' && routed !== undefined" class="flex flex-col gap-3">
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="address.slow.value" :text="lookingForProject(routed)" />
      </p>
      <Skeleton v-if="address.slow.value" class="h-24 w-full" />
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
        <Button v-if="can('projects.manage')" type="button" variant="outline" size="sm" :busy="restoring" @click="restoreProject">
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
        v-else-if="project && !answered"
        data-testid="drop-zone"
        :aria-disabled="busy"
        class="bg-muted/40 flex flex-col items-center gap-3 rounded-xl border-2 border-dashed p-8 text-center" :class="[over ? 'border-link bg-selected' : 'border-border', { 'opacity-50': busy }]"
        @dragover.prevent="over = !busy"
        @dragleave="over = false"
        @drop.prevent="dropped"
      >
        <Upload class="text-muted-foreground size-6" aria-hidden="true" />
        <p>Drop result.json here</p>
        <Button ref="chooseButton" :busy="busy" @click="picker?.click()">
          Choose a file
        </Button>
        <input ref="picker" type="file" accept=".json,application/json" class="sr-only" tabindex="-1" aria-hidden="true" :disabled="busy" @change="chosenFile">
      </div>

      <template v-if="takesResults">
        <div role="status" :class="phase.state === 'idle' || phase.state === 'refused' || phase.state === 'unreached' ? 'sr-only' : 'text-sm'">
          <p v-if="phase.state === 'reading'">
            Reading <ShownText :text="phase.name" />…
          </p>
          <p v-else-if="phase.state === 'uploading'">
            Uploading {{ phase.size }}…
          </p>
          <Card v-else-if="phase.state === 'answered'" ref="answerCard" class="gap-3 py-5 shadow-none">
            <CardHeader v-if="phase.words.title">
              <h2 class="leading-snug font-semibold wrap-anywhere">
                <ShownText :text="phase.words.title" />
              </h2>
            </CardHeader>
            <CardContent v-if="phase.words.lines.length > 0" class="flex flex-col gap-1">
              <p v-for="line in phase.words.lines" :key="line" class="wrap-anywhere">
                <ShownText :text="line" />
              </p>
            </CardContent>
            <CardFooter class="flex-wrap gap-2">
              <Button v-if="phase.words.link" as-child size="sm">
                <RouterLink :to="{ name: 'run', params: { project: phase.project, run: phase.run } }">
                  {{ phase.words.link }}
                </RouterLink>
              </Button>
              <Button type="button" variant="outline" size="sm" @click="uploadAnotherResult">
                {{ uploadAnother }}
              </Button>
            </CardFooter>
          </Card>
        </div>
        <Alert v-if="phase.state === 'refused' || phase.state === 'unreached'" ref="answerAlert" variant="destructive" tabindex="-1">
          <CircleAlert aria-hidden="true" />
          <AlertDescription class="wrap-anywhere">
            <ShownText :text="phase.words" />
          </AlertDescription>
          <Button type="button" variant="outline" size="sm" class="mt-2 justify-self-start" @click="uploadAnotherResult">
            {{ uploadAnother }}
          </Button>
        </Alert>
      </template>
    </div>
  </section>
</template>
