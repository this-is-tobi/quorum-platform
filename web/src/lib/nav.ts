import type { Component } from 'vue'
import { ChartColumn, History, LayoutDashboard, ListChecks, Upload, Users } from '@lucide/vue'
import { pageNames } from '~/lib/words/shell'

/** One entry of the sidebar: the route it names, its words and icon, and which group it belongs to. */
export interface NavItem {
  /** The route's name. */
  name: string
  label: string
  icon: Component
  /** The organization's group, the current project's, or an admin's. */
  scope: 'org' | 'project' | 'admin'
  /** The figure drawn beside the label: the project's findings that no judgement holds. */
  count?: 'undecided'
}

/**
 * The sidebar's items, in their order. A later task adds the row of a page when the page exists: the
 * overview names the first-run route and the dashboard the summary until their pages replace them, and the
 * upload is the organization's until its page takes a project.
 */
export const navItems: readonly NavItem[] = [
  { name: 'welcome', label: pageNames.overview, icon: LayoutDashboard, scope: 'org' },
  { name: 'summary', label: pageNames.dashboard, icon: ChartColumn, scope: 'project' },
  { name: 'queue', label: pageNames.findings, icon: ListChecks, scope: 'project', count: 'undecided' },
  { name: 'runs', label: pageNames.runs, icon: History, scope: 'project' },
  { name: 'upload', label: pageNames.upload, icon: Upload, scope: 'org' },
  { name: 'admin', label: pageNames.members, icon: Users, scope: 'admin' },
]

// A page that belongs to another's item: a finding is the queue's, a run is the runs'.
const owners: Readonly<Record<string, string>> = { finding: 'queue', run: 'runs' }

/** The item a route belongs to: its own, or the one whose page it opens from. */
export function itemOf(routeName: unknown): string | undefined {
  if (typeof routeName !== 'string') {
    return undefined
  }
  return Object.hasOwn(owners, routeName) ? owners[routeName] : routeName
}
