import type { RouteLocationRaw, Router } from 'vue-router'
import type { TableColumn, TableRow } from './types'
import type { components } from '~/types/api'
import { filterLink } from '~/lib/filters'
import { openColumns } from '~/lib/words/graphs'
import { count } from '~/lib/words/values'

type Group = components['schemas']['OpenGroup']
type Counted = components['schemas']['Counted']

const figures = ['open', 'undecided', 'true', 'notExploitable', 'false', 'unreviewed'] as const

/**
 * The table of the open findings by project or by profile: each count a link to the queue that lists exactly those
 * findings, and text where it is nothing, since that list is empty. A group's name is a link where `groupTo` gives one.
 */
export function openTable(by: 'project' | 'profile', groups: readonly Group[], router: Router, groupTo?: (group: Group) => RouteLocationRaw | undefined): { columns: TableColumn[], rows: TableRow[] } {
  const labels = openColumns(by)
  const cell = (counted: Counted) => ({ text: count(counted.count), to: counted.count > 0 ? filterLink(counted.filter, router) : undefined })
  return {
    columns: [{ key: 'group', label: labels.group }, ...figures.map(key => ({ key, label: labels[key], numeric: true }))],
    rows: groups.map(group => ({
      key: group.key,
      cells: { group: { text: group.label, to: groupTo?.(group) }, ...Object.fromEntries(figures.map(key => [key, cell(group[key])])) },
    })),
  }
}
