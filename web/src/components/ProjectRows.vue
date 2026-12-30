<script setup lang="ts">
import type { Seating } from '~/lib/seats'
import type { components } from '~/types/api'
import { Ellipsis } from '@lucide/vue'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import HalfCircle from '~/components/HalfCircle.vue'
import RunMark from '~/components/marks/RunMark.vue'
import RelativeTime from '~/components/RelativeTime.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { useSession } from '~/composables/useSession'
import { filterLink } from '~/lib/filters'
import { afterSlashes, repositoryLink } from '~/lib/repository'
import { runMark } from '~/lib/run-mark'
import { countsOf, freeSeats, judged, rowRoom, seatsOf } from '~/lib/seats'
import { shownText } from '~/lib/shown-text'
import { noValue } from '~/lib/words/dashboard'
import { actionsFor, archiveAction, archivedBadge, countInProject, lastRunState, noRunYet, nothingToJudge, ofOpen, oldestLine, oneSeatIs, openAction, projectsPageTitle, readWhole, repositoryAt, restoreAction, runName, sendAResult, settingsAction, waitWord } from '~/lib/words/projects'
import { halfCircleLabel, suppressedCount, unreviewedCount } from '~/lib/words/seats'
import { count } from '~/lib/words/values'

/**
 * The projects as rows, in the order given: each one's open findings as a small half circle, its name and repository,
 * how many wait for a person, of how many open, its last run and a menu of what may be done to it (`Open`, `Settings`
 * and, for an admin, `Archive…` or `Restore`, which the page is asked to do). A row opens its project's dashboard by its
 * name's link alone, which is stretched over it; the counts, the repository and the menu stand above that link. A count of
 * something leads to the queue the platform wrote for it. The half circles are drawn from the platform's figures by
 * project, which leave out the archived projects and those with nothing open: none while they are not there. The same
 * figures say under a row's counts what is suppressed, which has no seat, and what is unreviewed, which sits with the
 * judgements.
 */
type Project = components['schemas']['Project']
type Counted = components['schemas']['Counted']
type OpenGroup = components['schemas']['OpenGroup']
type LastRun = components['schemas']['ProjectLastRun']

const props = defineProps<{ projects: Project[], open?: OpenGroup[] }>()
const emit = defineEmits<{ archive: [project: Project], restore: [project: Project] }>()
const router = useRouter()
const mayManage = computed(() => useSession().can('projects.manage'))

// A project with a run and nothing open, or with nothing but suppressed findings, has a room of free seats.
const freeInRow = freeSeats(31, rowRoom)

// The figures of a project by judgement: an archived project has none.
function groupOf(project: Project) {
  return project.archivedAt === undefined ? props.open?.find(candidate => candidate.key === project.slug) : undefined
}

function halfCircleOf(project: Project): { seating: Seating, label: string } | undefined {
  if (project.archivedAt !== undefined || project.counts?.lastRun === undefined || props.open === undefined) {
    return undefined
  }
  const group = groupOf(project)
  // The rows and the figures are read apart: with no figure for a project the list says has findings, nothing is drawn.
  if (group === undefined && project.counts.open.count > 0) {
    return undefined
  }
  const counts = group === undefined ? { undecided: 0, true: 0, 'not-exploitable': 0, false: 0 } : countsOf(group)
  const seating = judged.some(judgement => counts[judgement] > 0) ? seatsOf(counts, rowRoom) : freeInRow
  return { seating, label: halfCircleLabel(group?.open.count ?? 0, counts, group?.suppressed.count ?? 0, group?.unreviewed.count ?? 0) }
}

// A count of nothing is no link: the list it would open is empty.
function linkOf(counted: Counted) {
  return counted.count > 0 ? filterLink(counted.filter, router) : undefined
}

// What a row says under its counts: what is suppressed, then what is unreviewed, each where there is any.
function othersOf(project: Project) {
  const group = groupOf(project)
  if (group === undefined) {
    return []
  }
  return [
    { counted: group.suppressed, words: suppressedCount(group.suppressed.count) },
    { counted: group.unreviewed, words: unreviewedCount(group.unreviewed.count) },
  ].filter(other => other.counted.count > 0).map(({ counted, words }) => ({ words, to: linkOf(counted) }))
}

// What the last run's line says after its time, when it was not read whole.
function afterTime(run: LastRun) {
  const state = lastRunState(run)
  return state === undefined ? '' : `, ${state}`
}

