<script setup lang="ts">
import type { LabelValue } from '~/lib/words/labels'
import type { components } from '~/types/api'
import { ExternalLink, EyeOff, FileCode } from '@lucide/vue'
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import EvidenceRows from '~/components/EvidenceRows.vue'
import LabelQuestion from '~/components/LabelQuestion.vue'
import LabelReveal from '~/components/LabelReveal.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectFrame from '~/components/ProjectFrame.vue'
import ShownText from '~/components/ShownText.vue'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import { useAddressProject } from '~/composables/useAddressProject'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { usePageToasts } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { excerptWords, headSeparator, placeWords } from '~/lib/words/finding'
import { viewOnForge } from '~/lib/words/forge'
import { labelWords, nothingToLabel, progressWords } from '~/lib/words/labels'
import { deniedWords, failureWords, problemTitle } from '~/lib/words/problems'
import { pageNames } from '~/lib/words/shell'

/**
 * Where a person says whether a finding's claim is true before they are shown what the panel said of it: the claim, where it is, the
 * code it cites and the related code, and one question. The platform sends nothing else of the finding before the answer, not even
 * its number, so the page has nothing to hide. The answer brings the verdict, in the question's place, and `Next finding` the next
 * claim, with nothing of the last one left in the page.
 *
 * A finding the person answered or decided on elsewhere since is gone past, and a toast says so. The focus goes to the claim's heading
 * as a claim comes, to the verdict's sentence as it does, and to what is said when none is left. No letter answers, since one pressed by
 * mistake would be kept as the blind answer.
 */
type LabelAnswer = components['schemas']['LabelAnswer']

const route = useRoute()
const { can, role } = useSession()
const toasts = usePageToasts()

const slug = computed(() => String(route.params.project))
const address = useAddressProject(slug)
const project = address.project
const archived = computed(() => project.value?.archivedAt !== undefined)
const mayLabel = computed(() => can('decisions.write', slug.value))
const denied = computed(() => ({ role: role(slug.value), action: labelWords.action, can: rolesWith('decisions.write') }))
const labels = computed(() => project.value !== undefined && mayLabel.value && !archived.value)

// The finding the next one comes after, none for the first.
let after: string | undefined
const load = useLoad(labelWords.loading, async () => {
  if (!labels.value) {
    return undefined
  }
  const of = slug.value
  const { data } = await api.GET('/v1/projects/{project}/audit-queue', { params: { path: { project: of }, query: { after } } })
  if (data === undefined) {
    throw new Error('the platform answered the next finding with nothing')
  }
  return { of, queue: data, at: Date.now() }
}, denied.value)

// What was read is drawn while it is of the address's project.
const shown = computed(() => load.data.value?.of === slug.value && labels.value ? load.data.value : undefined)
const item = computed(() => shown.value?.queue.item)

const answer = shallowRef<LabelAnswer>()
const said = shallowRef<LabelValue[]>([])
const refusal = ref('')
const sending = ref(false)

function forget() {
  answer.value = undefined
  said.value = []
  refusal.value = ''
}

watch([slug, labels], () => {
  after = undefined
  void load.reload()
})

const progress = computed(() => {
  const queue = shown.value?.queue
  const more = answer.value === undefined ? 0 : 1
  return queue === undefined ? '' : progressWords({ answered: queue.answered + more, left: queue.left - more, publicViews: queue.publicViews })
})
const about = computed(() => item.value === undefined
  ? ''
  : [item.value.profile, item.value.category, item.value.rule === undefined || item.value.rule === item.value.category ? undefined : `rule ${item.value.rule}`].filter(part => part !== undefined).join(headSeparator))
const place = computed(() => item.value === undefined ? '' : placeWords(item.value.file, item.value.line))
const onForge = computed(() => item.value && viewOnForge(item.value.link, item.value.file, item.value.line))
const nothing = computed(() => shown.value && nothingToLabel(shown.value.queue))

// Whether the person asked for the claim that is on its way, so that the focus goes to it, as the button that held it leaves.
let asked = false
function read() {
  asked = true
  void load.reload()
}

// The claim the person has done with stays, its buttons busy, until the next one is there.
function goOn() {
  if (item.value !== undefined) {
    after = item.value.finding
    read()
  }
}

// Nothing of the last claim is left beside the one that comes, however it was asked for.
watch(load.data, async () => {
  forget()
  if (asked) {
    asked = false
    await nextTick()
    document.getElementById(item.value === undefined ? 'label-none' : 'label-claim')?.focus({ preventScroll: true })
    window.scrollTo({ top: 0 })
  }
})

