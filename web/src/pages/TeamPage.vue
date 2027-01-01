<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, nextTick, reactive, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import BusWires from '~/components/BusWires.vue'
import DeleteTeamDialog from '~/components/DeleteTeamDialog.vue'
import PageHead from '~/components/PageHead.vue'
import PagerLine from '~/components/PagerLine.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import RoleSelect from '~/components/RoleSelect.vue'
import ShownText from '~/components/ShownText.vue'
import TeamDialog from '~/components/TeamDialog.vue'
import { Button } from '~/components/ui/button'
import { Field, FieldError, FieldLabel } from '~/components/ui/field'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { useLoad } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { useToast } from '~/composables/useToast'
import { useBus } from '~/composables/useWires'
import { api, ApiProblem } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { archivedBadge } from '~/lib/words/projects'
import { identity, roleOptions, roleWord } from '~/lib/words/settings'
import { pageNames } from '~/lib/words/shell'
import { changeTeamAction, noSuchTeam, personAdded, personRemoved, removeFrom, roleOnOf, teamDeleted, teamNotSent, teamOnProject, teamPeopleHeading, teamProjectsHeading, teamRenamed, teamsAction, teamWhat, teamWords } from '~/lib/words/teams'

/**
 * A team: who is in it, and the role it gives them on each project, in two sheets whose headings read as one sentence and,
 * side by side, joined by the wires of `useBus`. An admin adds a person from those who signed in, takes one out, gives the
 * team a role on an active project, changes or takes away one, renames the team and deletes it; a role that only reads sees
 * words. Each change is asked of the platform at once, and the team is read again after it, so that the page shows what the
 * platform holds. The role on an archived project is words, since the platform refuses to change it.
 */
type Team = components['schemas']['Team']
type Role = components['schemas']['Member']['role']

const route = useRoute()
const router = useRouter()
const session = useSession()
const projects = useProjects()
const toasts = useToast()
const { before } = useStepUp()

const slug = computed(() => String(route.params.team))
const mayWrite = computed(() => session.can('members.write'))

const load = useLoad(teamWhat, async () => {
  const [team, everyone] = await Promise.all([
    api.GET('/v1/teams/{team}', { params: { path: { team: slug.value } } }),
    mayWrite.value ? api.GET('/v1/admin/members') : { data: [] },
  ])
  if (team.data === undefined || everyone.data === undefined) {
    throw new Error('the platform answered the team with nothing')
  }
  return { team: team.data, everyone: everyone.data }
}, { role: session.role(), action: teamsAction, can: rolesWith('members.read') })

const unknown = computed(() => load.error.value instanceof ApiProblem && load.error.value.code === 'team.not-found')
const team = computed(() => load.error.value === undefined ? load.data.value?.team : undefined)

// The people who can be added are those who signed in and are not in the team; the projects, the active ones it has no role on.
const others = computed(() => {
  const members = new Set(team.value?.members.map(member => member.id))
  return (load.data.value?.everyone ?? []).filter(person => !members.has(person.id))
})
const free = computed(() => {
  const given = new Set(team.value?.projects.map(project => project.slug))
  return projects.active.value.filter(project => !given.has(project.slug))
})
const given = roleOptions.filter(option => option.role !== 'none')

const person = ref('')
const project = reactive({ slug: '', role: 'viewer' as Role })
const refused = ref('')
const refusals = reactive({ person: '', project: '', remove: '' })
// Whose row a refused removal is said on.
const removing = ref('')
const busy = ref('')
const renaming = ref(false)
const deleting = ref(false)

function forget() {
  refused.value = ''
  Object.assign(refusals, { person: '', project: '', remove: '' })
}
watch(slug, () => {
  load.data.value = undefined
  person.value = ''
  Object.assign(project, { slug: '', role: 'viewer' })
  forget()
  void load.reload()
})

const denied = computed(() => ({ role: session.role(), action: changeTeamAction, can: rolesWith('members.write') }))
const refusalWords = (error: unknown) => error instanceof ApiProblem ? problemTitle(error, denied.value) : failureWords(teamNotSent, error)

const desk = useTemplateRef<HTMLElement>('desk')
const rows = (kind: 'person' | 'project') => [...desk.value?.querySelectorAll(`[data-${kind}]`) ?? []]
const bus = useBus(desk, () => rows('person'), () => rows('project'))

