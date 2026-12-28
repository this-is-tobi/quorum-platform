import type { RouteLocationNormalized } from 'vue-router'
import { pageNames } from '~/lib/words/shell'

/** One page of the bar: the route it names, its words, and which list it belongs to. */
export interface NavItem {
  /** The route's name. */
  name: string
  label: string
  /** A page of the organization, of the project the address is inside, or of an admin. */
  scope: 'org' | 'project' | 'admin'
  /** The figure drawn after the label: the project's findings that no judgement holds. */
  count?: 'undecided'
  /** What a person must hold on the project to be shown the item; none for a page every role reads something on. */
  needs?: string
}

/**
 * The bar's pages, in their order. A later task adds the row of a page when the page exists.
 */
export const navItems: readonly NavItem[] = [
  { name: 'overview', label: pageNames.overview, scope: 'org' },
  { name: 'projects', label: pageNames.projects, scope: 'org' },
  { name: 'findings', label: pageNames.findings, scope: 'org' },
  { name: 'dashboard', label: pageNames.dashboard, scope: 'project' },
  { name: 'queue', label: pageNames.findings, scope: 'project', count: 'undecided' },
  { name: 'runs', label: pageNames.runs, scope: 'project' },
  { name: 'blind-labels', label: pageNames.labels, scope: 'project', needs: 'decisions.write' },
  { name: 'upload', label: pageNames.upload, scope: 'project' },
  { name: 'project-settings', label: pageNames.settings, scope: 'project' },
  { name: 'members', label: pageNames.members, scope: 'admin' },
  { name: 'teams', label: pageNames.teams, scope: 'admin' },
  { name: 'platform', label: pageNames.platform, scope: 'admin' },
  { name: 'audit-log', label: pageNames.audit, scope: 'admin' },
]

/** The bar's pages at a route: the project's inside a project, else the organization's; an admin's pages for an admin alone. */
export function pagesAt(route: RouteLocationNormalized, may: (permission: string) => boolean, admin: boolean): readonly NavItem[] {
  if (typeof route.params.project === 'string') {
    return navItems.filter(item => item.scope === 'project' && (item.needs === undefined || may(item.needs)))
  }
  return navItems.filter(item => item.scope === 'org' || (admin && item.scope === 'admin'))
}

// A page that belongs to another's item: a finding is the queue's, a run is the runs', the upload that has no project yet is the
// upload's, a team is the teams', and a project's members are its settings'.
const owners: Readonly<Record<string, string>> = { finding: 'queue', run: 'runs', 'upload-chooser': 'upload', team: 'teams', 'project-members': 'project-settings' }

/** The item a route belongs to: its own, or the one whose page it opens from. */
export function itemOf(routeName: unknown): string | undefined {
  if (typeof routeName !== 'string') {
    return undefined
  }
  return Object.hasOwn(owners, routeName) ? owners[routeName] : routeName
}
