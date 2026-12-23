<script setup lang="ts">
import type { components } from '~/types/api'
import { Ellipsis } from '@lucide/vue'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { TableRow as Row, Table, TableBody, TableCell, TableHead, TableHeader } from '~/components/ui/table'
import { useNow } from '~/composables/useNow'
import { useSession } from '~/composables/useSession'
import { filterLink } from '~/lib/filters'
import { repositoryLink } from '~/lib/repository'
import { shownText } from '~/lib/shown-text'
import { aroundTime } from '~/lib/words/dashboard'
import { awaitingFirstRun, lastRunCell, noValue, oldestCell, projectColumns } from '~/lib/words/overview'
import { actionsFor, archiveAction, archivedBadge, listColumns, openAction, repositoryAt, restoreAction, settingsAction } from '~/lib/words/projects'
import { count, relativeTime } from '~/lib/words/values'

/**
 * The projects as a table (the design's 5.1): each project's last run, its open and undecided findings and the
 * days its oldest undecided finding has waited. The `overview` variant is the overview's card, the projects with
 * the most undecided findings first, by name among equals, cut at `limit`; `list` is the projects page's: the projects as
 * given, each with its slug under its name, its repository as a link, and a menu of what may be done to it (`Open`,
 * `Settings` and, for an admin, `Archive…` or `Restore`, which the page is asked to do). A name is the project's
 * dashboard, a count of something the queue the platform wrote for it, and a project no run reached shows a dash where
 * a count would be, since nothing was counted of it.
 */
type Project = components['schemas']['Project']

const props = defineProps<{ projects: Project[], variant: 'overview' | 'list', limit?: number }>()
const emit = defineEmits<{ archive: [project: Project], restore: [project: Project] }>()
const router = useRouter()
const now = useNow()
const mayWrite = computed(() => useSession().can('projects.manage'))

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
  repository: { href: string, parts: string[] } | undefined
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

// A repository's address breaks after a slash, or at a hyphen as a last resort, and never inside a word.
const afterSlashes = (address: string) => address.split(/(?<=\/)/)

// A project's name and its counts are the text's own colour, as the mockup draws them; they are links all the same.
const quiet = computed(() => props.variant === 'list' ? 'text-foreground hover:text-link' : '')
const heading = 'text-muted-foreground text-xs/4 font-medium tracking-[0.04em] uppercase'

const lines = computed<Line[]>(() => shown.value.map((project) => {
  const lastRun = project.counts?.lastRun
  const time = lastRun === undefined ? '' : relativeTime(lastRun.receivedAt, now.value)
  const link = repositoryLink(project.repository)
  return {
    project,
    repository: link === undefined ? undefined : { href: link.href, parts: afterSlashes(repositoryAt(link.host, link.path)) },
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
        <TableHead scope="col" :class="heading">
          {{ projectColumns.project }}
        </TableHead>
        <TableHead v-if="variant === 'list'" scope="col" :class="heading">
          {{ listColumns.repository }}
        </TableHead>
        <TableHead scope="col" :class="heading">
          {{ projectColumns.lastRun }}
        </TableHead>
        <TableHead scope="col" class="text-right" :class="heading">
          {{ projectColumns.open }}
        </TableHead>
        <TableHead scope="col" class="text-right" :class="heading">
          {{ projectColumns.undecided }}
        </TableHead>
        <TableHead v-if="variant === 'overview'" scope="col" :class="heading">
          {{ projectColumns.oldest }}
        </TableHead>
        <TableHead v-else scope="col" :class="heading">
          <span class="sr-only">{{ listColumns.actions }}</span>
        </TableHead>
      </Row>
    </TableHeader>
    <TableBody>
      <Row v-for="line in lines" :key="line.project.slug">
        <TableHead scope="row">
          <RouterLink :to="{ name: 'dashboard', params: { project: line.project.slug } }" class="inline-flex min-h-6 items-center wrap-anywhere" :class="quiet">
            <ShownText :text="line.project.name" />
          </RouterLink>
          <template v-if="variant === 'list'">
            <span v-if="line.project.archivedAt" class="bg-muted text-muted-foreground ml-2 rounded-full px-2 py-0.5 text-xs/4 font-normal">{{ archivedBadge }}</span>
            <ShownText :text="line.project.slug" class="text-muted-foreground block font-mono text-xs/4 font-normal wrap-anywhere" />
          </template>
        </TableHead>
        <TableCell v-if="variant === 'list'" :data-label="listColumns.repository" class="wrap-anywhere">
          <a v-if="line.repository" :href="line.repository.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="inline-block min-h-6 leading-6"><template v-for="(part, index) in line.repository.parts" :key="index"><ShownText :text="part" /><wbr v-if="index < line.repository.parts.length - 1"></template></a>
          <ShownText v-else :text="line.project.repository" />
        </TableCell>
        <TableCell :data-label="projectColumns.lastRun">
          <span v-if="line.lastRun && line.project.counts?.lastRun">
            <ShownText :text="line.lastRun[0]" /><RelativeTime :at="line.project.counts.lastRun.receivedAt" :now="now" /><ShownText :text="line.lastRun[1]" />
          </span>
          <span v-else class="text-muted-foreground">{{ awaitingFirstRun }}</span>
        </TableCell>
        <TableCell :data-label="projectColumns.open" class="text-right tabular-nums">
          <RouterLink v-if="line.open.to" :to="line.open.to" class="inline-flex min-h-6 min-w-6 items-center justify-end" :class="quiet">
            {{ line.open.text }}
          </RouterLink>
          <span v-else :class="line.open.text === noValue && 'text-muted-foreground'">{{ line.open.text }}</span>
        </TableCell>
        <TableCell :data-label="projectColumns.undecided" class="text-right tabular-nums">
          <RouterLink v-if="line.undecided.to" :to="line.undecided.to" class="inline-flex min-h-6 min-w-6 items-center justify-end" :class="quiet">
            {{ line.undecided.text }}
          </RouterLink>
          <span v-else :class="line.undecided.text === noValue && 'text-muted-foreground'">{{ line.undecided.text }}</span>
        </TableCell>
        <TableCell v-if="variant === 'overview'" :data-label="projectColumns.oldest" :class="line.oldest === noValue && 'text-muted-foreground'">
          {{ line.oldest }}
        </TableCell>
        <TableCell v-else class="text-right">
          <DropdownMenu>
            <DropdownMenuTrigger as-child>
              <Button type="button" variant="ghost" size="icon-sm" :aria-label="shownText(actionsFor(line.project.name))" :data-actions-of="line.project.slug">
                <Ellipsis aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem as-child>
                <RouterLink :to="{ name: 'dashboard', params: { project: line.project.slug } }">
                  {{ openAction }}
                </RouterLink>
              </DropdownMenuItem>
              <DropdownMenuItem as-child>
                <RouterLink :to="{ name: 'project-settings', params: { project: line.project.slug } }">
                  {{ settingsAction }}
                </RouterLink>
              </DropdownMenuItem>
              <template v-if="mayWrite">
                <DropdownMenuSeparator />
                <DropdownMenuItem v-if="line.project.archivedAt" @select="emit('restore', line.project)">
                  {{ restoreAction }}
                </DropdownMenuItem>
                <DropdownMenuItem v-else variant="destructive" @select="emit('archive', line.project)">
                  {{ archiveAction }}
                </DropdownMenuItem>
              </template>
            </DropdownMenuContent>
          </DropdownMenu>
        </TableCell>
      </Row>
    </TableBody>
  </Table>
</template>
