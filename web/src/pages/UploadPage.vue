<script setup lang="ts">
import type { ComponentPublicInstance } from 'vue'
import type { UploadOutcome, UploadWords } from '~/lib/words/upload'
import type { components } from '~/types/api'
import { CircleAlert } from '@lucide/vue'
import { computed, nextTick, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import ArchiveBanner from '~/components/ArchiveBanner.vue'
import HalfCircle from '~/components/HalfCircle.vue'
import KeptMarks from '~/components/KeptMarks.vue'
import PageHead from '~/components/PageHead.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { FieldLabel } from '~/components/ui/field'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { Skeleton } from '~/components/ui/skeleton'
import { useAddressProject } from '~/composables/useAddressProject'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { longDuration, useToast } from '~/composables/useToast'
import { ApiProblem } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { freeSeats, pageRoom } from '~/lib/seats'
import { shownText } from '~/lib/shown-text'
import { uploadResult } from '~/lib/upload'
import { lookingForProject, projectUnchecked } from '~/lib/words/dashboard'
import { deniedWords as deniedSentence, failureWords, problemTitle } from '~/lib/words/problems'
import { ciAnchor } from '~/lib/words/shell'
import { archivedUpload, chooseUploadProject, lateUpload, makeCommand, readingWords, readNote, unknownUploadProject, uploadAnother, uploadingWords, uploadPage, uploadWords } from '~/lib/words/upload'
import { sizeWords } from '~/lib/words/values'

/**
 * The upload (the design's 5.8): a result of quorum, chosen with the button or dropped on the zone, kept exactly as it
 * is, and what became of it in the platform's own words, with how to make one beside it: the command names the project's
 * default branch, and the lead's way to CI's results is for who may manage CI's trust. At `/projects/<project>/upload`
 * the project is the address's: a project the list does not hold is said and never replaced by another, an archived one
 * takes no new result and an admin may restore it, and a person whose role cannot upload is told which role can, in place
 * of the zone. At `/upload`, which no project owns yet, a select of the projects that take results chooses, and a choice
 * goes to that project's upload. While an upload runs, what it is doing stands in the zone's place. Each answer is a sheet
 * headed by what became of the result, with `Open run #<n>` where it names a run and `Upload another`, which takes the
 * sheet away and brings the zone back with the focus on its button (the zone's button that was pressed is gone, so the
 * page names the next place); a refusal is the kit's destructive alert. When the zone goes from under the focus, the
 * focus goes to the words that took its place, then to the sheet's first action, or to the alert. An answer that comes once
 * the page was left, or is another project's, or has no place left for it (the project archived meanwhile, or the role
 * lost), is a toast instead, which names the project the upload was made to and leads to the run it names: nothing of it is
 * drawn, and nothing is said once the session that sent the file is over.
 */
type Project = components['schemas']['Project']
type Me = components['schemas']['Me']
type Answer
  = | { state: 'answered', words: UploadWords, status: UploadOutcome['outcome']['status'], project: string, run: number }
    | { state: 'refused', words: string }
    | { state: 'unreached', words: string }
type Phase
  = | { state: 'idle' }
    | { state: 'reading', name: string }
    | { state: 'uploading', size: string }
    | Answer

const router = useRouter()
const route = useRoute()
const { can, canSomewhere, role, config, me } = useSession()
const projects = useProjects()
// The app's toasts, not the page's: these are said once the page is gone, and stay as it goes.
const { say, fail, partly } = useToast()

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
    void router.replace('/')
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
// At `/upload`, a person who may send a result and has a project to send it to reads what the page is for.
const chooses = computed(() => routed.value === undefined && canUpload.value && slugs.value.length > 0)
// Who a person is on a project, as it is now, for the sentence that says their role cannot upload.
const deniedOn = (slug: string | undefined) => ({ role: role(slug), action: 'upload', can: rolesWith('runs.upload') })
const deniedWords = computed(() => deniedSentence(deniedOn(routed.value ?? active.value[0])))
const range = computed(() => config.value?.quorum)
const command = computed(() => makeCommand(project.value?.defaultBranch))
// The way to what CI sends is for who may manage CI's trust: the section it leads to refuses anyone else.
const managesTrust = computed(() => project.value !== undefined && can('projects.write', project.value.slug))

const phase = ref<Phase>({ state: 'idle' })
// The router keeps this one component from one project's upload page to the next: what it shows is of one visit, which a
// move to another project, or away, ends. Counted at once (`sync`): an answer that came before the watcher's turn would be
// drawn and then cleared, and never said.
let visit = 0
// What an upload said is of the project it was made to: another project's page does not carry it.
watch(routed, () => {
  visit++
  phase.value = { state: 'idle' }
}, { flush: 'sync' })
onBeforeUnmount(() => {
  visit++
})
// An upload runs from its reading to its answer.
const busy = computed(() => phase.value.state === 'reading' || phase.value.state === 'uploading')
// An answer takes the zone's place until `Upload another`.
const answered = computed(() => phase.value.state === 'answered' || phase.value.state === 'refused' || phase.value.state === 'unreached')
const statusRegion = useTemplateRef<HTMLElement>('statusRegion')
const answerSheet = useTemplateRef<HTMLElement>('answerSheet')
const answerAlert = useTemplateRef<ComponentPublicInstance>('answerAlert')

// The zone leaves while an upload runs, and the `Choose a file` that held the focus (or that WebKit's click would have left it on the page)
// with it: the focus goes to the words in its place, unless the person has put it somewhere that stays.
watch(busy, async (now) => {
  if (!now) {
    return
  }
  await nextTick()
  if (focusLost()) {
    statusRegion.value?.focus()
  }
})

// Then to the sheet's first action, else to the alert: from those words, which are no longer drawn as a place, or from nowhere.
watch(answered, async (now) => {
  if (!now) {
    return
  }
  await nextTick()
  if (focusLost() || document.activeElement === statusRegion.value) {
    const target = answerSheet.value?.querySelector<HTMLElement>('a, button') ?? answerAlert.value?.$el as HTMLElement | undefined
    target?.focus()
  }
})
const picker = useTemplateRef<HTMLInputElement>('picker')
const chooseButton = useTemplateRef<InstanceType<typeof Button>>('chooseButton')
const over = ref(false)
const seating = freeSeats(23, pageRoom)

function unreached(error: unknown): Answer {
  return { state: 'unreached', words: failureWords('The upload did not reach the platform', error) }
}

// What became of a file sent to a project. `progress` hears what is being done of it meanwhile.
async function upload(file: File, to: Project, progress: (running: Phase) => void): Promise<Answer> {
  progress({ state: 'reading', name: file.name })
  try {
    // A file the browser cannot read fails here, with its own words, before any request.
    await file.slice(0, 1).arrayBuffer()
  } catch (error) {
    return unreached(error)
  }
  progress({ state: 'uploading', size: sizeWords(file.size) })
  try {
    const uploaded: UploadOutcome = await uploadResult(to.slug, file)
    // The list the shell holds has not the run: the bar, the switcher and the projects page read it again.
    void projects.refresh()
    const { status, run } = uploaded.outcome
    return { state: 'answered', words: uploadWords(uploaded, to.name), status, project: uploaded.project, run: run.number }
  } catch (error) {
    return error instanceof ApiProblem
      ? { state: 'refused', words: `Refused: ${problemTitle(error, deniedOn(to.slug))}` }
      : unreached(error)
  }
}

// The way from a toast to a run. The toast that was pressed leaves with the focus, which the router, finding it still on the
// toast, leaves there: the page's content takes it, as after any other change of page.
async function openRunOf(project: string, run: number) {
  await router.push({ name: 'run', params: { project, run } })
  await nextTick()
  if (focusLost()) {
    document.getElementById('main')?.focus({ preventScroll: true })
  }
}

// The words the page would have drawn, said once it is gone, with the way to the run they name. Nothing else says them, so
// they stay as long whether or not they name a run.
function sayElsewhere({ slug, name }: Project, answer: Answer) {
  if (answer.state !== 'answered') {
    fail(shownText(lateUpload(name, answer.words)), undefined, longDuration)
    return
  }
  const { words: { title, link }, status, run } = answer
  const open = link === undefined ? undefined : { label: link, run: () => void openRunOf(slug, run) }
  if (status === 'read') {
    // A stored run's head names its project already.
    say(shownText(title!), open, longDuration)
  } else {
    partly(shownText(lateUpload(name, title)), open, longDuration)
  }
}

// A session that ended, or a sign-out, leaves nothing to say to whoever is at the screen next.
function stillSignedIn(sender: Me | null): boolean {
  const now = me.value
  return now !== null && now.subject === sender?.subject && now.issuerHost === sender.issuerHost
}

async function send(file: File) {
  const to = project.value
  if (busy.value || to === undefined) {
    return
  }
  // What the answer is said by is taken now: the address, the list and the session may be others when it comes.
  const mine = visit
  const sender = me.value
  const answer = await upload(file, to, (running) => {
    if (mine === visit) {
      phase.value = running
    }
  })
  // Drawn on the visit that sent the file, while its page still has the place: a project archived meanwhile, or a role lost,
  // takes it away.
  if (mine === visit && takesResults.value) {
    phase.value = answer
    return
  }
  if (mine === visit) {
    phase.value = { state: 'idle' }
  }
  if (stillSignedIn(sender)) {
    sayElsewhere(to, answer)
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

// The sheet's button is gone with the sheet: the zone is back, and the focus goes to its button.
async function uploadAnotherResult() {
  phase.value = { state: 'idle' }
  await nextTick()
  chooseButton.value?.$el.focus()
}

// The project takes results again: the zone is drawn where the banner was, and the focus goes to its button.
function focusZone() {
  chooseButton.value?.$el.focus()
}

// The zone's shape, which the words of a running upload take over in its place.
const zone = 'flex flex-col items-center rounded-[22px] border-2 bg-card px-7 text-center text-card-foreground'
</script>

<template>
  <section class="flex flex-col gap-8">
    <PageHead :title="uploadPage.title">
      <template #lead>
        <p v-if="takesResults || chooses">
          {{ uploadPage.lead }}<template v-if="takesResults && project && managesTrust">
            {{ ' ' }}{{ uploadPage.ciBefore }}<RouterLink :to="{ name: 'project-settings', params: { project: project.slug }, hash: `#${ciAnchor}` }" class="font-semibold underline underline-offset-3">{{ uploadPage.ciLink }}</RouterLink>.
          </template>
        </p>
      </template>
    </PageHead>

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
    <div v-else-if="project || slugs.length > 0" class="grid items-start gap-x-13 gap-y-8" :class="takesResults ? 'min-[58.75rem]:grid-cols-[minmax(0,1fr)_21.25rem]' : 'max-w-2xl'">
      <div class="flex min-w-0 flex-col gap-4">
        <div v-if="!project" class="flex max-w-sm flex-col gap-2">
          <FieldLabel for="upload-project">
            {{ uploadPage.project }}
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

        <ArchiveBanner v-if="project && archived" :key="project.slug" :project="project" :words="archivedUpload(project.name)" :restored="focusZone" />
        <p v-else-if="!canUpload" class="rounded-lg border bg-muted px-4 py-3 text-sm">
          {{ deniedWords }}
        </p>
        <div
          v-else-if="project && phase.state === 'idle'"
          data-testid="drop-zone"
          class="gap-4 pt-11 pb-9.5"
          :class="[zone, over ? 'border-solid border-link' : 'border-dashed border-input']"
          @dragover.prevent="over = true"
          @dragleave="over = false"
          @drop.prevent="dropped"
        >
          <HalfCircle aria-hidden="true" label="" :seating="seating" class="w-[min(330px,80%)]" />
          <p class="text-lg font-semibold">
            {{ uploadPage.drop }}
          </p>
          <Button ref="chooseButton" type="button" @click="picker?.click()">
            {{ uploadPage.choose }}
          </Button>
          <input ref="picker" type="file" accept=".json,application/json" class="sr-only" tabindex="-1" aria-hidden="true" @change="chosenFile">
        </div>

        <template v-if="takesResults">
          <!-- A file dropped where the zone was would leave the app for it: the words that stand there take the drop and do nothing with it. -->
          <div
            ref="statusRegion"
            role="status"
            :tabindex="busy ? -1 : undefined"
            :class="busy ? [zone, 'min-h-72 justify-center border-dashed border-input text-lg font-semibold wrap-anywhere'] : phase.state !== 'answered' && 'sr-only'"
            @dragover.prevent
            @drop.prevent
          >
            <p v-if="phase.state === 'reading'">
              <ShownText :text="readingWords(phase.name)" />
            </p>
            <p v-else-if="phase.state === 'uploading'">
              {{ uploadingWords(phase.size) }}
            </p>
            <div v-else-if="phase.state === 'answered'" ref="answerSheet" data-answer class="qp-sheet px-4.5 py-5 text-card-foreground min-[58.75rem]:px-7 min-[58.75rem]:py-6.5">
              <h2 v-if="phase.words.title" class="qp-heading wrap-anywhere">
                <ShownText :text="phase.words.title" />
              </h2>
              <p v-if="phase.words.source" class="mt-1 text-muted-foreground wrap-anywhere">
                <ShownText :text="phase.words.source" />
              </p>
              <ul v-if="phase.words.profiles.length > 0" class="@container mt-5 border-b">
                <li v-for="line in phase.words.profiles" :key="line.profile" class="grid gap-x-4 gap-y-1 border-t py-2.75 @min-[30rem]:grid-cols-[9.375rem_minmax(0,1fr)] @min-[30rem]:items-center">
                  <b class="font-semibold wrap-anywhere"><ShownText :text="line.profile" /></b>
                  <div class="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1.5">
                    <KeptMarks :kept="line.kept" :all="phase.words.profiles.map(profile => profile.kept)" />
                    <span class="text-muted-foreground wrap-anywhere">{{ line.words }}</span>
                  </div>
                </li>
              </ul>
              <div class="mt-5 flex flex-wrap gap-2">
                <Button v-if="phase.words.link" as-child>
                  <RouterLink :to="{ name: 'run', params: { project: phase.project, run: phase.run } }">
                    {{ phase.words.link }}
                  </RouterLink>
                </Button>
                <Button type="button" variant="outline" @click="uploadAnotherResult">
                  {{ uploadAnother }}
                </Button>
              </div>
            </div>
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

      <section v-if="takesResults" aria-labelledby="upload-make" class="flex min-w-0 flex-col gap-3">
        <h2 id="upload-make" class="qp-heading">
          {{ uploadPage.makeOne }}
        </h2>
        <pre tabindex="0" role="region" :aria-label="uploadPage.commandName" class="overflow-x-auto rounded-[14px] border border-(--qp-sheet-edge) bg-card px-5 py-4 font-mono text-[0.84375rem]/[1.65] text-card-foreground select-all"><code>{{ command }}</code></pre>
        <p v-if="range" class="text-sm text-muted-foreground">
          {{ readNote(range.first, range.last) }}
        </p>
      </section>
    </div>
  </section>
</template>
