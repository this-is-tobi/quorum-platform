import type { Component } from 'vue'

/** The two dialogs that ask for a reason, which a page that holds a queue loads when the first is asked for. */
export interface ReasonDialogs {
  whyFalse: Component
  whyNotExploitable: Component
}

/** Loads both dialogs, which share most of their code; throws the failure of a chunk that did not load. */
export async function loadReasonDialogs(): Promise<ReasonDialogs> {
  const [whyFalse, whyNotExploitable] = await Promise.all([import('~/components/WhyFalseDialog.vue'), import('~/components/WhyNotExploitableDialog.vue')])
  return { whyFalse: whyFalse.default, whyNotExploitable: whyNotExploitable.default }
}
