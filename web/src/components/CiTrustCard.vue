<script setup lang="ts">
import type { components } from '~/types/api'
import { Clock } from '@lucide/vue'
import { useEventListener } from '@vueuse/core'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import CopyButton from '~/components/CopyButton.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import TrustBindingForm from '~/components/TrustBindingForm.vue'
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '~/components/ui/card'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { addBinding, bindingLine, ciLead, ciOff, ciTitle, copyStep, editBinding, editName, inactiveIssuer, inactiveNoIssuer, lastSubmissionParts, manageAction, noBinding, removeBinding, removeBody, removedBinding, removeDialog, removeName, removeTitle, savedBinding, stepLabel, stepLead, stepTitle, stepYaml, theJob, waitingFirst } from '~/lib/words/ci'
import { deniedWords, failureWords, problemTitle } from '~/lib/words/problems'
import { ciAnchor } from '~/lib/words/shell'

/**
 * A project's `Results from CI` card on its settings page (the design's 5.2): what a CI job does here, the trust bindings
 * the project holds, one row each with the buttons that edit and remove it, the button that adds one, whether CI has
 * submitted yet, and the job to copy into a workflow. Only a role that manages the project's trust reads or changes it: any
 * other is told which role can, in the app's own sentence, and the platform is asked nothing. An archived project keeps its
 * bindings as they were, with no button and no job, since it takes no new result; a platform that trusts no CI issuer says
 * so, and offers no binding to add, since none could match a token.
 *
 * Saving and removing change the list at once from the platform's answer, and say it in the polite region, since the
 * focus moves: after a save to the saved row's `Edit`, after a remove to `Add a trust binding`. The platform holds the
 * limit on how many bindings a project has, and its refusal is the form's to show. An address that ends in the card's
 * anchor puts the focus on its heading, so that a link from the dashboard lands on it.
 */
type Binding = components['schemas']['Binding']
type Project = components['schemas']['Project']

const props = defineProps<{ project: Project }>()

const route = useRoute()
const { can, role } = useSession()
const { say } = useAnnouncer()
const { before } = useStepUp()

const mayManage = computed(() => can('projects.write', props.project.slug))
const archived = computed(() => props.project.archivedAt !== undefined)
// The role is read when a refusal is worded, not when the card is drawn: the session can change under it.
const denied = {
  get role() {
    return role(props.project.slug)
  },
  action: manageAction,
  can: rolesWith('projects.write'),
}
const roleLine = computed(() => deniedWords(denied))

async function read() {
  if (!mayManage.value) {
    return undefined
  }
  const { data } = await api.GET('/v1/projects/{project}/trust-bindings', { params: { path: { project: props.project.slug } } })
  if (data === undefined) {
    throw new Error('the platform answered the trust bindings with nothing')
  }
  return data
}

const load = useLoad(ciTitle, read, denied)
watch(mayManage, () => {
  void load.reload()
})

// The list a save or a removal changes at once, from the platform's answer, in the platform's order (by name).
const items = ref<Binding[]>([])
watch(load.data, (data) => {
  items.value = data?.items ?? []
}, { immediate: true })
const issuers = computed(() => load.data.value?.issuers ?? [])
const trusting = computed(() => issuers.value.length > 0)
const lastSubmission = computed(() => load.data.value?.lastSubmission)
const submitURL = computed(() => load.data.value?.submitURL ?? '')
const names = computed(() => items.value.map(binding => binding.name))

const mayAdd = computed(() => !archived.value && trusting.value)
// A binding whose issuer is not trusted matches no token: with none that is active, there is no job to run and nothing to wait for.
const active = computed(() => items.value.filter(binding => issuers.value.includes(binding.issuer)))
const showsJob = computed(() => !archived.value && active.value.length > 0)
const waiting = computed(() => showsJob.value && lastSubmission.value === undefined)

