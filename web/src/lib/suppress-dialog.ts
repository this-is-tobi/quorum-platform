import type { Component } from 'vue'

/** Loads the dialog that suppresses a finding, which a finding's page reads when the first suppression is asked for: its code is no part of the page's. Throws the failure of a chunk that did not load. */
export async function loadSuppressDialog(): Promise<Component> {
  return (await import('~/components/SuppressDialog.vue')).default
}
