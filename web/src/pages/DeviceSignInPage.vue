<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import CodeField from '~/components/CodeField.vue'
import ProjectFrame from '~/components/ProjectFrame.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useAddressProject } from '~/composables/useAddressProject'
import { useNow } from '~/composables/useNow'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { allowedWords, deviceLead, deviceWords, reviewCaution, reviewWords } from '~/lib/words/device'
import { deniedWords, failureWords, problemTitle } from '~/lib/words/problems'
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

const field = useTemplateRef<InstanceType<typeof CodeField>>('field')
const sentence = useTemplateRef<HTMLElement>('sentence')
const result = useTemplateRef<HTMLElement>('result')

function focusField() {
  field.value?.element?.focus()
}

// The focus goes where the person works next, as each part is drawn: the field, the second step's first sentence and the result's
// heading. The controls that held it, the field's and the buttons', are gone with their step.
watch(() => field.value?.element, focusField, { flush: 'post' })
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
  <section class="mx-auto w-full max-w-lg pt-[min(5.25rem,9vh)] pb-10 text-center">
    <ProjectFrame :slug="slug" :address="address" centred>
      <div v-if="project !== undefined" class="flex flex-col items-center">
        <h1 class="qp-title">
          {{ deviceWords.title }}
        </h1>
        <p v-if="takesSignIns && phase.step === 'code'" class="mt-3 max-w-[34em] text-base text-muted-foreground wrap-anywhere">
          <ShownText :text="deviceLead(project.name)" />
        </p>

        <p v-if="!canUpload" class="mt-3 max-w-[34em] text-base text-muted-foreground">
          {{ deniedWords(refused) }}
        </p>

        <form v-else-if="takesSignIns && phase.step === 'code'" class="mt-6.5 flex w-full flex-col items-center gap-6.5" @submit.prevent="check">
          <CodeField
            id="device-code"
            ref="field"
            v-model="code"
            :label="deviceWords.code"
            :help="deviceWords.codeHelp"
            :error="refusal"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
            maxlength="9"
            required
          />
          <Button id="device-continue" type="submit" size="xl" :busy="busy">
            {{ deviceWords.continue }}
          </Button>
        </form>

        <div v-else-if="takesSignIns && phase.step === 'review'" data-step="review" class="mt-3 flex flex-col items-center">
          <p id="device-review" ref="sentence" tabindex="-1" class="max-w-[34em] text-base wrap-anywhere">
            <ShownText :text="reviewWords(project.name, me?.name ?? '', phase.startedAt, now)" />
          </p>
          <p class="mt-2 max-w-[34em] text-base text-muted-foreground">
            {{ reviewCaution }}
          </p>
          <div class="mt-6.5 flex flex-wrap justify-center gap-3">
            <Button id="device-allow" type="button" size="xl" :busy="busy" @click="decide('allow')">
              {{ deviceWords.allow }}
            </Button>
            <Button id="device-deny" type="button" variant="outline" size="xl" :busy="busy" @click="decide('deny')">
              {{ deviceWords.deny }}
            </Button>
          </div>
          <p v-if="refusal" role="alert" class="mt-4 max-w-[34em] text-[0.9375rem] text-destructive">
            <ShownText :text="refusal" />
          </p>
        </div>

        <h2 v-else-if="takesSignIns && phase.step === 'decided'" id="device-result" ref="result" tabindex="-1" class="qp-heading mt-6.5 max-w-[34em] wrap-anywhere">
          <ShownText :text="phase.words" />
        </h2>
      </div>
    </ProjectFrame>
  </section>
</template>
