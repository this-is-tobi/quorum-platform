import type { Component } from 'vue'

/** Loads the dialog that asks a person to confirm it is them, which the app reads when an act first needs it: most sessions change nobody's access, and the shell is every page's to wait for. Throws the failure of a chunk that did not load. */
export async function loadStepUpDialog(): Promise<Component> {
  return (await import('~/components/StepUpDialog.vue')).default
}
