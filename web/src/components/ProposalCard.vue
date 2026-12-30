<script setup lang="ts">
import type { components } from '~/types/api'
import { Loader2Icon } from '@lucide/vue'
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import CodeSheet from '~/components/CodeSheet.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Button } from '~/components/ui/button'
import { useLoad } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useToast } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { evidenceRows, placeWords, triageCard } from '~/lib/words/finding'
import { proposalCard, proposalLead } from '~/lib/words/identity'
import { deniedWords, failureWords, problemTitle } from '~/lib/words/problems'

/**
 * The card of a finding that may be the same as another one an edit moved (`Possibly the same finding`): what the platform
 * asks, the two findings side by side, each a sheet with its claim over its code, a wire between them, and the two answers,
 * `Confirm: one finding` and `Split: two findings`. The
 * card reads the finding's proposals and draws the one the page names, so the page keys it by finding and proposal. A confirm
 * merges the new finding into the older one and the platform has no way back from it, so it asks first, in an alert dialog that
 * takes `Cancel` as its first focus and gives the focus back to the button that opened it when it closes without an answer.
 * A split moves nothing and asks nothing. An answer is a toast, tells the page to read the finding again (`answered`) and moves
 * the focus to the page's heading, since the buttons that held it leave with the proposal. A proposal that is no more one that
 * waits (another person answered it, or a confirm of another made its older finding an alias) is told the same way. A role that
 * cannot decide is told which can, in place of the buttons, and an archived project, which takes no answer, has neither. Every text
 * of a result is drawn inert: the findings' claims, places and evidence, and the function.
 */
const props = defineProps<{
  project: string
  /** The finding the page is of, on either side of the proposal. */
  finding: number
  /** What the page says of the proposal that waits: its id, and which side of it the finding is. */
  proposal: components['schemas']['ProposalRef']
  canDecide: boolean
  role: string
  /** The project is archived: it reads as it was and takes no answer. */
  archived?: boolean
}>()
const emit = defineEmits<{
  /** The proposal waits no more, by this person's answer or another's: the page reads the finding again. */
  answered: []
}>()

const { say, fail } = useToast()
const projects = useProjects()

const load = useLoad(proposalCard.loading, async () => {
  const { data } = await api.GET('/v1/projects/{project}/findings/{finding}/proposals', {
    params: { path: { project: props.project, finding: props.finding } },
  })
  if (data === undefined) {
    throw new Error('the platform answered the proposals with nothing')
  }
  return data.proposals
})
const named = computed(() => load.data.value?.find(candidate => candidate.id === props.proposal.id))
// The platform no longer lists the proposal the page named: there is nothing to answer.
const gone = computed(() => load.data.value !== undefined && named.value === undefined)

// When the proposal was shown, which an answer's time is counted from.
let shownAt = Date.now()
watch(named, () => {
  shownAt = Date.now()
})

const attempt = () => ({ role: props.role, action: proposalCard.action, can: rolesWith('decisions.write') })
const denied = computed(() => deniedWords(attempt()))
const lead = computed(() => named.value && proposalLead(named.value, props.proposal.role))
const sides = computed(() => {
  const given = named.value
  return given === undefined
    ? []
    : [
        { key: 'new', title: proposalCard.fresh(given), found: given.finding, rows: evidenceRows(given.finding.evidence, undefined, given.finding.line) },
        { key: 'older', title: proposalCard.older(given), found: given.candidate, rows: evidenceRows(given.candidate.evidence, undefined, given.candidate.line) },
      ]
})

// A side's ends of what joins the two sheets: a ring on each, and the line, which the first draws.
const joined = [
  'relative min-w-0 before:absolute before:left-5.25 before:z-[1] before:size-3 before:rounded-full before:border-2 before:border-input before:bg-card',
  'first:before:-bottom-1.5 last:before:-top-1.5 first:after:absolute first:after:top-full first:after:left-6.5 first:after:h-7 first:after:border-l-2 first:after:border-input',
  'min-[58.75rem]:first:before:top-[calc(50%-0.375rem)] min-[58.75rem]:first:before:-right-1.5 min-[58.75rem]:first:before:bottom-auto min-[58.75rem]:first:before:left-auto',
  'min-[58.75rem]:last:before:top-[calc(50%-0.375rem)] min-[58.75rem]:last:before:-left-1.5',
  'min-[58.75rem]:first:after:top-1/2 min-[58.75rem]:first:after:left-full min-[58.75rem]:first:after:h-0 min-[58.75rem]:first:after:w-14 min-[58.75rem]:first:after:border-t-2 min-[58.75rem]:first:after:border-l-0',
]

const asking = ref(false)
const recording = ref<'' | 'confirm' | 'split'>('')
const refusal = ref('')
const confirmButton = useTemplateRef<InstanceType<typeof Button>>('confirmButton')
// The dialog closed with an answer: the focus is the page's heading's, where the card's buttons cannot take it.
let answeredNow = false

const stale = new Set(['proposal.decided', 'proposal.merged', 'proposal.not-found'])

async function toHeading() {
  await nextTick()
  ;(document.getElementById('f-claim') ?? document.getElementById('main'))?.focus({ preventScroll: true })
}

