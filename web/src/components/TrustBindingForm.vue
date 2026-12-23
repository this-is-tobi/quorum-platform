<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import CopyButton from '~/components/CopyButton.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { Label } from '~/components/ui/label'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { repositoryLink } from '~/lib/repository'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { bindingEvents, bindingForm, copyCommand, defaultEvents, defaultWorkflow, firstFreeName, forgeOption, hasNameShape, idsCommand, issuerMoves, manageAction, nameInvalid, theCommand } from '~/lib/words/ci'
import { failureWords, problemTitle } from '~/lib/words/problems'

/**
 * The dialog that adds a trust binding to a project or edits one (the design's 5.2, drawn as `AddProjectDialog` and
 * `ReasonDialog` are): the binding's name, its forge, the repository, the two ids a token is matched on, the workflow and the
 * events. An add sends `If-None-Match: *`, so that a name the project holds is refused and never replaced (RC14), and starts
 * on the first free name of `ci`, `ci-2` and so on; an edit shows the name, which is the binding's address and never
 * changes. The forge is the text of the one issuer the platform trusts, and a select when it trusts several; a binding whose
 * issuer is not trusted any more starts on the first that is.
 *
 * The form asks nothing of the browser's own validation, so that every problem is the platform's, in its words: it is drawn
 * under its field, which is marked invalid and names it, and the focus goes to the first field in error (the repository's id
 * for the ids, the first event for the events). The two ids are typed as text, with the numeric keypad, and sent as numbers; a
 * text that is no whole number is sent as 0, which the platform refuses with its own words. A refusal that is no field's
 * is drawn above the buttons. The one problem the form tells itself is a name that would break the route it is the last part of
 * (empty, a slash, a space): it is drawn the same way, in the platform's own words, and no request is made. The command that reads
 * the ids is built only from a repository that has a repository's shape.
 *
 * The fields are drawn from the binding of each opening. Where the focus goes when the dialog closes is told by
 * `returnFocusTo`, the id of the button that opened it, or of the saved binding's `Edit` once a save has moved it. A save says
 * `saved` with the name and the binding the platform answered, which is none when it answered with no body: the page reads again.
 */
type Binding = components['schemas']['Binding']
type Project = components['schemas']['Project']

const props = defineProps<{
  project: Pick<Project, 'slug' | 'repository'>
  /** The issuers the platform trusts, which a binding names one of. */
  issuers: string[]
  /** The names the project holds, which an add starts away from. */
  taken: string[]
  /** The binding an edit changes; none for an add. */
  binding?: Binding
  returnFocusTo: string
}>()
const emit = defineEmits<{ saved: [name: string, binding: Binding | undefined] }>()
const open = defineModel<boolean>('open', { default: false })

type Where = 'name' | 'forge' | 'repository' | 'ids' | 'workflow' | 'events' | 'form'

const ids = {
  name: 'ci-name',
  forge: 'ci-forge',
  repository: 'ci-repository',
  repositoryId: 'ci-repository-id',
  ownerId: 'ci-owner-id',
  workflow: 'ci-workflow',
  event: (event: string) => `ci-event-${event}`,
}
// What the first field in error is, by where the platform's refusal belongs.
const focusOf: Record<Exclude<Where, 'form'>, string> = {
  name: ids.name,
  forge: ids.forge,
  repository: ids.repository,
  ids: ids.repositoryId,
  workflow: ids.workflow,
  events: ids.event(bindingEvents[0]),
}
const codes: Record<string, Where> = {
  'trust-binding.name-invalid': 'name',
  'trust-binding.name-taken': 'name',
  'trust-binding.issuer-unknown': 'forge',
  'trust-binding.repository-invalid': 'repository',
  'trust-binding.ids-invalid': 'ids',
  'trust-binding.workflow-invalid': 'workflow',
  'trust-binding.events-invalid': 'events',
}

const { role } = useSession()

const editing = computed(() => props.binding !== undefined)
const chooses = computed(() => props.issuers.length > 1)
const draft = reactive({ name: '', issuer: '', repository: '', repositoryId: '', ownerId: '', workflow: '', events: [] as string[] })
const busy = ref(false)
const refusal = ref<{ where: Where, title: string }>()

