<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, ref } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Select } from '~/components/ui/select'
import { useLoad } from '~/composables/useLoad'
import { useNow } from '~/composables/useNow'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { shownText } from '~/lib/shown-text'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { relativeTime } from '~/lib/words/values'

/**
 * The admin page (Decisions 31 and 34), mounted at two addresses, one part each: the `platform` part says what the
 * platform chose, in the lines the API sends and the start log prints, and the `members` part lists the people who
 * signed in with the role each holds, which an admin changes. The organization keeps at least one admin: the
 * platform's refusal to lower the last is shown as it sends it.
 */
defineProps<{ part: 'members' | 'platform' }>()

type Member = components['schemas']['Member']

// The roles a person can hold, as the page says them: the API's `none` is `no role`.
const roles: { word: string, role: Member['role'] }[] = [
  { word: 'viewer', role: 'viewer' },
  { word: 'triager', role: 'triager' },
  { word: 'admin', role: 'admin' },
  { word: 'no role', role: 'none' },
]
const words = roles.map(held => held.word)
const wordOf = (role: Member['role']) => roles.find(held => held.role === role)?.word ?? role

const { me } = useSession()
const { say } = useToast()

const members = ref<Member[]>([])
const refusal = ref('')
const now = useNow()

const denied = computed(() => ({ role: me.value?.role ?? '', action: 'open the admin page', can: rolesWith('settings.read') }))
const load = useLoad('the admin page', async () => {
  const [chosen, listed] = await Promise.all([api.GET('/v1/admin/choices'), api.GET('/v1/admin/members')])
  if (chosen.data === undefined || listed.data === undefined) {
    throw new Error('the platform answered the admin page with nothing')
  }
  members.value = listed.data
  return chosen.data
}, denied.value)
const choices = load.data

const identity = (member: Member) => `${member.issuerHost === '' ? 'this machine' : member.issuerHost} · ${member.subject}`

async function setRole(member: Member, word: string) {
  const role = roles.find(held => held.word === word)?.role
  if (role === undefined || role === member.role) {
    return
  }
  refusal.value = ''
  try {
    const { data } = await api.PUT('/v1/admin/members/{principal}', { params: { path: { principal: member.id } }, body: { role } })
    if (data === undefined) {
      throw new Error('the platform answered the role with nothing')
    }
    members.value = members.value.map(held => held.id === data.id ? data : held)
    say(shownText(`${data.name} is now ${wordOf(data.role)}.`))
  } catch (error) {
    const changing = { role: me.value?.role ?? '', action: 'set a role', can: rolesWith('members.write') }
    refusal.value = shownText(error instanceof ApiProblem ? problemTitle(error, changing) : failureWords('The role did not reach the platform', error))
  }
}
</script>

<template>
  <section class="mx-auto max-w-4xl py-4">
    <p v-if="load.words.value" role="status" class="text-sm text-muted-foreground">
      <ShownText :text="load.words.value" />
    </p>

    <template v-if="choices && !load.error.value">
      <template v-if="part === 'platform'">
        <h1 class="text-lg font-semibold">
          What the platform chose
        </h1>
        <ul aria-label="Choices" class="mt-2 space-y-1">
          <li v-for="(line, index) in choices.lines" :key="index">
            <ShownText :text="line" />
          </li>
        </ul>
      </template>

      <template v-else>
        <h1 class="text-lg font-semibold">
          Members
        </h1>
        <p v-if="refusal" role="alert" class="mt-2 text-sm">
          {{ refusal }}
        </p>
        <table class="mt-2 w-full border-collapse text-left text-sm">
          <caption class="sr-only">
            Members
          </caption>
          <thead>
            <tr class="border-b border-border text-muted-foreground">
              <th class="py-1 pr-3 font-normal">
                Name
              </th>
              <th class="py-1 pr-3 font-normal">
                Identity
              </th>
              <th class="py-1 pr-3 font-normal">
                Role
              </th>
              <th class="py-1 font-normal">
                Last seen
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="member in members" :key="member.id" class="border-b border-border">
              <td class="py-1 pr-3">
                <ShownText :text="member.name" />
              </td>
              <td class="py-1 pr-3">
                <ShownText :text="identity(member)" />
              </td>
              <td class="py-1 pr-3">
                <Select
                  :options="words"
                  :model-value="wordOf(member.role)"
                  :aria-label="shownText(`Role of ${member.name}: ${wordOf(member.role)}`)"
                  @update:model-value="setRole(member, $event)"
                />
              </td>
              <td class="py-1 whitespace-nowrap">
                {{ relativeTime(member.lastSeenAt, now) }}
              </td>
            </tr>
          </tbody>
        </table>
      </template>
    </template>
  </section>
</template>
