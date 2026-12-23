import type { Component } from 'vue'

/** Loads the dialog of a project's exports, which a page reads when the first export is asked for: its code is no part of the page's. Throws the failure of a chunk that did not load. */
export async function loadExportDialog(): Promise<Component> {
  return (await import('~/components/ExportDialog.vue')).default
}
