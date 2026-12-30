<script setup lang="ts">
import type { components } from '~/types/api'
import { Search } from '@lucide/vue'
import { computed, nextTick, ref } from 'vue'
import { RouterLink } from 'vue-router'
import CopyButton from '~/components/CopyButton.vue'
import PageHead from '~/components/PageHead.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import RoleSelect from '~/components/RoleSelect.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Input } from '~/components/ui/input'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { usePageToasts } from '~/composables/useToast'
import { api } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { tableSheet } from '~/lib/sheets'
import { shownText } from '~/lib/shown-text'
import { clearPeopleSearch, copyIdentity, identity, inviteColleagues, isNow, memberColumns, membersAction, membersLead, membersTable, membersTitle, membersWhat, noPersonMatches, peopleLine, roleAction, roleOf, roleWord, searchPeople } from '~/lib/words/settings'
import { pageNames } from '~/lib/words/shell'
import { isTime } from '~/lib/words/values'

/**
 * The members (the design's 5.9): the people who signed in, with the role each holds, which an admin changes, and when each
 * was last seen. The lead starts with how many there are, and a way to the teams stands beside the title. A search filters the loaded list by name and identity. An identity is whole in the page, selectable with
 * one click, with a `Copy` of its own for an admin who needs it to give a role elsewhere. The organization keeps at least
 * one admin: the platform's refusal to lower the last is shown as it sends it under that person's select, which then shows
 * the role the platform holds. The page reads its own call and fails and loads alone; a role that cannot write sees the
 * roles as words.
 */
type Member = components['schemas']['Member']

const session = useSession()
const toasts = usePageToasts()

const members = ref<Member[]>([])
const query = ref('')
const searchId = 'members-search'
// The select whose change was refused last.
const refused = ref('')

const denied = { role: session.me.value?.role ?? '', action: membersAction, can: rolesWith('members.read') }
const load = useLoad(membersWhat, async () => {
  const { data } = await api.GET('/v1/admin/members')
  if (data === undefined) {
    throw new Error('the platform answered the members with nothing')
  }
  members.value = data
  return data
}, denied)
const listed = computed(() => load.data.value !== undefined && !load.error.value)

const mayWrite = computed(() => session.can('members.write'))
const lead = computed(() => listed.value ? `${peopleLine(members.value.length, members.value.filter(member => member.role === 'admin').length)}. ${membersLead}` : membersLead)
const words = computed(() => query.value.trim())
const shown = computed(() => {
  const wanted = words.value.toLowerCase()
  return wanted === '' ? members.value : members.value.filter(member => `${member.name} ${identity(member.issuerHost, member.subject)}`.toLowerCase().includes(wanted))
})
const alone = computed(() => members.value.length === 1)

const isSignedIn = (member: Member) => member.issuerHost === session.me.value?.issuerHost && member.subject === session.me.value?.subject

// The platform keeps only the last admin, so an admin may lower their own role: the session asks again, so that the selects, the
// bar's pages and a later refusal's words follow the role they hold now. A select that goes with the role held the focus.
async function followOwnRole() {
  await session.reload()
  await nextTick()
  if (focusLost()) {
    document.getElementById(searchId)?.focus()
  }
}

const changing = computed(() => ({ role: session.me.value?.role ?? '', action: roleAction, can: rolesWith('members.write') }))
async function setRole(member: Member, role: Member['role']) {
  const { data } = await api.PUT('/v1/admin/members/{principal}', { params: { path: { principal: member.id } }, body: { role } })
  if (data === undefined) {
    throw new Error('the platform answered the role with nothing')
  }
  members.value = members.value.map(held => held.id === data.id ? data : held)
  toasts.say(shownText(isNow(data.name, data.role)))
  if (isSignedIn(data)) {
    await followOwnRole()
  }
}

async function clearTheSearch() {
  query.value = ''
  // The button that held the focus gives way to the table.
  await nextTick()
  document.getElementById(searchId)?.focus()
}
</script>

<template>
  <section class="flex flex-col gap-6">
    <PageHead :title="membersTitle">
      <template #lead>
        <p>{{ lead }}</p>
      </template>
      <template #actions>
        <Button v-if="session.can('members.read')" as-child variant="outline">
          <RouterLink :to="{ name: 'teams' }">
            {{ pageNames.teams }}
          </RouterLink>
        </Button>
      </template>
    </PageHead>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="load.words.value" role="status" class="text-muted-foreground text-sm">
      <ShownText :text="load.words.value" />
    </p>

    <template v-else-if="listed">
      <div class="relative w-full sm:w-80">
        <Search class="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2" aria-hidden="true" />
        <Input :id="searchId" v-model="query" type="search" :placeholder="searchPeople" :aria-label="searchPeople" autocomplete="off" class="pl-9" />
      </div>

      <section :aria-label="membersTable" :class="tableSheet">
        <Table v-if="shown.length > 0" class="qp-stack">
          <TableCaption class="sr-only">
            {{ membersTable }}
          </TableCaption>
          <TableHeader>
            <Row>
              <TableHead scope="col">
                {{ memberColumns.name }}
              </TableHead>
              <TableHead scope="col">
                {{ memberColumns.identity }}
              </TableHead>
              <TableHead scope="col">
                {{ memberColumns.role }}
              </TableHead>
              <TableHead scope="col">
                {{ memberColumns.lastSeen }}
              </TableHead>
            </Row>
          </TableHeader>
          <TableBody>
            <Row v-for="member in shown" :key="member.id" class="h-(--qp-row)">
              <TableHead scope="row" class="py-2 font-semibold whitespace-normal text-foreground wrap-anywhere">
                <ShownText :text="member.name" />
              </TableHead>
              <TableCell :data-label="memberColumns.identity" class="max-w-80">
                <span class="flex min-w-0 flex-wrap items-center gap-y-1">
                  <ShownText :text="identity(member.issuerHost, member.subject)" class="me-2 min-w-0 flex-1 basis-0 font-mono text-[0.8125rem]/5 text-muted-foreground select-all max-sm:wrap-anywhere sm:truncate" />
                  <CopyButton :text="identity(member.issuerHost, member.subject)" :name="shownText(copyIdentity(member.name))" />
                </span>
              </TableCell>
              <TableCell :data-label="memberColumns.role">
                <RoleSelect
                  v-if="mayWrite"
                  :id="`role-${member.id}`"
                  v-model:refused="refused"
                  :label="shownText(roleOf(member.name, member.role))"
                  :role="member.role"
                  :give="role => setRole(member, role)"
                  :denied="changing"
                />
                <template v-else>
                  {{ roleWord(member.role) }}
                </template>
              </TableCell>
              <TableCell :data-label="memberColumns.lastSeen" class="whitespace-nowrap">
                <RelativeTime v-if="isTime(member.lastSeenAt)" :at="member.lastSeenAt" />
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
      </section>

      <p v-if="alone" class="text-muted-foreground text-sm">
        {{ inviteColleagues }}
      </p>
    </template>
  </section>
</template>
