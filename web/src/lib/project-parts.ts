import type { Component } from 'vue'

// What the projects page reads when it first needs it: few visits draw any of the three, and their code is no part of
// the page's. Each throws the failure of a chunk that did not load.

/** Loads the first run, which the page draws while the organization has no project. */
export async function loadFirstRun(): Promise<Component> {
  return (await import('~/components/FirstRun.vue')).default
}

/** Loads the dialog that adds a project. */
export async function loadAddProjectDialog(): Promise<Component> {
  return (await import('~/components/AddProjectDialog.vue')).default
}

/** Loads the dialog that asks before a project is archived. */
export async function loadArchiveDialog(): Promise<Component> {
  return (await import('~/components/ArchiveDialog.vue')).default
}
