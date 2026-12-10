<script setup lang="ts">
import type { components } from '~/types/api'
import { Search } from '@lucide/vue'
import { computed, nextTick, ref } from 'vue'
import CopyButton from '~/components/CopyButton.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyContent, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { Input } from '~/components/ui/input'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { usePageToasts } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { focusLost } from '~/lib/focus'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { clearPeopleSearch, copyIdentity, identity, inviteColleagues, isNow, memberColumns, membersAction, membersLead, membersTable, membersTitle, membersWhat, noPersonMatches, peopleLine, roleAction, roleNotSent, roleOf, roleOptions, roleWord, searchPeople } from '~/lib/words/settings'
import { isTime } from '~/lib/words/values'

/**
 * The members (the design's 5.9): the people who signed in, with the role each holds, which an admin changes, and when each
 * was last seen. A search filters the loaded list by name and identity. An identity is whole in the page, selectable with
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
// What the last change that did not take was refused with, and for whom.
const refusal = ref<{ id: string, words: string }>()
// Each select that a refusal reset is a new element, since a native select keeps what a person chose.
const resets = ref<Record<string, number>>({})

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
const line = computed(() => peopleLine(members.value.length, members.value.filter(member => member.role === 'admin').length))
const words = computed(() => query.value.trim())
const shown = computed(() => {
  const wanted = words.value.toLowerCase()
  return wanted === '' ? members.value : members.value.filter(member => `${member.name} ${identity(member.issuerHost, member.subject)}`.toLowerCase().includes(wanted))
})
const alone = computed(() => members.value.length === 1)

const selectId = (member: Member) => `role-${member.id}`
const refusalId = (member: Member) => `refusal-${member.id}`
const wordsOf = (member: Member) => refusal.value?.id === member.id ? refusal.value.words : ''

const isSignedIn = (member: Member) => member.issuerHost === session.me.value?.issuerHost && member.subject === session.me.value?.subject

// The platform keeps only the last admin, so an admin may lower their own role: the session asks again, so that the selects, the
// sidebar's pages and a later refusal's words follow the role they hold now. A select that goes with the role held the focus.
async function followOwnRole() {
  await session.reload()
  await nextTick()
  if (focusLost()) {
    document.getElementById(searchId)?.focus()
  }
}

async function setRole(member: Member, word: string) {
  const role = roleOptions.find(option => option.word === word)?.role
  if (role === undefined || role === member.role) {
    return
  }
  refusal.value = undefined
  try {
    const { data } = await api.PUT('/v1/admin/members/{principal}', { params: { path: { principal: member.id } }, body: { role } })
    if (data === undefined) {
      throw new Error('the platform answered the role with nothing')
    }
    members.value = members.value.map(held => held.id === data.id ? data : held)
    toasts.say(shownText(isNow(data.name, data.role)))
    if (isSignedIn(data)) {
      await followOwnRole()
    }
  } catch (error) {
    const changing = { role: session.me.value?.role ?? '', action: roleAction, can: rolesWith('members.write') }
    refusal.value = { id: member.id, words: error instanceof ApiProblem ? problemTitle(error, changing) : failureWords(roleNotSent, error) }
    // The select shows what the platform holds again, and keeps the focus the person had in it.
    resets.value = { ...resets.value, [member.id]: (resets.value[member.id] ?? 0) + 1 }
    await nextTick()
    document.getElementById(selectId(member))?.focus()
  }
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
  <section class="flex flex-col gap-6">
    <header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-1">
      <div class="min-w-0">
        <h1 class="text-xl font-semibold tracking-tight">
          {{ membersTitle }}
        </h1>
        <p class="text-muted-foreground mt-1 text-sm">
          {{ membersLead }}
        </p>
      </div>
      <p v-if="listed" class="text-muted-foreground text-sm">
        {{ line }}
      </p>
    </header>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="load.words.value" role="status" class="text-muted-foreground text-sm">
      <ShownText :text="load.words.value" />
    </p>

    <template v-else-if="listed">
      <div class="relative w-full sm:w-80">
        <Search class="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2" aria-hidden="true" />
        <Input :id="searchId" v-model="query" type="search" :placeholder="searchPeople" :aria-label="searchPeople" autocomplete="off" class="pl-9" />
      </div>

      <section :aria-label="membersTable" class="bg-card text-card-foreground rounded-xl border shadow-xs">
        <Table v-if="shown.length > 0" class="qp-stack">
          <TableCaption class="sr-only">
            {{ membersTable }}
          </TableCaption>
          <TableHeader>
            <Row>
              <TableHead scope="col" :class="heading">
                {{ memberColumns.name }}
              </TableHead>
              <TableHead scope="col" :class="heading">
                {{ memberColumns.identity }}
              </TableHead>
              <TableHead scope="col" :class="heading">
                {{ memberColumns.role }}
              </TableHead>
              <TableHead scope="col" :class="heading">
                {{ memberColumns.lastSeen }}
              </TableHead>
            </Row>
          </TableHeader>
          <TableBody>
            <Row v-for="member in shown" :key="member.id" class="h-(--qp-row)">
              <TableHead scope="row" class="wrap-anywhere whitespace-normal">
                <ShownText :text="member.name" />
              </TableHead>
              <TableCell :data-label="memberColumns.identity" class="max-w-80">
                <span class="flex min-w-0 flex-wrap items-center gap-y-1">
                  <ShownText :text="identity(member.issuerHost, member.subject)" class="me-2 min-w-0 flex-1 basis-0 font-mono text-[13px]/5 select-all max-sm:wrap-anywhere sm:truncate" />
                  <CopyButton :text="identity(member.issuerHost, member.subject)" :name="shownText(copyIdentity(member.name))" />
                </span>
              </TableCell>
              <TableCell :data-label="memberColumns.role">
                <div v-if="mayWrite" class="flex min-w-0 flex-col items-end gap-1 sm:items-start">
                  <NativeSelect
                    :id="selectId(member)"
                    :key="resets[member.id] ?? 0"
                    :model-value="roleWord(member.role)"
                    :aria-label="shownText(roleOf(member.name, member.role))"
                    :aria-describedby="wordsOf(member) === '' ? undefined : refusalId(member)"
                    :aria-invalid="wordsOf(member) === '' ? undefined : true"
                    class="h-7 py-0"
                    @update:model-value="setRole(member, String($event))"
                  >
                    <NativeSelectOption v-for="option in roleOptions" :key="option.word" :value="option.word">
                      {{ option.word }}
                    </NativeSelectOption>
                  </NativeSelect>
                  <p v-if="wordsOf(member) !== ''" :id="refusalId(member)" role="alert" class="text-destructive text-xs/4 whitespace-normal">
                    <ShownText :text="wordsOf(member)" />
                  </p>
                </div>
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
