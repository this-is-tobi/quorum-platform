<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { Skeleton } from '~/components/ui/skeleton'
import { useAddressProject } from '~/composables/useAddressProject'
import { useNow } from '~/composables/useNow'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { lookingForProject, projectUnchecked, unknownProject } from '~/lib/words/dashboard'
import { allowedWords, deviceLead, deviceWords, reviewCaution, reviewWords } from '~/lib/words/device'
import { deniedWords, failureWords, problemTitle } from '~/lib/words/problems'
import { goToOverview } from '~/lib/words/shell'
import { localTime } from '~/lib/words/values'

/**
 * The page where a person allows what a terminal asks for: `quorum-runner` with no CI token shows a code, and the person, signed in
 * here with a role that may upload, types it in two steps (RFC 8628 section 5.4: the server shows what is authorized before the
 * person approves, and Enter in a field is never the consent). The first asks the platform what the code is, which changes nothing
 * and answers when the terminal began; the second says what the terminal asks, as whom and how long ago it started, and has `Allow`
 * and `Deny` as plain buttons, neither the default. The code goes to the decision from that step alone.
 *
 * Every state has its words: a role that cannot upload is told which can, and an archived project, which the shell's banner says,
 * and a project the list does not hold, have no form. A code that no sign-in waits under, or too many wrong codes, is said under
 * the field, which the focus goes to and which the problem describes. The focus is on the field on arrival, on the second step's
 * first sentence when it opens, and on the result's heading once the code is allowed or denied, since the buttons leave with it.
 */
type Phase
  = | { step: 'code' }
    | { step: 'review', code: string, startedAt: string }
    | { step: 'decided', words: string }

const route = useRoute()
const { me, can, role } = useSession()
const projects = useProjects()
const now = useNow()

const slug = computed(() => String(route.params.project))
const address = useAddressProject(slug)
const project = address.project
const archived = computed(() => project.value?.archivedAt !== undefined)
const canUpload = computed(() => can('runs.upload', slug.value))
const refused = computed(() => ({ role: role(slug.value), action: deviceWords.action, can: rolesWith('runs.upload') }))
// What the page holds a form for: a project that takes sign-ins and a person who may allow one.
const takesSignIns = computed(() => project.value !== undefined && canUpload.value && !archived.value)

const phase = ref<Phase>({ step: 'code' })
const code = ref('')
const refusal = ref('')
const busy = ref(false)
// What was said of one project's code is not said of the next, when the page is reused for another address.
watch(slug, () => {
  phase.value = { step: 'code' }
  code.value = ''
  refusal.value = ''
})

const field = useTemplateRef<InstanceType<typeof Input>>('field')
const sentence = useTemplateRef<HTMLElement>('sentence')
const result = useTemplateRef<HTMLElement>('result')

function focusField() {
  const input = field.value?.$el
  if (input instanceof HTMLElement) {
    input.focus()
  }
}

// The focus goes where the person works next, as each part is drawn: the field, the second step's first sentence and the result's
// heading. The controls that held it, the field's and the buttons', are gone with their step.
watch(() => field.value?.$el, focusField, { flush: 'post' })
watch(sentence, element => element?.focus(), { flush: 'post' })
watch(result, element => element?.focus(), { flush: 'post' })

// What the platform's answer says to the person: its title, but for too many codes, which the page words itself, and for a role that
// may not, which says which can.
function wordsOf(error: unknown): string {
  if (error instanceof ApiProblem) {
    return error.status === 429 ? deviceWords.throttled : problemTitle(error, refused.value)
  }
  return failureWords('The platform did not answer', error)
}

async function check() {
  const typed = code.value.trim()
  const asked = project.value?.slug
  if (typed === '' || asked === undefined || busy.value) {
    return
  }
  busy.value = true
  refusal.value = ''
  try {
    const { data } = await api.POST('/v1/projects/{project}/device-sign-ins/check', { params: { path: { project: asked } }, body: { userCode: typed } })
    phase.value = { step: 'review', code: typed, startedAt: data!.startedAt }
  } catch (error) {
    refusal.value = wordsOf(error)
    focusField()
  } finally {
    busy.value = false
  }
}

