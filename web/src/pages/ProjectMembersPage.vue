<script setup lang="ts">
import type { components } from '~/types/api'
import { Search } from '@lucide/vue'
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectSettingsFrame from '~/components/ProjectSettingsFrame.vue'
import RoleSelect from '~/components/RoleSelect.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Input } from '~/components/ui/input'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useAddressProject } from '~/composables/useAddressProject'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { usePageToasts } from '~/composables/useToast'
import { api } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { deniedWords } from '~/lib/words/problems'
import { clearPeopleSearch, identity, membersWhat, noPersonMatches, searchPeople } from '~/lib/words/settings'
import { givenOnProject, giveRoleHereAction, heldOtherwise, projectMembers, projectMembersAction, projectRoleOptions, roleHereWord, roleOnProjectOf, roleSources, teamColumns, teamOnProject, teamRoleHereOf } from '~/lib/words/teams'
import { count } from '~/lib/words/values'

/**
 * Who can do what on a project, and where each role comes from: the organization, the project itself or a team. An admin of the
 * project gives a person or a team a role on it, which the list is read again after, so that it shows what each person holds
 * now; the select of a person who holds more otherwise says so. The platform lets nobody but an admin of the organization
 * change their own role here, so an admin of the project alone has no select on their own row. An archived project's roles are
 * words, and a role that may not read them is told which can.
 */
type Member = components['schemas']['ProjectMember']
type TeamOn = components['schemas']['ProjectMembers']['teams'][number]

const route = useRoute()
const session = useSession()
const toasts = usePageToasts()

const slug = computed(() => String(route.params.project))
const address = useAddressProject(slug)
const project = address.project
const mayRead = computed(() => session.can('members.read', slug.value))
const mayWrite = computed(() => session.can('members.write', slug.value) && project.value?.archivedAt === undefined)
const denied = computed(() => ({ role: session.role(slug.value), action: projectMembersAction, can: rolesWith('members.read') }))
const changing = computed(() => ({ role: session.role(slug.value), action: giveRoleHereAction, can: rolesWith('members.write') }))

// Nothing is asked for a person who may not read it: the answer would be a refusal.
const load = useLoad(membersWhat, async () => {
  if (!mayRead.value) {
    return undefined
  }
  const { data } = await api.GET('/v1/projects/{project}/members', { params: { path: { project: slug.value } } })
  if (data === undefined) {
    throw new Error('the platform answered the members with nothing')
  }
  return data
}, denied.value)
const members = computed(() => load.error.value === undefined ? load.data.value : undefined)

const query = ref('')
const searchId = 'project-members-search'
const refused = ref('')
const shown = computed(() => {
  const wanted = query.value.trim().toLowerCase()
  const people = members.value?.people ?? []
  return wanted === '' ? people : people.filter(member => `${member.name} ${identity(member.issuerHost, member.subject)}`.toLowerCase().includes(wanted))
})
// The page is reused when the person switches project, and the list of projects may say what they can do only once it is read:
// what was read for one project is never drawn for the next.
watch([slug, mayRead], ([now], [before]) => {
  load.data.value = undefined
  if (now !== before) {
    query.value = ''
    refused.value = ''
  }
  void load.reload()
})

const isSignedIn = (member: Member) => member.issuerHost === session.me.value?.issuerHost && member.subject === session.me.value?.subject
const ownRow = (member: Member) => isSignedIn(member) && !session.can('members.write')

// The list is read again after a change, and a change that ends after the person switched project says nothing of the next one.
async function setPerson(member: Member, role: Member['own']) {
  const asked = slug.value
  await api.PUT('/v1/projects/{project}/members/{principal}', { params: { path: { project: asked, principal: member.id } }, body: { role } })
  if (slug.value !== asked) {
    return
  }
  await load.reload()
  const now = members.value?.people.find(person => person.id === member.id)
  if (slug.value === asked && now !== undefined) {
    toasts.say(shownText(givenOnProject(now.name, now, project.value?.name ?? asked)))
  }
}

async function setTeam(team: TeamOn, role: TeamOn['role']) {
  const asked = slug.value
  await api.PUT('/v1/projects/{project}/teams/{team}', { params: { path: { project: asked, team: team.slug } }, body: { role } })
  if (slug.value !== asked) {
    return
  }
  toasts.say(shownText(teamOnProject(team.name, role, project.value?.name ?? asked)))
  await load.reload()
}

async function clearTheSearch() {
  query.value = ''
  // The button that held the focus gives way to the table.
  await nextTick()
  document.getElementById(searchId)?.focus()
}

const heading = 'text-muted-foreground text-xs/4 font-medium tracking-[0.04em] uppercase'
</script>