const head = useTemplateRef('headElement')
// The control that made a change may leave with it: the focus goes to the one that took its row's place, else to the heading.
async function placeFocus(next?: string) {
  await nextTick()
  if (focusLost()) {
    ;((next === undefined ? null : document.getElementById(next)) ?? head.value)?.focus()
  }
}

// One change at a time: asked of the platform, said, and the team read again. A refusal goes to the place it was asked from.
async function change(where: keyof typeof refusals, ask: () => Promise<unknown>, done: string): Promise<boolean> {
  if (busy.value !== '') {
    return false
  }
  busy.value = where
  forget()
  try {
    await ask()
    toasts.say(shownText(done))
    await load.reload()
    return true
  } catch (error) {
    refusals[where] = refusalWords(error)
    return false
  } finally {
    busy.value = ''
  }
}

const renameId = 'team-rename'
const deleteId = 'team-delete'
const personId = 'team-person'
const projectId = 'team-project'
const selectId = (project: string) => `team-role-${project}`
const removeId = (id: string) => `team-remove-${id}`

async function addPerson() {
  const chosen = others.value.find(other => other.id === person.value)
  if (team.value === undefined || chosen === undefined) {
    return
  }
  const path = { team: slug.value, principal: chosen.id }
  if (await change('person', () => api.PUT('/v1/teams/{team}/members/{principal}', { params: { path } }), personAdded(chosen.name, team.value.name))) {
    person.value = ''
    await placeFocus()
  }
}

async function removePerson(member: Team['members'][number]) {
  if (team.value === undefined) {
    return
  }
  const at = team.value.members.findIndex(held => held.id === member.id)
  const path = { team: slug.value, principal: member.id }
  const ask = () => {
    removing.value = member.id
    return api.DELETE('/v1/teams/{team}/members/{principal}', { params: { path } })
  }
  if (await change('remove', ask, personRemoved(member.name, team.value.name))) {
    await placeFocus(removeId(team.value?.members[at]?.id ?? ''))
  }
}

const setOn = (on: string, role: Role) => api.PUT('/v1/projects/{project}/teams/{team}', { params: { path: { project: on, team: slug.value } }, body: { role } })

function chooseRole(next: string) {
  const offered = given.find(option => option.role === next)
  if (offered !== undefined) {
    project.role = offered.role
  }
}

async function addProject() {
  const chosen = free.value.find(active => active.slug === project.slug)
  if (team.value === undefined || chosen === undefined) {
    return
  }
  if (await change('project', () => setOn(chosen.slug, project.role), teamOnProject(team.value.name, project.role, chosen.name))) {
    project.slug = ''
    await placeFocus()
  }
}

// The select says what refuses it, so this throws it.
async function setRole(on: Team['projects'][number], role: Role) {
  const active = () => team.value?.projects.filter(held => !held.archived) ?? []
  const at = active().findIndex(held => held.slug === on.slug)
  await setOn(on.slug, role)
  toasts.say(shownText(teamOnProject(team.value?.name ?? slug.value, role, on.name)))
  await load.reload()
  await placeFocus(selectId(active()[at]?.slug ?? ''))
}

async function renamed(changed: components['schemas']['TeamSummary']) {
  toasts.say(shownText(teamRenamed(changed.name)))
  await load.reload()
}

async function deleted(name: string) {
  toasts.say(shownText(teamDeleted(name)))
  await router.push({ name: 'teams' })
}

const sheet = 'qp-sheet py-1.5 text-card-foreground'
const row = 'flex min-h-14.5 flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 sm:px-6'
const said = 'px-4 py-3 text-sm text-muted-foreground sm:px-6'
const foot = 'mt-1.5 border-t border-border px-4 pt-3.5 pb-3 cramped:px-2 sm:px-6'
const quiet = 'h-10 border-input px-3.5'
// The selects and buttons at the foot are narrower than elsewhere: from 940px the two sheets leave a select little room for
// the words that are all that names it to the eye.
const snug = 'pr-8 pl-3'
</script>