// The line that waits is what changes by itself here, and a person who leaves for the CI's run page and comes back should see
// what arrived. It is RD34's rule (`useRefreshWhenStale`) without its 5 minutes: the list is read again whenever the tab becomes
// visible, while the card waits and for as long as it does. What is drawn stays meanwhile, with no loading line, and a read that
// fails changes nothing: the next one, or the card's own reload, says what went wrong.
let readingAgain = false
useEventListener(document, 'visibilitychange', async () => {
  if (document.visibilityState !== 'visible' || !waiting.value || load.pending.value || readingAgain) {
    return
  }
  readingAgain = true
  try {
    const answer = await read()
    if (!load.pending.value) {
      load.data.value = answer
    }
  } catch {
    // What is shown stays.
  } finally {
    readingAgain = false
  }
})
// The line is the words' own parts (`lastSubmissionParts`), drawn with the run as a link and the time as a time.
const submission = computed(() => {
  const last = lastSubmission.value
  return last === undefined ? undefined : { ...lastSubmissionParts(last.run), number: last.run, at: last.at }
})
const job = computed(() => stepYaml(submitURL.value, props.project.slug))
// Each line is drawn through `ShownText`, as the sentence above the block is; a newline is no part of a line's text.
const jobLines = computed(() => job.value.split('\n'))

function inactive(binding: Binding): string {
  if (!trusting.value) {
    return inactiveNoIssuer
  }
  return issuers.value.includes(binding.issuer) ? '' : inactiveIssuer
}

const addId = 'ci-add'
const editId = (name: string) => `ci-edit-${name}`
const removeId = (name: string) => `ci-remove-${name}`

function keep(binding: Binding) {
  items.value = [...items.value.filter(held => held.name !== binding.name), binding]
    .sort((first, second) => first.name < second.name ? -1 : first.name > second.name ? 1 : 0)
}

const heading = ref<HTMLElement>()
// Where the focus goes when the question closes: the button that asked, or `Add a trust binding` once it has changed the list,
// and the card's heading when there is no such button (a platform that trusts no issuer offers none to add).
function placeFocus(event: Event, id: string) {
  event.preventDefault()
  ;(document.getElementById(id) ?? document.getElementById(addId) ?? heading.value)?.focus()
}

const formOpen = ref(false)
const editing = ref<Binding>()
const formReturn = ref(addId)

function add() {
  editing.value = undefined
  formReturn.value = addId
  formOpen.value = true
}

function edit(binding: Binding) {
  editing.value = binding
  formReturn.value = editId(binding.name)
  formOpen.value = true
}

// A save changes the list from the platform's answer, or reads it again when the answer held no binding, and says it in the polite
// region: where the job to copy is too, when this save is what brings it.
async function saved(name: string, binding: Binding | undefined) {
  formReturn.value = editId(name)
  const hadJob = showsJob.value
  if (binding === undefined) {
    await load.reload()
    await nextTick()
    document.getElementById(editId(name))?.focus()
  } else {
    keep(binding)
  }
  say(savedBinding(name, !hadJob && showsJob.value))
}

const removeOpen = ref(false)
const removing = ref<Binding>()
const removeReturn = ref(addId)
const removeBusy = ref(false)
const removeRefusal = ref('')

function ask(binding: Binding) {
  removing.value = binding
  removeReturn.value = removeId(binding.name)
  removeRefusal.value = ''
  removeOpen.value = true
}

// The dialog closes once the platform has removed the binding, never before: a refusal keeps it open, which is why `Remove` is a
// button of its own and not the alert dialog's action, which closes it at once.
async function remove() {
  const binding = removing.value
  if (binding === undefined || removeBusy.value) {
    return
  }
  removeBusy.value = true
  removeRefusal.value = ''
  try {
    await api.DELETE('/v1/projects/{project}/trust-bindings/{binding}', { params: { path: { project: props.project.slug, binding: binding.name } } })
    items.value = items.value.filter(held => held.name !== binding.name)
    say(removedBinding(binding.name))
    removeReturn.value = addId
    removeOpen.value = false
  } catch (error) {
    removeRefusal.value = error instanceof ApiProblem ? problemTitle(error, denied) : failureWords('The platform did not answer', error)
  } finally {
    removeBusy.value = false
  }
}

function focusHeadingWhenLinkedTo() {
  if (route.hash === `#${ciAnchor}`) {
    heading.value?.focus()
  }
}
onMounted(focusHeadingWhenLinkedTo)
watch(() => route.hash, focusHeadingWhenLinkedTo, { flush: 'post' })
</script>

