<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, nextTick, ref, watch } from 'vue'
import RunMark from '~/components/marks/RunMark.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Checkbox } from '~/components/ui/checkbox'
import { Field, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { deniedWords, failureWords, problemTitle } from '~/lib/words/problems'
import { rulesCard, rulesRuns } from '~/lib/words/rules'

/**
 * A project's `Rules` on its settings page (the design's 5.2): the rule that resolves a finding once complete runs on the
 * default branch no longer see it, which every role that reads the project reads and an admin sets. The rule is one sentence
 * with a checkbox before it and, in it, a text input with the numeric keypad (`Resolve a finding after [3] complete runs on
 * main that do not see it`); under it, hidden from a screen reader since the sentence says it, a ring for each of those runs
 * and then what becomes of the finding, drawn while the rule is on and its count is one the platform takes; then the bounds.
 * A role that cannot set it is told the rule in a sentence instead, with no field and no button, and which role can. An archived project takes no change to its rule, so it is told the same sentence, and a
 * project with no default branch has no run to count and is told to set the branch first. The card says what a review must do for
 * a push to count, with the link to quorum's section on it.
 *
 * The form asks nothing of the browser's own validation, so that every problem is the platform's, in its words: a text that is no
 * whole number is sent as 0, which the platform refuses. A refusal of the count is drawn under the field, which is marked invalid
 * and takes the focus; one that is no field's is drawn above the button. A save says `Saved.` in a toast and draws the rule the
 * platform kept.
 */
type Project = components['schemas']['Project']

const props = defineProps<{ project: Project }>()

const { can, role } = useSession()
const { say } = useToast()

const archived = computed(() => props.project.archivedAt !== undefined)
const branch = computed(() => props.project.defaultBranch)
const holds = computed(() => can('settings.write', props.project.slug))
const mayWrite = computed(() => holds.value && !archived.value)
// The role is read when a refusal is worded, not when the card is drawn: the session can change under it.
const denied = {
  get role() {
    return role(props.project.slug)
  },
  action: rulesCard.action,
  can: rolesWith('settings.write'),
}

async function read() {
  const { data } = await api.GET('/v1/projects/{project}/rules', { params: { path: { project: props.project.slug } } })
  if (data === undefined) {
    throw new Error('the platform answered the rule with nothing')
  }
  return data
}

const load = useLoad(rulesCard.what, read, denied)

// The role that cannot set the rule is told which can, once the rule is told (or none to tell): an archived project takes no
// change from any role, so none is blamed.
const showsRole = computed(() => !holds.value && !archived.value && (branch.value === '' || load.data.value !== undefined))

// The checkbox and the count the person edits: a rule turned off keeps the count it had, so that turning it on offers it again.
const on = ref(false)
const draft = ref(String(rulesRuns.default))
watch(load.data, (held) => {
  if (held !== undefined) {
    on.value = held.resolveAfterRuns !== null
    draft.value = String(held.resolveAfterRuns ?? draft.value)
  }
}, { immediate: true })

const busy = ref(false)
// Whether the refusal is about the count, and the platform's words for it.
const refusal = ref<{ atRuns: boolean, title: string }>()
const runsRefused = computed(() => refusal.value?.atRuns === true)
const formRefusal = computed(() => refusal.value?.atRuns === false ? refusal.value.title : '')
const describedBy = computed(() => ['rules-unit', 'rules-range', runsRefused.value ? 'rules-runs-error' : ''].filter(part => part !== '').join(' '))

// A whole number of at most 5 digits; any other text is 0, which the platform refuses.
function asRuns(text: string): number {
  const trimmed = text.trim()
  return /^\d{1,5}$/.test(trimmed) ? Number(trimmed) : 0
}

// Past this many the rings are a count to read, not to see.
const mostRings = 6
const picture = computed(() => {
  const runs = asRuns(draft.value)
  return on.value && runs >= rulesRuns.min && runs <= rulesRuns.max ? { rings: Math.min(runs, mostRings), more: Math.max(0, runs - mostRings) } : undefined
})
// The short line from one step to the next, level with the marks and not with their words.
const link = 'mt-2 w-6.5 border-t-2 border-input'

async function save() {
  if (busy.value) {
    return
  }
  busy.value = true
  refusal.value = undefined
  try {
    const { data } = await api.PUT('/v1/projects/{project}/rules', {
      params: { path: { project: props.project.slug } },
      body: { resolveAfterRuns: on.value ? asRuns(draft.value) : null },
    })
    if (data !== undefined) {
      load.data.value = data
    }
    say(rulesCard.saved)
  } catch (error) {
    refusal.value = {
      atRuns: error instanceof ApiProblem && error.code === 'rules.runs-invalid',
      title: error instanceof ApiProblem ? problemTitle(error, denied) : failureWords('The platform did not answer', error),
    }
    if (refusal.value.atRuns) {
      await nextTick()
      document.getElementById('rules-runs')?.focus()
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section aria-labelledby="rules-title" class="flex flex-col gap-4">
    <div>
      <h2 id="rules-title" class="qp-heading">
        {{ rulesCard.title }}
      </h2>
      <p class="mt-1 max-w-[70ch] text-muted-foreground">
        {{ rulesCard.lead }}<template v-if="branch !== ''">
          {{ ' ' }}<ShownText :text="rulesCard.complete(branch)" />
        </template>
      </p>
    </div>

    <div class="qp-sheet grid gap-4 px-4.5 py-5 text-card-foreground min-[58.75rem]:px-7 min-[58.75rem]:py-6">
      <p v-if="branch === ''">
        {{ rulesCard.noBranch }}
      </p>

      <ProblemNotice v-else-if="load.error.value" bare :message="load.words.value" @reload="load.reload()" />
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p v-else-if="load.data.value === undefined" role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="load.words.value" :text="load.words.value" />
      </p>
      <p v-else-if="!mayWrite" class="text-lg wrap-anywhere">
        <ShownText :text="rulesCard.holds(load.data.value.resolveAfterRuns, branch)" />
      </p>

      <form v-else class="grid gap-4" novalidate @submit.prevent="save">
        <Field>
          <div data-sentence class="text-lg/[2.4] wrap-anywhere">
            <Checkbox id="rules-on" :model-value="on" class="mr-3 size-6 align-middle" @update:model-value="on = $event === true" />
            <FieldLabel id="rules-after" for="rules-on" class="inline w-auto align-middle text-lg font-normal leading-[inherit]">
              {{ rulesCard.resolveAfter }}
            </FieldLabel>
            {{ ' ' }}
            <Input
              id="rules-runs"
              v-model="draft"
              inputmode="numeric"
              pattern="[0-9]*"
              autocomplete="off"
              spellcheck="false"
              class="inline-block w-16.5 px-2 text-center align-middle text-lg font-semibold md:text-lg"
              aria-labelledby="rules-after rules-unit"
              :disabled="!on"
              :aria-invalid="runsRefused ? true : undefined"
              :aria-describedby="describedBy"
            />
            {{ ' ' }}
            <span id="rules-unit" class="align-middle"><ShownText :text="rulesCard.runsOn(branch)" /></span>
          </div>
          <FieldError v-if="runsRefused" id="rules-runs-error">
            <ShownText :text="refusal?.title ?? ''" />
          </FieldError>
        </Field>
        <!-- A picture of the sentence above, which alone says the rule. -->
        <div v-if="picture" data-picture aria-hidden="true" class="flex flex-wrap items-start gap-y-2 text-[0.8125rem]">
          <span v-for="ring in picture.rings" :key="ring" class="flex items-start">
            <span data-ring class="flex flex-col items-center gap-1 px-0.5 text-muted-foreground"><RunMark state="unread" />{{ rulesCard.notSeen }}</span>
            <span :class="link" />
          </span>
          <span v-if="picture.more > 0" class="flex items-start">
            <span class="px-1 text-muted-foreground">{{ rulesCard.andMore(picture.more) }}</span>
            <span :class="link" />
          </span>
          <span data-resolved class="flex flex-col items-center gap-1 px-0.5"><RunMark state="whole" />{{ rulesCard.resolved }}</span>
        </div>
        <p id="rules-range" class="text-sm text-muted-foreground">
          {{ rulesCard.range }}
        </p>
        <p v-if="formRefusal" role="alert" class="text-sm text-destructive">
          <ShownText :text="formRefusal" />
        </p>
        <div>
          <Button type="submit" :busy="busy">
            {{ rulesCard.save }}
          </Button>
        </div>
      </form>

      <p v-if="showsRole" class="text-sm text-muted-foreground">
        {{ deniedWords(denied) }}
      </p>

      <p class="text-sm text-muted-foreground">
        {{ rulesCard.needs }}
        <a :href="rulesCard.guide.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="inline-flex min-h-6 items-center underline underline-offset-3">{{ rulesCard.guide.text }}</a>
      </p>
    </div>
  </section>
</template>
