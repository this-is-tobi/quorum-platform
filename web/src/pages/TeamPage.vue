<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, nextTick, reactive, ref, useTemplateRef, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import DeleteTeamDialog from '~/components/DeleteTeamDialog.vue'
import PageHead from '~/components/PageHead.vue'
import PagerLine from '~/components/PagerLine.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import RoleSelect from '~/components/RoleSelect.vue'
import ShownText from '~/components/ShownText.vue'
import TeamDialog from '~/components/TeamDialog.vue'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '~/components/ui/card'
import { Field, FieldError, FieldLabel } from '~/components/ui/field'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useLoad } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { useToast } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { archivedBadge } from '~/lib/words/projects'
import { identity, roleOptions, roleWord } from '~/lib/words/settings'
import { pageNames } from '~/lib/words/shell'
import { changeTeamAction, noSuchTeam, personAdded, personRemoved, removeFrom, roleOnOf, teamDeleted, teamLine, teamNotSent, teamOnProject, teamRenamed, teamsAction, teamWhat, teamWords } from '~/lib/words/teams'

/**
 * A team: who is in it, and the role it gives them on each project. An admin adds a person from those who signed in, takes one
 * out, gives the team a role on an active project, changes or takes away one, renames the team and deletes it; a role that only
 * reads sees words. Each change is asked of the platform at once, and the team is read again after it, so that the page shows
 * what the platform holds. The role on an archived project is words, since the platform refuses to change it.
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
  if (await change('remove', () => api.DELETE('/v1/teams/{team}/members/{principal}', { params: { path } }), personRemoved(member.name, team.value.name))) {
    await placeFocus(removeId(team.value?.members[at]?.id ?? ''))
  }
}

const setOn = (on: string, role: Role) => api.PUT('/v1/projects/{project}/teams/{team}', { params: { path: { project: on, team: slug.value } }, body: { role } })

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
  const rows = () => team.value?.projects.filter(held => !held.archived) ?? []
  const at = rows().findIndex(held => held.slug === on.slug)
  await setOn(on.slug, role)
  toasts.say(shownText(teamOnProject(team.value?.name ?? slug.value, role, on.name)))
  await load.reload()
  await placeFocus(selectId(rows()[at]?.slug ?? ''))
}

async function renamed(changed: components['schemas']['TeamSummary']) {
  toasts.say(shownText(teamRenamed(changed.name)))
  await load.reload()
}

async function deleted(name: string) {
  toasts.say(shownText(teamDeleted(name)))
  await router.push({ name: 'teams' })
}

const heading = 'text-muted-foreground text-xs/4 font-medium tracking-[0.04em] uppercase'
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
    <PagerLine class="[&_[data-here]]:font-mono" :back="{ label: pageNames.teams, to: { name: 'teams' } }" :here="slug" />
    <PageHead ref="headElement" :title="team?.name ?? slug">
      <template #lead>
        <p v-if="team !== undefined">
          {{ teamLine(team.members.length, team.projects.length) }}
        </p>
      </template>
      <template #actions>
        <template v-if="team !== undefined && mayWrite">
          <Button :id="renameId" type="button" variant="outline" @click="before(renameId, () => renaming = true)">
            {{ teamWords.rename }}
          </Button>
          <Button :id="deleteId" type="button" variant="outline" @click="before(deleteId, () => deleting = true)">
            {{ teamWords.delete }}
          </Button>
        </template>
      </template>
    </PageHead>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="team === undefined" role="status" class="text-muted-foreground min-h-5 text-sm">
      {{ load.words.value }}
    </p>

    <template v-else>
      <section :aria-label="teamWords.people">
        <Card class="qp-sheet shadow-none">
          <CardHeader>
            <CardTitle>
              <h2 class="qp-heading">
                {{ teamWords.people }}
              </h2>
            </CardTitle>
          </CardHeader>
          <CardContent class="grid gap-5">
            <p v-if="team.members.length === 0" class="text-muted-foreground text-sm">
              {{ teamWords.nobody }}
            </p>
            <Table v-else class="qp-stack">
              <TableCaption class="sr-only">
                {{ teamWords.people }}
              </TableCaption>
              <TableHeader>
                <Row>
                  <TableHead scope="col" :class="heading">
                    {{ teamWords.columns.name }}
                  </TableHead>
                  <TableHead scope="col" :class="heading">
                    {{ teamWords.columns.identity }}
                  </TableHead>
                  <TableHead v-if="mayWrite" scope="col">
                    <span class="sr-only">{{ teamWords.columns.actions }}</span>
                  </TableHead>
                </Row>
              </TableHeader>
              <TableBody>
                <Row v-for="member in team.members" :key="member.id" class="h-(--qp-row)">
                  <TableHead scope="row" class="wrap-anywhere whitespace-normal">
                    <ShownText :text="member.name" />
                  </TableHead>
                  <TableCell :data-label="teamWords.columns.identity">
                    <ShownText :text="identity(member.issuerHost, member.subject)" class="font-mono text-[13px]/5 wrap-anywhere whitespace-normal select-all" />
                  </TableCell>
                  <TableCell v-if="mayWrite" class="text-right">
                    <Button :id="removeId(member.id)" type="button" variant="outline" size="sm" :aria-label="shownText(removeFrom(member.name, team.name))" @click="before(removeId(member.id), () => void removePerson(member))">
                      {{ teamWords.remove }}
                    </Button>
                  </TableCell>
                </Row>
              </TableBody>
            </Table>
            <p v-if="refusals.remove" role="alert" class="text-destructive text-sm">
              <ShownText :text="refusals.remove" />
            </p>

            <template v-if="mayWrite">
              <p v-if="others.length === 0" class="text-muted-foreground text-sm">
                {{ teamWords.everyone }}
              </p>
              <form v-else class="grid max-w-xl gap-3" @submit.prevent="before(personId, () => void addPerson())">
                <Field>
                  <FieldLabel :for="personId">
                    {{ teamWords.addPerson }}
                  </FieldLabel>
                  <NativeSelect
                    :id="personId"
                    v-model="person"
                    required
                    class="w-full"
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
                <div>
                  <Button type="submit" :busy="busy === 'person'">
                    {{ teamWords.add }}
                  </Button>
                </div>
              </form>
            </template>
          </CardContent>
        </Card>
      </section>

      <section :aria-label="teamWords.projects">
        <Card class="qp-sheet shadow-none">
          <CardHeader>
            <CardTitle>
              <h2 class="qp-heading">
                {{ teamWords.projects }}
              </h2>
            </CardTitle>
          </CardHeader>
          <CardContent class="grid gap-5">
            <p v-if="team.projects.length === 0" class="text-muted-foreground text-sm">
              {{ teamWords.noProject }}
            </p>
            <Table v-else class="qp-stack">
              <TableCaption class="sr-only">
                {{ teamWords.projects }}
              </TableCaption>
              <TableHeader>
                <Row>
                  <TableHead scope="col" :class="heading">
                    {{ teamWords.columns.project }}
                  </TableHead>
                  <TableHead scope="col" :class="heading">
                    {{ teamWords.columns.role }}
                  </TableHead>
                </Row>
              </TableHeader>
              <TableBody>
                <Row v-for="on in team.projects" :key="on.slug" class="h-(--qp-row)">
                  <TableHead scope="row" class="wrap-anywhere whitespace-normal">
                    <RouterLink :to="{ name: 'dashboard', params: { project: on.slug } }" class="text-foreground inline-flex min-h-6 items-center wrap-anywhere">
                      <ShownText :text="on.name" />
                    </RouterLink>
                    <span v-if="on.archived" class="bg-muted text-muted-foreground ml-2 rounded-full px-2 py-0.5 text-xs/4 font-normal">{{ archivedBadge }}</span>
                  </TableHead>
                  <TableCell :data-label="teamWords.columns.role">
                    <RoleSelect
                      v-if="mayWrite && !on.archived"
                      :id="selectId(on.slug)"
                      v-model:refused="refused"
                      :label="shownText(roleOnOf(on.name, on.role))"
                      :role="on.role"
                      :give="role => setRole(on, role)"
                      :denied="denied"
                    />
                    <template v-else>
                      {{ roleWord(on.role) }}
                    </template>
                  </TableCell>
                </Row>
              </TableBody>
            </Table>

            <template v-if="mayWrite">
              <!-- With no list, the page cannot say which projects the team has no role on. -->
              <ProjectsFailed v-if="projects.failure.value !== null" :title="projects.failure.value" />
              <p v-else-if="free.length === 0" class="text-muted-foreground text-sm">
                {{ teamWords.everyProject }}
              </p>
              <form v-else class="grid max-w-xl gap-3" @submit.prevent="before(projectId, () => void addProject())">
                <div class="grid gap-3 sm:grid-cols-[1fr_auto]">
                  <Field>
                    <FieldLabel :for="projectId">
                      {{ teamWords.giveRoleOn }}
                    </FieldLabel>
                    <NativeSelect
                      :id="projectId"
                      v-model="project.slug"
                      required
                      class="w-full"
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
                  <Field>
                    <FieldLabel for="team-project-role">
                      {{ teamWords.role }}
                    </FieldLabel>
                    <NativeSelect id="team-project-role" v-model="project.role">
                      <NativeSelectOption v-for="option in given" :key="option.role" :value="option.role">
                        {{ option.word }}
                      </NativeSelectOption>
                    </NativeSelect>
                  </Field>
                </div>
                <div>
                  <Button type="submit" :busy="busy === 'project'">
                    {{ teamWords.give }}
                  </Button>
                </div>
              </form>
            </template>
          </CardContent>
        </Card>
      </section>

      <template v-if="mayWrite">
        <TeamDialog v-model:open="renaming" :team="team" @saved="renamed" />
        <DeleteTeamDialog v-model:open="deleting" :slug="team.slug" :name="team.name" :people="team.members.length" :projects="team.projects.length" @deleted="deleted(team.name)" />
      </template>
    </template>
  </section>
</template>