async function decide(decision: 'allow' | 'deny') {
  const asked = project.value?.slug
  if (phase.value.step !== 'review' || asked === undefined || busy.value) {
    return
  }
  busy.value = true
  refusal.value = ''
  try {
    const { data } = await api.POST('/v1/projects/{project}/device-sign-ins', { params: { path: { project: asked } }, body: { userCode: phase.value.code, decision } })
    phase.value = { step: 'decided', words: decision === 'allow' ? allowedWords(me.value?.name ?? '', localTime(new Date(data!.expiresAt))) : deviceWords.denied }
  } catch (error) {
    // A code that ended meanwhile, or that the person has tried too often, is of no use here: the first step says so, with the code still typed.
    if (error instanceof ApiProblem && (error.status === 404 || error.status === 429)) {
      phase.value = { step: 'code' }
    }
    refusal.value = wordsOf(error)
    if (phase.value.step === 'code') {
      focusField()
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="mx-auto flex w-full max-w-md flex-col gap-6 py-4 sm:py-8">
    <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" />

    <section v-else-if="address.state.value === 'unknown'" class="flex flex-col items-start gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="unknownProject(slug)" />
      </h1>
      <Button as-child variant="outline" size="sm">
        <RouterLink :to="{ name: 'overview' }">
          {{ goToOverview }}
        </RouterLink>
      </Button>
    </section>

    <section v-else-if="address.state.value === 'unread'" class="flex flex-col gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="slug" />
      </h1>
      <ProblemNotice :message="projectUnchecked(slug)" @reload="address.check()" />
    </section>

    <section v-else-if="address.state.value === 'looking'" class="flex flex-col gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="slug" />
      </h1>
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="address.slow.value" :text="lookingForProject(slug)" />
      </p>
      <Skeleton v-if="address.slow.value" class="h-24 w-full" />
    </section>

    <Skeleton v-else-if="address.state.value === 'loading' && address.slow.value" class="h-40 w-full" />

    <div v-else-if="project !== undefined" class="bg-card text-card-foreground flex flex-col gap-4 rounded-xl border p-5 shadow-xs sm:p-6">
      <header>
        <h1 class="text-xl font-semibold tracking-tight">
          {{ deviceWords.title }}
        </h1>
        <p v-if="takesSignIns && phase.step === 'code'" class="mt-1 text-sm text-muted-foreground">
          <ShownText :text="deviceLead(project.name)" />
        </p>
      </header>

      <p v-if="!canUpload" class="bg-muted rounded-lg border px-4 py-3 text-sm">
        {{ deniedWords(refused) }}
      </p>

      <form v-else-if="takesSignIns && phase.step === 'code'" class="flex flex-col gap-4" @submit.prevent="check">
        <Field>
          <FieldLabel for="device-code">
            {{ deviceWords.code }}
          </FieldLabel>
          <Input
            id="device-code"
            ref="field"
            v-model="code"
            class="font-mono"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
            maxlength="9"
            required
            :aria-invalid="refusal !== '' ? true : undefined"
            :aria-describedby="refusal !== '' ? 'device-code-error device-code-help' : 'device-code-help'"
          />
          <FieldError v-if="refusal" id="device-code-error">
            <ShownText :text="refusal" />
          </FieldError>
          <FieldDescription id="device-code-help">
            {{ deviceWords.codeHelp }}
          </FieldDescription>
        </Field>
        <div>
          <Button id="device-continue" type="submit" :busy="busy">
            {{ deviceWords.continue }}
          </Button>
        </div>
      </form>

      <div v-else-if="takesSignIns && phase.step === 'review'" data-step="review" class="flex flex-col gap-4">
        <div class="flex flex-col gap-2 text-sm">
          <p id="device-review" ref="sentence" tabindex="-1" class="wrap-anywhere">
            <ShownText :text="reviewWords(project.name, me?.name ?? '', phase.startedAt, now)" />
          </p>
          <p class="text-muted-foreground">
            {{ reviewCaution }}
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <Button id="device-allow" type="button" :busy="busy" @click="decide('allow')">
            {{ deviceWords.allow }}
          </Button>
          <Button id="device-deny" type="button" variant="outline" :busy="busy" @click="decide('deny')">
            {{ deviceWords.deny }}
          </Button>
        </div>
        <p v-if="refusal" role="alert" class="text-destructive text-sm">
          <ShownText :text="refusal" />
        </p>
      </div>

      <h2 v-else-if="takesSignIns && phase.step === 'decided'" id="device-result" ref="result" tabindex="-1" class="text-base leading-snug font-semibold wrap-anywhere">
        <ShownText :text="phase.words" />
      </h2>
    </div>
  </section>
</template>
