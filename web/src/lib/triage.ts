import type { Component } from 'vue'
import type { TriageAction } from '~/lib/decision'
import { CircleCheck, EyeOff, Undo2 } from '@lucide/vue'
import { h } from 'vue'
import StateMark from '~/components/marks/StateMark.vue'
import { triageCard } from '~/lib/words/finding'
import { rowMenu } from '~/lib/words/queue'

// The icon of an action that records a judgement is that judgement's own mark.
const markOf = (judgement: string) => () => h(StateMark, { judgement })

/** What the queue draws of each action of triage, in its row menu and in its bulk bar (the two of a suppression are the finding page's alone): its words and its icon. */
export const triageLooks: Record<TriageAction, { label: string, icon: Component }> = {
  true: { label: rowMenu.markTrue, icon: markOf('true') },
  false: { label: rowMenu.markFalse, icon: markOf('false') },
  'not-exploitable': { label: rowMenu.markNotExploitable, icon: markOf('not-exploitable') },
  undecided: { label: rowMenu.setUndecided, icon: markOf('undecided') },
  resolve: { label: rowMenu.resolve, icon: CircleCheck },
  reopen: { label: rowMenu.reopen, icon: Undo2 },
  suppress: { label: triageCard.suppress, icon: EyeOff },
  lift: { label: triageCard.lift, icon: Undo2 },
}
