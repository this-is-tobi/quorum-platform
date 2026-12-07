<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { TableRow as Row, Table, TableBody, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useNow } from '~/composables/useNow'
import { filterLink } from '~/lib/filters'
import { aroundTime } from '~/lib/words/dashboard'
import { awaitingFirstRun, lastRunCell, noValue, oldestCell, projectColumns } from '~/lib/words/overview'
import { count, relativeTime } from '~/lib/words/values'

/**
 * The projects as a table (the design's 5.1): each project's last run, its open and undecided findings and the
 * days its oldest undecided finding has waited. The `overview` variant is the overview's card, the projects with
 * the most undecided findings first, by name among equals, cut at `limit`; `list` is the projects page's, which task
 * 10 gives its own columns. A name is the project's dashboard, a count of something the queue the platform wrote for
 * it, and a project no run reached shows a dash where a count would be, since nothing was counted of it.
 */
type Project = components['schemas']['Project']

const props = defineProps<{ projects: Project[], variant: 'overview' | 'list', limit?: number }>()
const router = useRouter()
const now = useNow()

const shown = computed(() => {
  if (props.variant === 'list') {
    return props.projects
  }
  const sorted = props.projects.toSorted((a, b) => (b.counts?.undecided.count ?? 0) - (a.counts?.undecided.count ?? 0) || a.name.localeCompare(b.name))
  return props.limit === undefined ? sorted : sorted.slice(0, props.limit)
})

type Counted = components['schemas']['Counted']

interface Line {
  project: Project
  lastRun: [string, string] | undefined
  open: { text: string, to?: ReturnType<typeof filterLink> }
  undecided: { text: string, to?: ReturnType<typeof filterLink> }
  oldest: string
}

// A count of nothing is no link, the list it would open being empty; no count at all is not zero.
function cell(counted: Counted | undefined, hasRun: boolean) {
  return counted === undefined || !hasRun
    ? { text: noValue }
    : { text: count(counted.count), to: counted.count > 0 ? filterLink(counted.filter, router) : undefined }
}

const lines = computed<Line[]>(() => shown.value.map((project) => {
  const lastRun = project.counts?.lastRun
  const time = lastRun === undefined ? '' : relativeTime(lastRun.receivedAt, now.value)
  return {
    project,
    lastRun: lastRun === undefined ? undefined : aroundTime(lastRunCell(lastRun, time), time),
    open: cell(project.counts?.open, lastRun !== undefined),
    undecided: cell(project.counts?.undecided, lastRun !== undefined),
    oldest: oldestCell(project.counts?.oldestUndecidedDays),
  }
}))
</script>

<template>
  <Table class="qp-stack">
    <TableHeader>
      <Row>
        <TableHead scope="col">
          {{ projectColumns.project }}
        </TableHead>
        <TableHead scope="col">
          {{ projectColumns.lastRun }}
        </TableHead>
        <TableHead scope="col" class="text-right">
          {{ projectColumns.open }}
        </TableHead>
        <TableHead scope="col" class="text-right">
          {{ projectColumns.undecided }}
        </TableHead>
        <TableHead scope="col">
          {{ projectColumns.oldest }}
        </TableHead>
      </Row>
    </TableHeader>
    <TableBody>
      <Row v-for="line in lines" :key="line.project.slug">
        <TableHead scope="row">
          <RouterLink :to="{ name: 'dashboard', params: { project: line.project.slug } }" class="inline-flex min-h-6 items-center wrap-anywhere">
            <ShownText :text="line.project.name" />
          </RouterLink>
        </TableHead>
        <TableCell :data-label="projectColumns.lastRun">
          <span v-if="line.lastRun && line.project.counts?.lastRun">
            <ShownText :text="line.lastRun[0]" /><RelativeTime :at="line.project.counts.lastRun.receivedAt" :now="now" /><ShownText :text="line.lastRun[1]" />
          </span>
          <span v-else class="text-muted-foreground">{{ awaitingFirstRun }}</span>
        </TableCell>
        <TableCell :data-label="projectColumns.open" class="text-right tabular-nums">
          <RouterLink v-if="line.open.to" :to="line.open.to" class="inline-flex min-h-6 min-w-6 items-center justify-end">
            {{ line.open.text }}
          </RouterLink>
          <span v-else :class="line.open.text === noValue && 'text-muted-foreground'">{{ line.open.text }}</span>
        </TableCell>
        <TableCell :data-label="projectColumns.undecided" class="text-right tabular-nums">
          <RouterLink v-if="line.undecided.to" :to="line.undecided.to" class="inline-flex min-h-6 min-w-6 items-center justify-end">
            {{ line.undecided.text }}
          </RouterLink>
          <span v-else :class="line.undecided.text === noValue && 'text-muted-foreground'">{{ line.undecided.text }}</span>
        </TableCell>
        <TableCell :data-label="projectColumns.oldest" :class="line.oldest === noValue && 'text-muted-foreground'">
          {{ line.oldest }}
        </TableCell>
      </Row>
    </TableBody>
  </Table>
</template>
