<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import KeptPerRun from '~/components/charts/graphs/KeptPerRun.vue'
import ByProfile from '~/components/dashboard/ByProfile.vue'
import HowJudgingGoes from '~/components/dashboard/HowJudgingGoes.vue'
import LastRun from '~/components/dashboard/LastRun.vue'
import NoRunYet from '~/components/dashboard/NoRunYet.vue'
import WhatWaits from '~/components/dashboard/WhatWaits.vue'
import WhereTheyAre from '~/components/dashboard/WhereTheyAre.vue'
import FirstSteps from '~/components/FirstSteps.vue'
import LabelsCard from '~/components/LabelsCard.vue'
import NeedsAttention from '~/components/NeedsAttention.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Skeleton } from '~/components/ui/skeleton'
import { useAddressProject } from '~/composables/useAddressProject'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useStats } from '~/composables/useStats'
import { lookingForProject, projectUnchecked, unknownProject } from '~/lib/words/dashboard'
import { goToOverview } from '~/lib/words/shell'

/**
 * A project's dashboard: what waits for a person as seats in a half circle, what else needs one, where the findings
 * are, what each run kept, the profiles, the last run, how the judging goes and how far the labels are. Each part
 * loads and fails on its own, and what several of them read is read here, once. While no run has reached the project,
 * the page draws free seats and the ways to send a result, over the steps to a first triage where it is the
 * organization's only project. A project the list does not hold is said once and never replaced by another.
 */
const route = useRoute()
const router = useRouter()
const session = useSession()
const projects = useProjects()
const slug = computed(() => String(route.params.project))

// The project's own answer holds the summary of its dashboard.
const stats = useStats('/v1/projects/{project}', () => ({ project: slug.value }))
const open = useStats('/v1/stats/open', () => ({ by: 'profile' as const, project: slug.value }))
const runs = useStats('/v1/stats/runs', () => ({ project: slug.value }))

// The list may be older than the address: the helper waits for a read of it before it says the project is unknown, and says
// a read that failed is no answer (`unread`).
const address = useAddressProject(slug)
const waiting = computed(() => address.state.value === 'looking')
const unreadList = computed(() => address.state.value === 'unread')
const unknown = computed(() => address.state.value === 'unknown')
const slow = address.slow

const project = computed(() => address.project.value ?? stats.data.value ?? undefined)
const name = computed(() => project.value?.name ?? slug.value)
const summary = computed(() => stats.data.value?.summary)
const week = computed(() => summary.value && { judged: summary.value.judgedLast7Days, medianMs: summary.value.triage.medianDecisionMs })

// An archived project takes no result and no decision.
const archived = computed(() => project.value?.archivedAt !== undefined)
const noRun = computed(() => summary.value !== undefined && summary.value.lastRun === undefined)
const firstSteps = computed(() => projects.list.value?.length === 1 && address.project.value !== undefined && !archived.value)
const mayUpload = computed(() => session.can('runs.upload', slug.value) && !archived.value)
// A CI job's trust is set in the settings, by the role that manages it.
const mayAddCi = computed(() => router.hasRoute('project-settings') && session.can('projects.write', slug.value) && !archived.value)
</script>

<template>
  <section v-if="unknown" class="flex flex-col items-start gap-3">
    <h1 class="qp-title wrap-anywhere">
      <ShownText :text="unknownProject(slug)" />
    </h1>
    <Button as-child variant="outline" size="sm">
      <RouterLink :to="{ name: 'overview' }">
        {{ goToOverview }}
      </RouterLink>
    </Button>
  </section>
  <section v-else-if="unreadList" class="flex flex-col gap-3">
    <h1 class="qp-title wrap-anywhere">
      <ShownText :text="slug" />
    </h1>
    <ProblemNotice :message="projectUnchecked(slug)" @reload="address.check()" />
  </section>
  <section v-else-if="waiting" class="flex flex-col gap-3">
    <h1 class="qp-title wrap-anywhere">
      <ShownText :text="slug" />
    </h1>
    <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
    <p role="status" class="min-h-5 text-sm text-muted-foreground">
      <ShownText v-if="slow" :text="lookingForProject(slug)" />
    </p>
    <Skeleton v-if="slow" class="h-24 w-full" />
  </section>
  <section v-else-if="noRun" class="flex flex-col gap-11">
    <NoRunYet :project="slug" :name="name" :may-upload="mayUpload" :may-add-ci="mayAddCi" />
    <FirstSteps v-if="firstSteps" added :may-add-ci="mayAddCi" />
  </section>
  <section v-else class="flex flex-col gap-11">
    <WhatWaits :project="slug" :name="name" :open="open" :oldest="summary?.oldestUndecided" :may-decide="session.can('decisions.write', slug) && !archived" :may-upload="mayUpload" />
    <NeedsAttention :project="slug" :archived="archived" :stale="summary?.noDecisionAfter14Days" />
    <WhereTheyAre :project="slug" :open="open" />
    <!-- The table of the profiles has seven columns: where there is room, the aside takes it while the table is up. -->
    <div class="grid items-start gap-x-13 gap-y-11 min-[940px]:grid-cols-[minmax(0,1fr)_340px] xl:has-[[data-profile-table]]:grid-cols-[minmax(0,1fr)_490px]">
      <KeptPerRun :project="slug" :runs="runs" />
      <div class="flex min-w-0 flex-col gap-11">
        <ByProfile :open="open" />
        <LastRun :project="slug" :summary="stats" :runs="runs" />
      </div>
    </div>
    <HowJudgingGoes :project="slug" :week="week" />
    <LabelsCard :project="slug" :name="name" :may-label="session.can('decisions.write', slug) && !archived" :may-export="session.can('findings.export', slug)" />
  </section>
</template>
