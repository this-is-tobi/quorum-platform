<script setup lang="ts">
import type { LabelValue } from '~/lib/words/labels'
import type { components } from '~/types/api'
import { EyeOff } from '@lucide/vue'
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import CodeSheet from '~/components/CodeSheet.vue'
import FindingDesk from '~/components/FindingDesk.vue'
import FindingHead from '~/components/FindingHead.vue'
import LabelQuestion from '~/components/LabelQuestion.vue'
import LabelReveal from '~/components/LabelReveal.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectFrame from '~/components/ProjectFrame.vue'
import ShownText from '~/components/ShownText.vue'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Skeleton } from '~/components/ui/skeleton'
import VotePanel from '~/components/VotePanel.vue'
import { useAddressProject } from '~/composables/useAddressProject'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { usePageToasts } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { evidenceRows, excerptParts, foundWords, placeWords, voteLine } from '~/lib/words/finding'
import { viewOnForge } from '~/lib/words/forge'
import { labelWords, lineWords, nothingToLabel, progressWords } from '~/lib/words/labels'
import { deniedWords, failureWords, problemTitle } from '~/lib/words/problems'
import { pageNames } from '~/lib/words/shell'

/**
 * Where a person says whether a finding's claim is true before they are shown what the panel said of it, laid out as a finding's page:
 * the code to the cited line, the claim under it with one question, the rest of the code, the related code, and in the panel's place one
 * sentence that says the panel stays covered. The platform sends nothing else of the finding before the answer, not even its number, so
 * the page has nothing to hide, and draws nothing that could say how many voted, or that anyone did. The answer brings the verdict in the
 * question's place and the votes beside the code, wired to the cited line, and `Next finding` the next claim, with nothing of the last one
 * left in the page.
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
// What holds the finding's judgement once an answer is kept: what the platform said with the first, then what was recorded from here.
const held = shallowRef<Pick<LabelAnswer, 'judgement' | 'judgementDecision'>>()
const said = shallowRef<LabelValue[]>([])
const refusal = ref('')
const sending = ref(false)

function forget() {
  answer.value = undefined
  held.value = undefined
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
const file = computed(() => item.value === undefined ? '' : placeWords(item.value.file, undefined))
const rows = computed(() => item.value === undefined ? [] : evidenceRows(item.value.evidence, item.value.citedRow, item.value.line ?? 0))
const found = computed(() => item.value === undefined ? '' : foundWords(item.value))
const where = computed(() => item.value === undefined ? '' : lineWords(item.value.line, item.value.commit))
const onForge = computed(() => item.value && viewOnForge(item.value.link, item.value.file, item.value.line))
const votes = computed(() => answer.value?.verdict.votes.map(voteLine) ?? [])
const related = computed(() => item.value?.relatedCode.map(excerptParts) ?? [])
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
    // From the top of the page, where the claim stands under its code: the focus brings it into sight when the code is long.
    window.scrollTo({ top: 0 })
    document.getElementById(item.value === undefined ? 'label-none' : 'label-claim')?.focus()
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
      if (stage === 'blind') {
        held.value = data
      }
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
</script>

<template>
  <ProjectFrame :slug="slug" :address="address">
    <div class="flex flex-col">
      <div class="mb-4 flex flex-wrap items-baseline gap-x-[18px] gap-y-1">
        <h1 class="font-bold">
          {{ pageNames.labels }}
        </h1>
        <p v-if="progress" class="text-muted-foreground">
          {{ progress }}
        </p>
      </div>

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

      <Empty v-else-if="item === undefined">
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

      <FindingDesk v-else :key="item.occurrence" :votes="votes">
        <div class="min-w-0">
          <CodeSheet :file="file" :rows="rows" :empty="labelWords.noCode">
            <FindingHead level="h2" claim-id="label-claim" :claim="item.claim" :judgement="held?.judgement.value ?? 'undecided'">
              <p class="mt-[9px] text-muted-foreground wrap-anywhere">
                <ShownText :text="found" />
              </p>
              <p v-if="where || onForge" class="flex flex-wrap items-center gap-x-3 text-muted-foreground">
                <ShownText v-if="where" :text="where" />
                <a v-if="onForge" :href="onForge.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="inline-flex min-h-6 items-center font-semibold text-link underline underline-offset-3">
                  <ShownText :text="onForge.text" />
                </a>
              </p>
              <LabelQuestion
                v-if="answer === undefined || held === undefined"
                :question="labelWords.question"
                unseen
                :answers="labelWords.answers"
                :send="labelWords.answer"
                :leave="labelWords.skip"
                :busy="sending || load.pending.value"
                :refusal="refusal"
                @send="send"
                @leave="goOn"
              >
                <template #after>
                  <p class="mt-2 text-sm text-muted-foreground">
                    {{ labelWords.firstKept }}
                  </p>
                </template>
              </LabelQuestion>
              <LabelReveal
                v-else
                v-model:held="held"
                :project="slug"
                :answer="answer"
                :said="said"
                :busy="sending || load.pending.value"
                :refusal="refusal"
                @change="send"
                @forget="refusal = ''"
                @next="goOn"
              />
            </FindingHead>
          </CodeSheet>

          <section v-if="related.length > 0" class="mt-[22px]" aria-labelledby="label-related">
            <h2 id="label-related" class="qp-heading mb-2">
              {{ labelWords.related }}
            </h2>
            <ul class="flex flex-col gap-1 wrap-anywhere">
              <li v-for="(line, at) in related" :key="at">
                <ShownText class="font-mono text-sm" :text="line.place" /><ShownText :text="line.words" />
              </li>
            </ul>
          </section>
        </div>

        <template #panel>
          <p v-if="answer === undefined" class="text-base text-balance text-muted-foreground">
            {{ labelWords.covered }}
          </p>
          <VotePanel v-else :votes="votes" />
        </template>
      </FindingDesk>
    </div>
  </ProjectFrame>
</template>