<template>
  <ProjectSettingsFrame :slug="slug" :address="address">
    <p v-if="!mayRead" class="text-sm">
      {{ deniedWords(denied) }}
    </p>
    <ProblemNotice v-else-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="members === undefined" role="status" class="text-muted-foreground min-h-5 text-sm">
      {{ load.words.value }}
    </p>

    <template v-else>
      <p class="text-muted-foreground text-sm">
        {{ projectMembers.lead }}
      </p>

      <section :aria-label="projectMembers.people" class="flex flex-col gap-4">
        <h2 class="text-base font-semibold">
          {{ projectMembers.people }}
        </h2>
        <div class="relative w-full sm:w-80">
          <Search class="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2" aria-hidden="true" />
          <Input :id="searchId" v-model="query" type="search" :placeholder="searchPeople" :aria-label="searchPeople" autocomplete="off" class="pl-9" />
        </div>
        <div class="bg-card text-card-foreground rounded-xl border shadow-xs">
          <Table v-if="shown.length > 0" class="qp-stack">
            <TableCaption class="sr-only">
              {{ projectMembers.people }}
            </TableCaption>
            <TableHeader>
              <Row>
                <TableHead scope="col" :class="heading">
                  {{ projectMembers.columns.name }}
                </TableHead>
                <TableHead scope="col" :class="heading">
                  {{ projectMembers.columns.identity }}
                </TableHead>
                <TableHead scope="col" :class="heading">
                  {{ projectMembers.columns.role }}
                </TableHead>
                <TableHead scope="col" :class="heading">
                  {{ projectMembers.columns.from }}
                </TableHead>
              </Row>
            </TableHeader>
            <TableBody>
              <Row v-for="member in shown" :key="member.id" class="h-(--qp-row)">
                <TableHead scope="row" class="wrap-anywhere whitespace-normal">
                  <ShownText :text="member.name" />
                </TableHead>
                <TableCell :data-label="projectMembers.columns.identity">
                  <ShownText :text="identity(member.issuerHost, member.subject)" class="font-mono text-[13px]/5 wrap-anywhere whitespace-normal select-all" />
                </TableCell>
                <TableCell :data-label="projectMembers.columns.role">
                  <RoleSelect
                    v-if="mayWrite && !ownRow(member)"
                    :id="`role-here-${member.id}`"
                    v-model:refused="refused"
                    :label="shownText(roleOnProjectOf(member.name, member.own))"
                    :role="member.own"
                    :options="projectRoleOptions"
                    :give="role => setPerson(member, role)"
                    :denied="changing"
                    :note="heldOtherwise(member)"
                  />
                  <template v-else>
                    {{ roleHereWord(member.role) }}<span v-if="mayWrite" class="text-muted-foreground block text-xs/4 whitespace-normal">{{ projectMembers.you }}</span>
                  </template>
                </TableCell>
                <TableCell :data-label="projectMembers.columns.from" class="wrap-anywhere whitespace-normal">
                  <ShownText :text="roleSources(member.sources)" />
                </TableCell>
              </Row>
            </TableBody>
          </Table>
          <Empty v-else class="border-0">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <Search />
              </EmptyMedia>
              <EmptyTitle>{{ noPersonMatches }}</EmptyTitle>
            </EmptyHeader>
            <EmptyContent>
              <Button type="button" variant="outline" size="sm" @click="clearTheSearch">
                {{ clearPeopleSearch }}
              </Button>
            </EmptyContent>
          </Empty>
        </div>
      </section>

      <section :aria-label="projectMembers.teams" class="flex flex-col gap-4">
        <h2 class="text-base font-semibold">
          {{ projectMembers.teams }}
        </h2>
        <p v-if="members.teams.length === 0" class="text-muted-foreground text-sm">
          {{ projectMembers.noTeam }}
        </p>
        <div v-else class="bg-card text-card-foreground rounded-xl border shadow-xs">
          <Table class="qp-stack">
            <TableCaption class="sr-only">
              {{ projectMembers.teams }}
            </TableCaption>
            <TableHeader>
              <Row>
                <TableHead scope="col" :class="heading">
                  {{ teamColumns.team }}
                </TableHead>
                <TableHead scope="col" :class="heading">
                  {{ teamColumns.people }}
                </TableHead>
                <TableHead scope="col" :class="heading">
                  {{ projectMembers.columns.role }}
                </TableHead>
              </Row>
            </TableHeader>
            <TableBody>
              <Row v-for="team in members.teams" :key="team.slug" class="h-(--qp-row)">
                <TableHead scope="row" class="wrap-anywhere whitespace-normal">
                  <RouterLink v-if="session.can('members.read')" :to="{ name: 'team', params: { team: team.slug } }" class="text-foreground inline-flex min-h-6 items-center wrap-anywhere">
                    <ShownText :text="team.name" />
                  </RouterLink>
                  <ShownText v-else :text="team.name" />
                  <ShownText :text="team.slug" class="text-muted-foreground block font-mono text-xs/4 font-normal wrap-anywhere" />
                </TableHead>
                <TableCell :data-label="teamColumns.people" class="tabular-nums">
                  {{ count(team.people) }}
                </TableCell>
                <TableCell :data-label="projectMembers.columns.role">
                  <RoleSelect
                    v-if="mayWrite"
                    :id="`team-here-${team.slug}`"
                    v-model:refused="refused"
                    :label="shownText(teamRoleHereOf(team.name, team.role))"
                    :role="team.role"
                    :options="projectRoleOptions"
                    :give="role => setTeam(team, role)"
                    :denied="changing"
                  />
                  <template v-else>
                    {{ roleHereWord(team.role) }}
                  </template>
                </TableCell>
              </Row>
            </TableBody>
          </Table>
        </div>
      </section>
    </template>
  </ProjectSettingsFrame>
</template>