function reset() {
  const held = props.binding
  draft.name = held?.name ?? firstFreeName(props.taken)
  draft.issuer = held !== undefined && props.issuers.includes(held.issuer) ? held.issuer : (props.issuers[0] ?? '')
  draft.repository = held?.repository ?? repositoryLink(props.project.repository)?.path ?? ''
  draft.repositoryId = held === undefined ? '' : String(held.repositoryId)
  draft.ownerId = held === undefined ? '' : String(held.ownerId)
  draft.workflow = held?.workflow ?? defaultWorkflow
  draft.events = held === undefined ? [...defaultEvents] : [...held.events]
  refusal.value = undefined
}
reset()
// The dialog's content is drawn only while it is open; the fields are the next opening's own, never the last one's.
watch(open, (now) => {
  if (now) {
    reset()
  }
})

// A binding whose issuer is not trusted any more starts on the first one that is, and a save moves it there: its ids are the
// old forge's numbers, which the new one numbers otherwise.
const moves = computed(() => {
  const was = props.binding?.issuer
  return was !== undefined && draft.issuer !== '' && !props.issuers.includes(was) ? issuerMoves(was, draft.issuer) : ''
})

const title = computed(() => props.binding === undefined ? bindingForm.addTitle : bindingForm.editTitle(props.binding.name))
const command = computed(() => idsCommand(draft.repository))
const shownAt = (where: Where) => computed(() => refusal.value?.where === where ? refusal.value.title : '')
const nameRefusal = shownAt('name')
const forgeRefusal = shownAt('forge')
const repositoryRefusal = shownAt('repository')
const idsRefusal = shownAt('ids')
const workflowRefusal = shownAt('workflow')
const eventsRefusal = shownAt('events')
const formRefusal = shownAt('form')

// A field's help, and its error while it has one, which a screen reader reads after the field's name.
const describedBy = (id: string, error: string, ...before: string[]) => [...before, error === '' ? '' : `${id}-error`].filter(part => part !== '').join(' ')
const idsDescribedBy = computed(() => describedBy('ci-ids', idsRefusal.value, 'ci-ids-help', 'ci-ids-command'))
const invalid = (error: string) => error === '' ? undefined : true

function chosen(event: string, now: boolean) {
  draft.events = now ? [...draft.events, event] : draft.events.filter(held => held !== event)
}

// A whole number of at most 15 digits, which a number holds exactly; any other text is 0, which the platform refuses.
function asId(text: string): number {
  const trimmed = text.trim()
  return /^\d{1,15}$/.test(trimmed) ? Number(trimmed) : 0
}

function refused(error: unknown): { where: Where, title: string } {
  if (!(error instanceof ApiProblem)) {
    return { where: 'form', title: failureWords('The platform did not answer', error) }
  }
  let where = codes[error.code] ?? 'form'
  // A field that is drawn as text has no place for a refusal under it.
  if ((where === 'name' && editing.value) || (where === 'forge' && !chooses.value)) {
    where = 'form'
  }
  return { where, title: problemTitle(error, { role: role(props.project.slug), action: manageAction, can: rolesWith('projects.write') }) }
}

// A problem is drawn under its field, which takes the focus; one that is no field's is drawn above the buttons.
async function show(problem: { where: Where, title: string }) {
  refusal.value = problem
  if (problem.where !== 'form') {
    await nextTick()
    document.getElementById(focusOf[problem.where])?.focus()
  }
}

async function save() {
  if (busy.value) {
    return
  }
  const name = props.binding?.name ?? draft.name.trim()
  // The name is the last part of the route: one that would break it (an empty one, a slash) is told here, and no request is made.
  if (!editing.value && !hasNameShape(name)) {
    await show({ where: 'name', title: nameInvalid })
    return
  }
  busy.value = true
  refusal.value = undefined
  let answer: Binding | undefined
  try {
    const { data } = await api.PUT('/v1/projects/{project}/trust-bindings/{binding}', {
      params: { path: { project: props.project.slug, binding: name }, header: editing.value ? undefined : { 'If-None-Match': '*' } },
      body: {
        issuer: draft.issuer,
        repository: draft.repository.trim(),
        repositoryId: asId(draft.repositoryId),
        ownerId: asId(draft.ownerId),
        workflow: draft.workflow.trim(),
        events: bindingEvents.filter(event => draft.events.includes(event)),
      },
    })
    answer = data
  } catch (error) {
    await show(refused(error))
    return
  } finally {
    busy.value = false
  }
  // The save worked: nothing after it can fail it. An answer with no binding is the page's to read again.
  emit('saved', name, answer)
  open.value = false
}