<template>
  <Card role="region" :aria-label="ciTitle" class="qp-sheet max-w-3xl shadow-none">
    <CardHeader>
      <CardTitle>
        <h2 :id="ciAnchor" ref="heading" tabindex="-1" class="qp-heading">
          {{ ciTitle }}
        </h2>
      </CardTitle>
      <CardDescription>{{ ciLead }}</CardDescription>
    </CardHeader>
    <CardContent class="grid gap-5">
      <p v-if="!mayManage" class="text-sm">
        {{ roleLine }}
      </p>
      <ProblemNotice v-else-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p v-else-if="load.pending.value" role="status" class="text-muted-foreground min-h-5 text-sm">
        <ShownText v-if="load.words.value" :text="load.words.value" />
      </p>

      <template v-else>
        <p v-if="!trusting" class="text-muted-foreground text-sm">
          {{ ciOff }}
        </p>
        <p v-else-if="items.length === 0" class="text-muted-foreground text-sm">
          {{ noBinding }}
        </p>

        <ul v-if="items.length > 0" class="grid gap-3">
          <li v-for="binding in items" :key="binding.name" class="flex flex-wrap items-start justify-between gap-3 rounded-md border p-3">
            <div class="grid min-w-0 flex-1 gap-1 text-sm">
              <p class="wrap-anywhere">
                <ShownText :text="bindingLine(binding)" />
              </p>
              <p v-if="inactive(binding)" class="text-muted-foreground">
                {{ inactive(binding) }}
              </p>
            </div>
            <div v-if="!archived" class="flex shrink-0 gap-2">
              <Button v-if="trusting" :id="editId(binding.name)" type="button" variant="outline" size="sm" :aria-label="editName(binding.name)" @click="before(editId(binding.name), () => edit(binding))">
                {{ editBinding }}
              </Button>
              <Button :id="removeId(binding.name)" type="button" variant="outline" size="sm" :aria-label="removeName(binding.name)" @click="before(removeId(binding.name), () => ask(binding))">
                {{ removeBinding }}
              </Button>
            </div>
          </li>
        </ul>

        <div v-if="mayAdd">
          <Button :id="addId" type="button" @click="before(addId, add)">
            {{ addBinding }}
          </Button>
        </div>

        <p v-if="submission" class="text-sm">
          {{ submission.before }}<RouterLink :to="{ name: 'run', params: { project: project.slug, run: submission.number } }" class="underline underline-offset-4">{{ submission.run }}</RouterLink>{{ submission.between }}<RelativeTime :at="submission.at" />
        </p>
        <p v-else-if="waiting" class="text-muted-foreground flex items-center gap-2 text-sm">
          <Clock aria-hidden="true" class="size-4 shrink-0" />
          {{ waitingFirst }}
        </p>

        <section v-if="showsJob" class="grid gap-2">
          <h3 class="text-sm font-semibold">
            {{ stepTitle }}
          </h3>
          <p class="text-muted-foreground text-sm">
            <ShownText :text="stepLead(submitURL)" />
          </p>
          <pre tabindex="0" role="region" :aria-label="stepLabel" class="bg-muted text-foreground focus-visible:border-ring focus-visible:ring-ring/50 overflow-x-auto rounded-md border p-3 font-mono text-[13px]/5 outline-none select-all focus-visible:ring-3"><code><template v-for="(line, at) in jobLines" :key="at"><ShownText :text="line" />{{ at < jobLines.length - 1 ? '\n' : '' }}</template></code></pre>
          <div>
            <CopyButton :text="job" :name="copyStep" :what="theJob" />
          </div>
        </section>
      </template>
    </CardContent>
  </Card>

  <TrustBindingForm
    v-model:open="formOpen"
    :project="project"
    :issuers="issuers"
    :taken="names"
    :binding="editing"
    :return-focus-to="formReturn"
    @saved="saved"
  />

  <AlertDialog v-model:open="removeOpen" @update:open="removeRefusal = ''">
    <AlertDialogContent @close-auto-focus="placeFocus($event, removeReturn)">
      <AlertDialogHeader>
        <AlertDialogTitle><ShownText :text="removeTitle(removing?.name ?? '')" /></AlertDialogTitle>
        <AlertDialogDescription><ShownText :text="removeBody(project.name)" /></AlertDialogDescription>
      </AlertDialogHeader>
      <p v-if="removeRefusal" role="alert" class="text-destructive text-sm">
        <ShownText :text="removeRefusal" />
      </p>
      <AlertDialogFooter>
        <AlertDialogCancel>{{ removeDialog.cancel }}</AlertDialogCancel>
        <Button type="button" variant="destructive" :busy="removeBusy" @click="remove">
          {{ removeDialog.confirm }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>