<template>
  <section v-if="unknown" class="flex flex-col items-start gap-3">
    <h1 class="qp-title wrap-anywhere">
      <ShownText :text="noSuchTeam(slug)" />
    </h1>
    <Button as-child variant="outline" size="sm">
      <RouterLink :to="{ name: 'teams' }">
        {{ teamWords.all }}
      </RouterLink>
    </Button>
  </section>

  <section v-else class="flex flex-col gap-6">
    <div class="flex flex-col gap-4">
      <PagerLine class="[&_[data-here]]:font-mono" :back="{ label: pageNames.teams, to: { name: 'teams' } }" :here="slug" />
      <PageHead ref="headElement" :title="team?.name ?? slug">
        <template #actions>
          <template v-if="team !== undefined && mayWrite">
            <Button :id="renameId" type="button" variant="outline" @click="before(renameId, () => renaming = true)">
              {{ teamWords.rename }}
            </Button>
            <Button :id="deleteId" type="button" variant="destructive" @click="before(deleteId, () => deleting = true)">
              {{ teamWords.delete }}
            </Button>
          </template>
        </template>
      </PageHead>
    </div>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="team === undefined" role="status" class="min-h-5 text-sm text-muted-foreground">
      {{ load.words.value }}
    </p>

    <template v-else>
      <!-- The wires are drawn over the gap between the two sheets, in this box's coordinates. -->
      <div ref="desk" class="relative grid items-start gap-6 min-[58.75rem]:grid-cols-2 min-[58.75rem]:gap-x-24">
        <section :aria-label="teamWords.people" class="grid min-w-0 gap-3">
          <h2 class="qp-heading">
            {{ teamPeopleHeading(team.members.length) }}
          </h2>
          <div data-sheet :class="sheet">
            <p v-if="team.members.length === 0" :class="said">
              {{ teamWords.nobody }}
            </p>
            <ul v-else role="list" class="divide-y">
              <li v-for="member in team.members" :key="member.id" data-person :class="row" class="py-2.25">
                <div class="min-w-0">
                  <ShownText :text="member.name" data-name class="block font-semibold wrap-anywhere" />
                  <ShownText :text="identity(member.issuerHost, member.subject)" class="block font-mono text-[0.8125rem]/5 text-muted-foreground wrap-anywhere select-all" />
                </div>
                <Button v-if="mayWrite" :id="removeId(member.id)" type="button" variant="outline" size="sm" class="border-input" :aria-label="shownText(removeFrom(member.name, team.name))" @click="before(removeId(member.id), () => void removePerson(member))">
                  {{ teamWords.remove }}
                </Button>
                <p v-if="refusals.remove && removing === member.id" role="alert" class="basis-full text-sm text-destructive">
                  <ShownText :text="refusals.remove" />
                </p>
              </li>
            </ul>

            <div v-if="mayWrite" :class="foot">
              <p v-if="others.length === 0" class="text-sm text-muted-foreground">
                {{ teamWords.everyone }}
              </p>
              <form v-else class="flex flex-wrap items-start gap-2" @submit.prevent="before(personId, () => void addPerson())">
                <Field class="min-w-0 flex-1 basis-full gap-1.5 sm:basis-0">
                  <FieldLabel :for="personId" class="sr-only">
                    {{ teamWords.addPerson }}
                  </FieldLabel>
                  <NativeSelect
                    :id="personId"
                    v-model="person"
                    required
                    class="w-full"
                    :class="snug"
                    :aria-invalid="refusals.person === '' ? undefined : true"
                    :aria-describedby="refusals.person === '' ? undefined : 'team-person-error'"
                  >
                    <NativeSelectOption value="">
                      {{ teamWords.choosePerson }}
                    </NativeSelectOption>
                    <NativeSelectOption v-for="other in others" :key="other.id" :value="other.id">
                      {{ shownText(`${other.name} · ${identity(other.issuerHost, other.subject)}`) }}
                    </NativeSelectOption>
                  </NativeSelect>
                  <FieldError v-if="refusals.person" id="team-person-error">
                    <ShownText :text="refusals.person" />
                  </FieldError>
                </Field>
                <Button type="submit" variant="outline" :class="quiet" :busy="busy === 'person'">
                  {{ teamWords.add }}
                </Button>
              </form>
            </div>
          </div>
        </section>

        <section :aria-label="teamWords.projects" class="grid min-w-0 gap-3">
          <h2 class="qp-heading">
            {{ teamProjectsHeading(team.members.length, team.projects.length) }}
          </h2>
          <div data-sheet :class="sheet">
            <p v-if="team.projects.length === 0" :class="said">
              {{ teamWords.noProject }}
            </p>
            <ul v-else role="list" class="divide-y">
              <!-- The padding alone centres the select, so that a refusal's line under it grows the row downwards and moves nothing. -->
              <li v-for="on in team.projects" :key="on.slug" data-project :class="row" class="py-3.75">
                <div class="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1 cramped:basis-full">
                  <RouterLink :to="{ name: 'dashboard', params: { project: on.slug } }" class="inline-flex min-h-6 min-w-6 items-center font-semibold text-link underline underline-offset-3 wrap-anywhere">
                    <ShownText :text="on.name" />
                  </RouterLink>
                  <span v-if="on.archived" class="rounded-full bg-muted px-2 py-0.5 text-xs/4 text-muted-foreground">{{ archivedBadge }}</span>
                </div>
                <RoleSelect
                  v-if="mayWrite && !on.archived"
                  :id="selectId(on.slug)"
                  v-model:refused="refused"
                  :label="shownText(roleOnOf(on.name, on.role))"
                  :role="on.role"
                  :give="role => setRole(on, role)"
                  :denied="denied"
                  in-row
                />
                <span v-else data-role><span class="sr-only">{{ `${teamWords.role} ` }}</span>{{ roleWord(on.role) }}</span>
              </li>
            </ul>

            <div v-if="mayWrite" :class="foot">
              <!-- With no list, the page cannot say which projects the team has no role on. -->
              <ProjectsFailed v-if="projects.failure.value !== null" bare :title="projects.failure.value" />
              <p v-else-if="free.length === 0" class="text-sm text-muted-foreground">
                {{ teamWords.everyProject }}
              </p>
              <form v-else class="flex flex-wrap items-start gap-2" @submit.prevent="before(projectId, () => void addProject())">
                <!-- On a phone the project's select takes its own line: its words are all that names it to the eye. -->
                <Field class="min-w-0 flex-1 basis-full gap-1.5 sm:basis-32">
                  <FieldLabel :for="projectId" class="sr-only">
                    {{ teamWords.giveRoleOn }}
                  </FieldLabel>
                  <NativeSelect
                    :id="projectId"
                    v-model="project.slug"
                    required
                    class="w-full"
                    :class="snug"
                    :aria-invalid="refusals.project === '' ? undefined : true"
                    :aria-describedby="refusals.project === '' ? undefined : 'team-project-error'"
                  >
                    <NativeSelectOption value="">
                      {{ teamWords.chooseProject }}
                    </NativeSelectOption>
                    <NativeSelectOption v-for="active in free" :key="active.slug" :value="active.slug">
                      {{ shownText(active.name) }}
                    </NativeSelectOption>
                  </NativeSelect>
                  <FieldError v-if="refusals.project" id="team-project-error">
                    <ShownText :text="refusals.project" />
                  </FieldError>
                </Field>
                <Field class="w-auto gap-1.5">
                  <FieldLabel for="team-project-role" class="sr-only">
                    {{ teamWords.role }}
                  </FieldLabel>
                  <NativeSelect id="team-project-role" :model-value="project.role" :class="snug" @update:model-value="chooseRole">
                    <NativeSelectOption v-for="option in given" :key="option.role" :value="option.role">
                      {{ option.word }}
                    </NativeSelectOption>
                  </NativeSelect>
                </Field>
                <Button type="submit" variant="outline" :class="quiet" :busy="busy === 'project'">
                  {{ teamWords.give }}
                </Button>
              </form>
            </div>
          </div>
        </section>
        <BusWires :bus="bus" />
      </div>

      <template v-if="mayWrite">
        <TeamDialog v-model:open="renaming" :team="team" @saved="renamed" />
        <DeleteTeamDialog v-model:open="deleting" :slug="team.slug" :name="team.name" :people="team.members.length" :projects="team.projects.length" @deleted="deleted(team.name)" />
      </template>
    </template>
  </section>
</template>
