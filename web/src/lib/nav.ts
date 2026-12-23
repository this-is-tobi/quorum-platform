import type { Component } from 'vue'
import { ChartColumn, EyeOff, FolderGit, History, LayoutDashboard, ListChecks, ScrollText, ServerCog, Settings, Upload, Users, UsersRound } from '@lucide/vue'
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
  /** What a person must hold on the project to be shown the item; none for a page every role reads something on. */
  needs?: string
}

/**
 * The sidebar's items, in their order. A later task adds the row of a page when the page exists.
 */
export const navItems: readonly NavItem[] = [
  { name: 'overview', label: pageNames.overview, icon: LayoutDashboard, scope: 'org' },
  { name: 'projects', label: pageNames.projects, icon: FolderGit, scope: 'org' },
  { name: 'findings', label: pageNames.findings, icon: ListChecks, scope: 'org' },
  { name: 'dashboard', label: pageNames.dashboard, icon: ChartColumn, scope: 'project' },
  { name: 'queue', label: pageNames.findings, icon: ListChecks, scope: 'project', count: 'undecided' },
  { name: 'runs', label: pageNames.runs, icon: History, scope: 'project' },
  { name: 'blind-labels', label: pageNames.labels, icon: EyeOff, scope: 'project', needs: 'decisions.write' },
  { name: 'upload', label: pageNames.upload, icon: Upload, scope: 'project' },
  { name: 'project-settings', label: pageNames.settings, icon: Settings, scope: 'project' },
  { name: 'members', label: pageNames.members, icon: Users, scope: 'admin' },
  { name: 'teams', label: pageNames.teams, icon: UsersRound, scope: 'admin' },
  { name: 'platform', label: pageNames.platform, icon: ServerCog, scope: 'admin' },
  { name: 'audit-log', label: pageNames.audit, icon: ScrollText, scope: 'admin' },
]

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