// The button that opened the dialog is not the dialog's trigger, so the focus is put back by hand: where the page says, else the page's content.
function placeFocus(event: Event) {
  event.preventDefault()
  ;(document.getElementById(props.returnFocusTo) ?? document.getElementById('main'))?.focus()
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[calc(100dvh-2rem)] overflow-y-auto" :aria-describedby="undefined" @close-auto-focus="placeFocus">
      <DialogHeader>
        <DialogTitle><ShownText :text="title" /></DialogTitle>
      </DialogHeader>
      <form class="grid gap-4" novalidate @submit.prevent="save">
        <Field v-if="binding === undefined">
          <FieldLabel :for="ids.name">
            {{ bindingForm.name }}
          </FieldLabel>
          <Input
            :id="ids.name"
            v-model="draft.name"
            required
            autocomplete="off"
            spellcheck="false"
            class="font-mono"
            :aria-invalid="invalid(nameRefusal)"
            :aria-describedby="describedBy(ids.name, nameRefusal, 'ci-name-help')"
          />
          <FieldDescription id="ci-name-help" class="text-xs/4">
            {{ bindingForm.nameHelp }}
          </FieldDescription>
          <FieldError v-if="nameRefusal" id="ci-name-error">
            <ShownText :text="nameRefusal" />
          </FieldError>
        </Field>
        <Field v-else>
          <dl>
            <dt class="text-sm/none font-medium">
              {{ bindingForm.name }}
            </dt>
            <dd class="mt-3 font-mono text-sm wrap-anywhere">
              <ShownText :text="binding.name" />
            </dd>
          </dl>
        </Field>

        <Field v-if="chooses">
          <FieldLabel :for="ids.forge">
            {{ bindingForm.forge }}
          </FieldLabel>
          <NativeSelect :id="ids.forge" v-model="draft.issuer" :aria-invalid="invalid(forgeRefusal)" :aria-describedby="describedBy(ids.forge, forgeRefusal, ...(moves === '' ? [] : ['ci-forge-help'])) || undefined">
            <NativeSelectOption v-for="issuer in issuers" :key="issuer" :value="issuer">
              {{ shownText(forgeOption(issuer)) }}
            </NativeSelectOption>
          </NativeSelect>
          <FieldDescription v-if="moves" id="ci-forge-help" class="text-xs/4">
            <ShownText :text="moves" />
          </FieldDescription>
          <FieldError v-if="forgeRefusal" id="ci-forge-error">
            <ShownText :text="forgeRefusal" />
          </FieldError>
        </Field>
        <Field v-else>
          <dl>
            <dt class="text-sm/none font-medium">
              {{ bindingForm.forge }}
            </dt>
            <dd class="mt-3 text-sm wrap-anywhere" :aria-describedby="moves === '' ? undefined : 'ci-forge-help'">
              <ShownText :text="forgeOption(draft.issuer)" />
            </dd>
          </dl>
          <FieldDescription v-if="moves" id="ci-forge-help" class="text-xs/4">
            <ShownText :text="moves" />
          </FieldDescription>
        </Field>

        <Field>
          <FieldLabel :for="ids.repository">
            {{ bindingForm.repository }}
          </FieldLabel>
          <Input
            :id="ids.repository"
            v-model="draft.repository"
            required
            autocomplete="off"
            spellcheck="false"
            class="font-mono"
            :aria-invalid="invalid(repositoryRefusal)"
            :aria-describedby="describedBy('ci-repository', repositoryRefusal, 'ci-repository-help')"
          />
          <FieldDescription id="ci-repository-help" class="text-xs/4">
            {{ bindingForm.repositoryHelp }}
          </FieldDescription>
          <FieldError v-if="repositoryRefusal" id="ci-repository-error">
            <ShownText :text="repositoryRefusal" />
          </FieldError>
        </Field>

        <div class="grid gap-3">
          <div class="grid gap-4 sm:grid-cols-2">
            <Field>
              <FieldLabel :for="ids.repositoryId">
                {{ bindingForm.repositoryId }}
              </FieldLabel>
              <Input
                :id="ids.repositoryId"
                v-model="draft.repositoryId"
                inputmode="numeric"
                pattern="[0-9]*"
                required
                autocomplete="off"
                spellcheck="false"
                class="font-mono"
                :aria-invalid="invalid(idsRefusal)"
                :aria-describedby="idsDescribedBy"
              />
            </Field>
            <Field>
              <FieldLabel :for="ids.ownerId">
                {{ bindingForm.ownerId }}
              </FieldLabel>
              <Input
                :id="ids.ownerId"
                v-model="draft.ownerId"
                inputmode="numeric"
                pattern="[0-9]*"
                required
                autocomplete="off"
                spellcheck="false"
                class="font-mono"
                :aria-invalid="invalid(idsRefusal)"
                :aria-describedby="idsDescribedBy"
              />
            </Field>
          </div>
          <p id="ci-ids-help" class="text-muted-foreground text-xs/4">
            {{ bindingForm.idsHelp }}
          </p>
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
            <code id="ci-ids-command" class="bg-muted text-foreground rounded px-1.5 py-0.5 font-mono text-[13px] wrap-anywhere select-all">{{ command }}</code>
            <CopyButton :text="command" :name="copyCommand" :what="theCommand" />
          </div>
          <FieldError v-if="idsRefusal" id="ci-ids-error">
            <ShownText :text="idsRefusal" />
          </FieldError>
        </div>

        <Field>
          <FieldLabel :for="ids.workflow">
            {{ bindingForm.workflow }}
          </FieldLabel>
          <Input
            :id="ids.workflow"
            v-model="draft.workflow"
            required
            autocomplete="off"
            spellcheck="false"
            class="font-mono"
            :aria-invalid="invalid(workflowRefusal)"
            :aria-describedby="describedBy('ci-workflow', workflowRefusal, 'ci-workflow-help')"
          />
          <FieldDescription id="ci-workflow-help" class="text-xs/4">
            {{ bindingForm.workflowHelp }}
          </FieldDescription>
          <FieldError v-if="workflowRefusal" id="ci-workflow-error">
            <ShownText :text="workflowRefusal" />
          </FieldError>
        </Field>

        <!-- The browser's own fieldset and checkboxes: the kit's would be chunks that the queue's page shares with this form, and its budget (39.8 of 40 KB gzipped) has no room for them. -->
        <fieldset class="flex flex-col gap-2" :aria-describedby="describedBy('ci-events', eventsRefusal, 'ci-events-help')">
          <legend class="text-sm font-medium">
            {{ bindingForm.events }}
          </legend>
          <div class="flex flex-wrap gap-x-5 gap-y-2">
            <div v-for="event in bindingEvents" :key="event" class="flex items-center gap-2">
              <input
                :id="ids.event(event)"
                type="checkbox"
                class="accent-primary focus-visible:outline-ring size-6 shrink-0 focus-visible:outline-2 focus-visible:outline-offset-2"
                :checked="draft.events.includes(event)"
                :aria-invalid="invalid(eventsRefusal)"
                @change="chosen(event, ($event.target as HTMLInputElement).checked)"
              >
              <Label :for="ids.event(event)" class="font-mono font-normal">
                {{ event }}
              </Label>
            </div>
          </div>
          <FieldDescription id="ci-events-help" class="text-xs/4">
            {{ bindingForm.eventsHelp }}
          </FieldDescription>
          <FieldError v-if="eventsRefusal" id="ci-events-error">
            <ShownText :text="eventsRefusal" />
          </FieldError>
        </fieldset>

        <p v-if="formRefusal" role="alert" class="text-destructive text-sm">
          <ShownText :text="formRefusal" />
        </p>
        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">
            {{ bindingForm.cancel }}
          </Button>
          <Button type="submit" :busy="busy">
            {{ bindingForm.save }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
