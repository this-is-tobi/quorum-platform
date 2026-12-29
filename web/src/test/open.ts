import type { components } from '~/types/api'

type OpenGroup = components['schemas']['OpenGroup']

export type GroupCounts = Partial<Record<'undecided' | 'true' | 'notExploitable' | 'false' | 'suppressed' | 'unreviewed', number>>

const words = { undecided: 'judgement:undecided', true: 'judgement:true', notExploitable: 'judgement:not-exploitable', false: 'judgement:false' }

/**
 * A group of open findings as `GET /v1/stats/open` answers one: a count of each kind, each with the queue that lists
 * it, narrowed to the group by `scope` (`profile:security`, `folder:src`; none for a project's total). What is open
 * is the judgements and the suppressed; the unreviewed sit with the judgements.
 */
export function openGroup(key: string, counts: GroupCounts = {}, scope = '', project = 'acme-payments'): OpenGroup {
  const counted = (count: number, q: string) => ({ count, filter: { project, q: `status:open ${q}${scope === '' ? '' : ` ${scope}`}` } })
  const of = (name: keyof GroupCounts) => counts[name] ?? 0
  return {
    key,
    label: key,
    open: counted(of('undecided') + of('true') + of('notExploitable') + of('false') + of('suppressed'), 'judgement:all suppression:all'),
    undecided: counted(of('undecided'), words.undecided),
    true: counted(of('true'), words.true),
    notExploitable: counted(of('notExploitable'), words.notExploitable),
    false: counted(of('false'), words.false),
    suppressed: counted(of('suppressed'), 'judgement:all suppression:suppressed'),
    unreviewed: counted(of('unreviewed'), 'level:unreviewed judgement:all'),
  }
}
