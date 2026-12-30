<script setup lang="ts">
import type { components } from '~/types/api'
import { Plus, UsersRound } from '@lucide/vue'
import { computed, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import PageHead from '~/components/PageHead.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import TeamDialog from '~/components/TeamDialog.vue'
import { Button } from '~/components/ui/button'
import { Empty, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'
import { TableRow as Row, Table, TableBody, TableCaption, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { useToast } from '~/composables/useToast'
import { api } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { tableSheet } from '~/lib/sheets'
import { shownText } from '~/lib/shown-text'
import { newTeam, noTeam, teamColumns, teamCreated, teamsAction, teamsLead, teamsLine, teamsTitle, teamsWhat } from '~/lib/words/teams'
import { count } from '~/lib/words/values'

/**
 * The teams of the organization, with how many people each has and on how many projects it gives them a role. An admin makes
 * one in a dialog and goes on to its page, where its people and its projects are added; a role that only reads sees the list.
 */
const router = useRouter()
const session = useSession()
const toasts = useToast()
const { before } = useStepUp()

const load = useLoad(teamsWhat, async () => {
  const { data } = await api.GET('/v1/teams')
  if (data === undefined) {
    throw new Error('the platform answered the teams with nothing')
  }
  return data
}, { role: session.role(), action: teamsAction, can: rolesWith('members.read') })
const teams = computed(() => load.error.value === undefined ? load.data.value : undefined)
const lead = computed(() => teams.value !== undefined && teams.value.length > 0 ? `${teamsLine(teams.value.length)}. ${teamsLead}` : teamsLead)

const newTeamId = 'team-new'
const making = ref(false)
async function made(team: components['schemas']['TeamSummary']) {
  // The toast is the app's and not the page's: it stays while the team's page opens.
  toasts.say(shownText(teamCreated(team.name)))
  await router.push({ name: 'team', params: { team: team.slug } })
}
</script>

<template>
  <section class="flex flex-col gap-6">
    <PageHead :title="teamsTitle">
      <template #lead>
        <p>{{ lead }}</p>
      </template>
      <template #actions>
        <Button v-if="teams !== undefined && session.can('members.write')" :id="newTeamId" type="button" @click="before(newTeamId, () => making = true)">
          <Plus aria-hidden="true" />
          {{ newTeam }}
        </Button>
      </template>
    </PageHead>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="load.words.value" role="status" class="text-muted-foreground text-sm">
      {{ load.words.value }}
    </p>

    <Empty v-else-if="teams?.length === 0">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <UsersRound />
        </EmptyMedia>
        <EmptyTitle>{{ noTeam }}</EmptyTitle>
      </EmptyHeader>
    </Empty>

    <div v-else-if="teams !== undefined" :class="tableSheet">
      <Table class="qp-stack">
        <TableCaption class="sr-only">
          {{ teamsTitle }}
        </TableCaption>
        <TableHeader>
          <Row>
            <TableHead scope="col">
              {{ teamColumns.team }}
            </TableHead>
            <TableHead scope="col" class="text-right">
              {{ teamColumns.people }}
            </TableHead>
            <TableHead scope="col" class="text-right">
              {{ teamColumns.projects }}
            </TableHead>
          </Row>
        </TableHeader>
        <TableBody>
          <Row v-for="team in teams" :key="team.slug" class="h-(--qp-row)">
            <TableHead scope="row" class="py-2 whitespace-normal text-foreground wrap-anywhere">
              <RouterLink :to="{ name: 'team', params: { team: team.slug } }" class="inline-flex min-h-6 items-center font-semibold text-link underline underline-offset-3 wrap-anywhere">
                <ShownText :text="team.name" />
              </RouterLink>
              <ShownText :text="team.slug" class="block font-mono text-[0.8125rem]/5 font-normal text-muted-foreground wrap-anywhere" />
            </TableHead>
            <TableCell :data-label="teamColumns.people" class="text-right tabular-nums">
              {{ count(team.people) }}
            </TableCell>
            <TableCell :data-label="teamColumns.projects" class="text-right tabular-nums">
              {{ count(team.projects) }}
            </TableCell>
          </Row>
        </TableBody>
      </Table>
    </div>

    <TeamDialog v-model:open="making" @saved="made" />
  </section>
</template>