const rows = computed(() => props.projects.map((project) => {
  const { counts } = project
  const link = repositoryLink(project.repository)
  const picture = halfCircleOf(project)
  return {
    project,
    picture,
    repository: link === undefined ? undefined : { href: link.href, parts: afterSlashes(repositoryAt(link.host, link.path)) },
    counts: counts?.lastRun === undefined
      ? undefined
      : {
          undecided: counts.undecided,
          undecidedTo: linkOf(counts.undecided),
          open: counts.open,
          openTo: linkOf(counts.open),
          per: picture !== undefined && picture.seating.per > 1 ? picture.seating.per : undefined,
          oldest: counts.oldestUndecidedDays,
          others: othersOf(project),
        },
    run: counts?.lastRun && { ...counts.lastRun, mark: runMark(counts.lastRun), after: afterTime(counts.lastRun) },
  }
}))

// A count, a repository and the menu stand above the name's link, which covers the row.
const above = 'relative z-10'
const countLink = `${above} inline-block min-h-6 text-inherit hover:underline`
// An entry of the menu that is a link reads as its other entries do.
const menuLink = 'text-foreground hover:no-underline'
</script>

<template>
  <ul :aria-label="projectsPageTitle" class="divide-y">
    <li
      v-for="row in rows"
      :key="row.project.slug"
      class="group relative grid grid-cols-[4.625rem_minmax(0,1fr)_2.125rem] items-center gap-x-4 gap-y-1.5 px-4.5 py-4 first:rounded-t-xl last:rounded-b-xl hover:bg-muted cramped:grid-cols-[minmax(0,1fr)_2.125rem] cramped:gap-x-2 cramped:px-2 min-[58.75rem]:grid-cols-[7rem_minmax(0,1fr)_11.25rem_13.5rem_2.125rem] min-[58.75rem]:gap-x-7 min-[58.75rem]:px-6.5 min-[58.75rem]:py-4.5"
    >
      <div class="col-start-1 row-start-1 self-start pt-1 cramped:row-auto min-[58.75rem]:self-center min-[58.75rem]:pt-0">
        <HalfCircle v-if="row.picture" :seating="row.picture.seating" :label="row.picture.label" />
      </div>

      <!-- At the narrowest widths the name takes the menu's column too, so that an address breaks at its slashes and not inside a word. -->
      <div class="col-start-2 row-start-1 min-w-0 max-[22.5rem]:col-end-4 cramped:col-start-1 cramped:col-end-2">
        <div class="flex flex-wrap items-center gap-x-2 max-[22.5rem]:min-h-8 max-[22.5rem]:pr-10 cramped:pr-0">
          <h2 class="qp-heading text-[1.1875rem] wrap-anywhere">
            <RouterLink :to="{ name: 'dashboard', params: { project: row.project.slug } }" class="text-foreground after:absolute after:inset-0 after:rounded-[inherit] group-hover:underline">
              <ShownText :text="row.project.name" />
            </RouterLink>
          </h2>
          <span v-if="row.project.archivedAt" data-archived class="bg-muted text-muted-foreground rounded-full border px-2 py-0.5 text-xs/4">{{ archivedBadge }}</span>
        </div>
        <p v-if="row.project.slug !== row.project.name" data-slug class="text-muted-foreground font-mono text-xs/4 wrap-anywhere">
          <ShownText :text="row.project.slug" />
        </p>
        <p class="text-muted-foreground wrap-anywhere">
          <a v-if="row.repository" :href="row.repository.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="text-muted-foreground hover:text-link inline-block min-h-6 leading-6 hover:underline" :class="above"><template v-for="(part, index) in row.repository.parts" :key="index"><ShownText :text="part" /><wbr v-if="index < row.repository.parts.length - 1"></template></a>
          <ShownText v-else :text="row.project.repository" />
        </p>
      </div>

      <div data-waits class="col-span-2 col-start-2 min-w-0 cramped:col-start-1 min-[58.75rem]:col-span-1 min-[58.75rem]:col-start-3 min-[58.75rem]:row-start-1">
        <template v-if="row.counts">
          <p class="mr-1.5 inline font-semibold tabular-nums min-[58.75rem]:mr-0 min-[58.75rem]:block">
            <component
              :is="row.counts.undecidedTo ? RouterLink : 'span'"
              v-bind="row.counts.undecidedTo ? { 'to': row.counts.undecidedTo, 'aria-label': countInProject(`${count(row.counts.undecided.count)} ${waitWord(row.counts.undecided.count)}`, row.project.name), 'class': countLink } : {}"
            >
              <strong class="text-[1.375rem] leading-tight font-[660] [font-stretch:112%] min-[58.75rem]:text-[1.6875rem]">{{ count(row.counts.undecided.count) }}</strong> {{ waitWord(row.counts.undecided.count) }}
            </component>
          </p>
          <p class="text-muted-foreground inline tabular-nums min-[58.75rem]:block">
            <component
              :is="row.counts.openTo ? RouterLink : 'span'"
              v-bind="row.counts.openTo ? { 'to': row.counts.openTo, 'aria-label': countInProject(ofOpen(row.counts.open.count), row.project.name), 'class': countLink } : {}"
            >
              {{ ofOpen(row.counts.open.count) }}
            </component>
          </p>
          <p v-if="row.counts.others.length > 0" data-others class="text-muted-foreground tabular-nums">
            <template v-for="(other, at) in row.counts.others" :key="other.words">
              {{ at > 0 ? ', ' : '' }}<component
                :is="other.to ? RouterLink : 'span'"
                v-bind="other.to ? { 'to': other.to, 'aria-label': countInProject(other.words, row.project.name), 'class': countLink } : {}"
              >
                {{ other.words }}
              </component>
            </template>
          </p>
          <p v-if="row.counts.per" class="text-muted-foreground">
            {{ oneSeatIs(row.counts.per) }}
          </p>
          <p v-if="row.counts.oldest !== undefined" class="text-muted-foreground">
            {{ oldestLine(row.counts.oldest) }}
          </p>
        </template>
        <p v-else class="text-muted-foreground">
          {{ row.project.counts ? nothingToJudge : noValue }}
        </p>
      </div>

      <div data-last-run class="col-span-2 col-start-2 flex min-w-0 items-start gap-2.5 cramped:col-start-1 min-[58.75rem]:col-span-1 min-[58.75rem]:col-start-4 min-[58.75rem]:row-start-1">
        <template v-if="row.project.counts">
          <RunMark v-if="row.run" :state="row.run.mark" class="mt-0.5" />
          <svg v-else class="qp-glyph text-muted-foreground mt-0.5 size-4.5 shrink-0 forced-colors:text-[CanvasText]" viewBox="0 0 18 18" aria-hidden="true">
            <path d="M3 9h12" fill="none" stroke="currentColor" stroke-width="2.8" />
          </svg>
          <div class="min-w-0">
            <p class="font-semibold">
              {{ row.run ? runName(row.run.number) : noRunYet }}
            </p>
            <p class="text-muted-foreground text-sm wrap-anywhere">
              <template v-if="row.project.archivedAt">
                {{ archivedBadge }} <RelativeTime :at="row.project.archivedAt" />{{ row.run?.after }}
              </template>
              <template v-else-if="row.run">
                <RelativeTime :at="row.run.receivedAt" />{{ row.run.after }}
              </template>
              <template v-else>
                {{ sendAResult }}
              </template><span v-if="row.run?.mark === 'whole'" class="sr-only">, {{ readWhole }}</span>
            </p>
          </div>
        </template>
      </div>

      <div class="col-start-3 row-start-1 self-start justify-self-end cramped:col-start-2 min-[58.75rem]:col-start-5 min-[58.75rem]:self-center" :class="above">
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button type="button" variant="ghost" size="icon-sm" :aria-label="shownText(actionsFor(row.project.name))" :data-actions-of="row.project.slug">
              <Ellipsis aria-hidden="true" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem as-child>
              <RouterLink :to="{ name: 'dashboard', params: { project: row.project.slug } }" :class="menuLink">
                {{ openAction }}
              </RouterLink>
            </DropdownMenuItem>
            <DropdownMenuItem as-child>
              <RouterLink :to="{ name: 'project-settings', params: { project: row.project.slug } }" :class="menuLink">
                {{ settingsAction }}
              </RouterLink>
            </DropdownMenuItem>
            <template v-if="mayManage">
              <DropdownMenuSeparator />
              <DropdownMenuItem v-if="row.project.archivedAt" @select="emit('restore', row.project)">
                {{ restoreAction }}
              </DropdownMenuItem>
              <DropdownMenuItem v-else variant="destructive" @select="emit('archive', row.project)">
                {{ archiveAction }}
              </DropdownMenuItem>
            </template>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </li>
  </ul>
</template>