function refuse(error: unknown) {
  const words = shownText(error instanceof ApiProblem ? problemTitle(error, attempt()) : failureWords('The answer did not reach the platform', error))
  if (error instanceof ApiProblem && stale.has(error.code)) {
    answeredNow = true
    asking.value = false
    fail(words)
    emit('answered')
    void toHeading()
  } else if (asking.value) {
    refusal.value = words
  } else {
    fail(words)
  }
}

async function send(verb: 'confirm' | 'split') {
  const given = named.value
  if (given === undefined || recording.value !== '') {
    return
  }
  recording.value = verb
  refusal.value = ''
  const params = { path: { project: props.project, finding: props.finding, proposal: given.id } }
  const body = { elapsedMs: Math.max(0, Date.now() - shownAt) }
  try {
    const { data } = verb === 'confirm'
      ? await api.POST('/v1/projects/{project}/findings/{finding}/proposals/{proposal}/confirm', { params, body })
      : await api.POST('/v1/projects/{project}/findings/{finding}/proposals/{proposal}/split', { params, body })
    if (data === undefined) {
      throw new Error('the platform answered the proposal with nothing')
    }
    answeredNow = true
    asking.value = false
    say(verb === 'confirm' ? proposalCard.merged(data) : proposalCard.kept(data))
    if (verb === 'confirm') {
      // The finding that was merged leaves the bar's count.
      void projects.refresh()
    }
    emit('answered')
    void toHeading()
  } catch (error) {
    refuse(error)
  } finally {
    recording.value = ''
  }
}

function ask() {
  refusal.value = ''
  answeredNow = false
  asking.value = true
}

// The dialog has no trigger to give the focus back to: a close without an answer gives it to the button that opened it, and one
// with an answer leaves it to the page's heading.
function closeAutoFocus(event: Event) {
  event.preventDefault()
  if (!answeredNow) {
    ;(confirmButton.value?.$el as HTMLElement | undefined)?.focus()
  }
}
</script>

<template>
  <section v-if="!gone" aria-labelledby="proposal-title" class="mb-11">
    <h2 id="proposal-title" class="qp-heading mb-1.5">
      {{ proposalCard.title }}
    </h2>
    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <template v-else-if="named && lead">
      <p class="max-w-[92ch] text-muted-foreground">
        <ShownText :text="lead.before" />
        <ShownText class="font-mono text-sm" :text="lead.code" />
        <ShownText :text="lead.after" />
      </p>
      <!-- The line and its two rings between the sheets say nothing: the headings and the lead say what the two are. Under the
           width where the sheets stack, it runs down between them. -->
      <div class="my-5 grid gap-y-7 min-[58.75rem]:grid-cols-2 min-[58.75rem]:gap-x-14">
        <div v-for="side in sides" :key="side.key" :class="joined">
          <CodeSheet :file="side.found.file" :rows="side.rows" class="h-full [&>ol]:pb-3.5">
            <template #head>
              <div class="flex flex-wrap items-baseline gap-x-4 gap-y-0.5 bg-muted px-5.5 py-2.75">
                <h3 class="text-[0.9375rem]/[1.45] font-[650]">
                  {{ side.title }}
                </h3>
                <p class="font-mono text-[0.84375rem]/[1.45] wrap-anywhere text-muted-foreground min-[58.75rem]:ml-auto">
                  <ShownText :text="placeWords(side.found.file, side.found.line)" />
                </p>
              </div>
              <p class="px-5.5 pt-3.5 pb-3 text-pretty wrap-anywhere">
                <ShownText :text="side.found.summary" />
              </p>
            </template>
          </CodeSheet>
        </div>
      </div>

      <p v-if="!canDecide && !archived" class="text-sm">
        <ShownText :text="denied" />
      </p>
      <div v-else-if="canDecide && !archived" role="group" :aria-label="proposalCard.title" class="flex flex-wrap gap-2">
        <Button ref="confirmButton" type="button" variant="outline" data-action="confirm" :busy="recording !== ''" @click="ask">
          {{ proposalCard.confirm }}
        </Button>
        <Button type="button" variant="outline" data-action="split" :busy="recording !== ''" @click="send('split')">
          <Loader2Icon v-if="recording === 'split'" class="animate-spin motion-reduce:animate-none" aria-hidden="true" />
          {{ recording === 'split' ? triageCard.recording : proposalCard.split }}
        </Button>
      </div>

      <AlertDialog v-model:open="asking" @update:open="refusal = ''">
        <AlertDialogContent @close-auto-focus="closeAutoFocus">
          <AlertDialogHeader>
            <AlertDialogTitle>{{ proposalCard.dialog.title(named) }}</AlertDialogTitle>
            <AlertDialogDescription>{{ proposalCard.dialog.description(named) }}</AlertDialogDescription>
          </AlertDialogHeader>
          <p v-if="refusal" role="alert" class="text-destructive text-sm">
            <ShownText :text="refusal" />
          </p>
          <AlertDialogFooter>
            <AlertDialogCancel>{{ proposalCard.dialog.cancel }}</AlertDialogCancel>
            <Button type="button" :busy="recording === 'confirm'" @click="send('confirm')">
              {{ proposalCard.dialog.confirm }}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </template>
    <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
    <p v-else role="status" class="min-h-5 text-sm text-muted-foreground">
      <ShownText v-if="load.slow.value" :text="load.words.value" />
    </p>
  </section>
</template>