async function send(value: LabelValue) {
  const of = shown.value
  if (of?.queue.item === undefined || sending.value) {
    return
  }
  const stage = answer.value === undefined ? 'blind' : 'revised'
  sending.value = true
  refusal.value = ''
  try {
    const { data } = await api.POST('/v1/projects/{project}/audit-answers', {
      params: { path: { project: of.of } },
      body: { occurrence: of.queue.item.occurrence, stage, answer: value, elapsedMs: Math.max(0, Date.now() - of.at) },
    })
    // The person left for another project meanwhile: the answer is kept, and is not this page's to show.
    if (shown.value === of && data !== undefined) {
      said.value = [...said.value, value]
      answer.value = data
    }
  } catch (error) {
    if (shown.value !== of) {
      return
    }
    if (stage === 'blind' && error instanceof ApiProblem && (error.code === 'label.answered' || error.code === 'label.seen')) {
      toasts.partly(labelWords.goingOn(error.title))
      goOn()
      return
    }
    refusal.value = error instanceof ApiProblem ? problemTitle(error, denied.value) : failureWords(labelWords.unreached, error)
  } finally {
    sending.value = false
  }
}

const card = 'rounded-xl border bg-card p-5 text-card-foreground shadow-xs'
const cardTitle = 'mb-4 text-sm/5 font-semibold'
</script>

<template>
  <ProjectFrame :slug="slug" :address="address">
    <header class="flex flex-col gap-1">
      <h1 class="text-xl font-semibold tracking-tight">
        {{ pageNames.labels }}
      </h1>
      <p class="max-w-240 text-sm text-muted-foreground">
        {{ labelWords.lead }}
      </p>
      <p v-if="progress" class="text-sm tabular-nums">
        {{ progress }}
      </p>
    </header>

    <p v-if="!mayLabel" class="w-fit rounded-lg border bg-muted px-4 py-3 text-sm">
      {{ deniedWords(denied) }}
    </p>
    <p v-else-if="archived" class="w-fit rounded-lg border bg-muted px-4 py-3 text-sm">
      {{ labelWords.archived }}
    </p>
    <ProblemNotice v-else-if="load.error.value" :message="load.words.value" @reload="read()" />
    <template v-else-if="shown === undefined">
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="load.slow.value" :text="load.words.value" />
      </p>
      <Skeleton v-if="load.slow.value" class="h-32 w-full" />
    </template>

    <Empty v-else-if="item === undefined" class="rounded-xl border bg-card">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <EyeOff />
        </EmptyMedia>
        <EmptyTitle id="label-none" tabindex="-1" class="outline-none">
          {{ nothing?.title }}
        </EmptyTitle>
        <EmptyDescription>{{ nothing?.why }}</EmptyDescription>
      </EmptyHeader>
    </Empty>

    <div v-else :key="item.occurrence" class="flex flex-col gap-4 xl:grid xl:grid-cols-[minmax(0,1fr)_24rem] xl:items-start">
      <div class="flex min-w-0 flex-col gap-4">
        <section :class="card" aria-labelledby="label-claim">
          <p class="text-sm text-muted-foreground">
            <ShownText :text="about" />
          </p>
          <h2 id="label-claim" tabindex="-1" class="mt-3 text-sm/5 font-semibold outline-none">
            {{ labelWords.claim }}
          </h2>
          <p class="mt-1 max-w-240 text-base/6 font-medium wrap-anywhere">
            <ShownText :text="item.claim" />
          </p>
          <p class="mt-2 flex flex-wrap items-center gap-x-1.5 text-sm text-muted-foreground">
            <FileCode class="size-4" aria-hidden="true" />
            <span class="font-mono text-foreground"><ShownText :text="place" /></span>
            <span v-if="item.commit"><ShownText :text="labelWords.at(item.commit)" /></span>
            <a v-if="onForge" :href="onForge.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="inline-flex min-h-6 items-center gap-1 text-foreground underline underline-offset-3">
              <ExternalLink class="size-3.5" aria-hidden="true" />
              <ShownText :text="onForge.text" />
            </a>
          </p>
        </section>

        <section :class="card" aria-labelledby="label-code">
          <h2 id="label-code" :class="cardTitle">
            {{ labelWords.code }}
          </h2>
          <EvidenceRows v-if="item.evidence" :evidence="item.evidence" :evidence-row="item.citedRow" :line="item.line ?? 0" />
          <p v-else class="text-sm text-muted-foreground">
            {{ labelWords.noCode }}
          </p>
        </section>

        <section v-if="item.relatedCode.length > 0" :class="card" aria-labelledby="label-related">
          <h2 id="label-related" :class="cardTitle">
            {{ labelWords.related }}
          </h2>
          <ul class="flex flex-col gap-1 text-sm">
            <li v-for="(excerpt, index) in item.relatedCode" :key="index" class="wrap-anywhere">
              <ShownText :text="excerptWords(excerpt)" />
            </li>
          </ul>
        </section>
      </div>

      <div :class="card">
        <LabelQuestion
          v-if="answer === undefined"
          :question="labelWords.question"
          :answers="labelWords.answers"
          :send="labelWords.answer"
          :leave="labelWords.skip"
          :busy="sending || load.pending.value"
          :refusal="refusal"
          @send="send"
          @leave="goOn"
        />
        <LabelReveal
          v-else
          :project="slug"
          :answer="answer"
          :said="said"
          :busy="sending || load.pending.value"
          :refusal="refusal"
          @change="send"
          @forget="refusal = ''"
          @next="goOn"
        />
      </div>
    </div>
  </ProjectFrame>
</template>
