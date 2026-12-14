import type { Component } from 'vue'
import type { TriageAction } from '~/lib/decision'
import { CircleAlert, CircleCheck, CircleDashed, CircleSlash, EyeOff, ShieldCheck, Undo2 } from '@lucide/vue'
import { triageCard } from '~/lib/words/finding'
import { rowMenu } from '~/lib/words/queue'

/** What the queue draws of each action of triage, in its row menu and in its bulk bar (the two of a suppression are the finding page's alone): its words, its icon and the colour of its judgement (the design's 3.2). */
export const triageLooks: Record<TriageAction, { label: string, icon: Component, tone: string }> = {
  true: { label: rowMenu.markTrue, icon: CircleAlert, tone: 'text-(--qp-true)' },
  false: { label: rowMenu.markFalse, icon: CircleSlash, tone: 'text-(--qp-false)' },
  'not-exploitable': { label: rowMenu.markNotExploitable, icon: ShieldCheck, tone: 'text-(--qp-not-exploitable)' },
  undecided: { label: rowMenu.setUndecided, icon: CircleDashed, tone: 'text-(--qp-undecided)' },
  resolve: { label: rowMenu.resolve, icon: CircleCheck, tone: '' },
  reopen: { label: rowMenu.reopen, icon: Undo2, tone: '' },
  suppress: { label: triageCard.suppress, icon: EyeOff, tone: '' },
  lift: { label: triageCard.lift, icon: Undo2, tone: '' },
}
