import type { Component } from 'vue'

/** Loads the reasons of a judgement that needs one, which a finding's form reads when such a judgement is first chosen: their code is no part of the page's. Throws the failure of a chunk that did not load. */
export async function loadReasonFields(): Promise<Component> {
  return (await import('~/components/ReasonFields.vue')).default
}
