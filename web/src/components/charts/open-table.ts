import type { Router } from 'vue-router'
import type { TableColumn, TableRow } from './types'
import type { components } from '~/types/api'
import { filterLink } from '~/lib/filters'
import { openColumns } from '~/lib/words/graphs'
import { count } from '~/lib/words/values'

type Group = components['schemas']['OpenGroup']
type Counted = components['schemas']['Counted']

const figures = ['open', 'undecided', 'true', 'notExploitable', 'false', 'unreviewed'] as const

/**
 * The table of the open findings by profile: each count a link to the queue that lists exactly those findings, and
 * text where it is nothing, since that list is empty.
 */
export function openTable(groups: readonly Group[], router: Router): { columns: TableColumn[], rows: TableRow[] } {
  const cell = (counted: Counted) => ({ text: count(counted.count), to: counted.count > 0 ? filterLink(counted.filter, router) : undefined })
  return {
    columns: [{ key: 'group', label: openColumns.group }, ...figures.map(key => ({ key, label: openColumns[key], numeric: true }))],
    rows: groups.map(group => ({
      key: group.key,
      cells: { group: { text: group.label }, ...Object.fromEntries(figures.map(key => [key, cell(group[key])])) },
    })),
  }
}
