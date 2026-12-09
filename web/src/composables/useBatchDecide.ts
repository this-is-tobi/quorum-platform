import type { Draft, Replaced } from '~/lib/decision'
import type { components } from '~/types/api'
import { ref } from 'vue'
import { api } from '~/lib/api'
import { batchInput, undoBatches } from '~/lib/decision'

type FindingRow = components['schemas']['FindingRow']
type DecisionBatch = components['schemas']['DecisionBatch']
type DecisionBatchResult = components['schemas']['DecisionBatchResult']

/**
 * The batch decisions of the queue (Decision 20): one request decides the findings the person selected, each with the decision
 * of the axis it showed and the run it showed, and answers what became of each. `undo` takes a batch back with one batch a
 * group of findings that held the same, each following the decision just made (`undecided` for a finding that had none).
 * A refusal of the platform is thrown, for the page to word; `project` is the queue's own, which a row of a project's queue
 * does not carry.
 */
export function useBatchDecide(project: () => string | undefined = () => undefined) {
  const recording = ref(false)

  async function post(body: DecisionBatch): Promise<DecisionBatchResult> {
    const { data } = await api.POST('/v1/decisions', { body })
    if (data === undefined) {
      throw new Error('the platform answered the batch with nothing')
    }
    return data
  }

  return {
    /** Whether a batch is being recorded. */
    recording,
    async decide(rows: FindingRow[], choice: Draft): Promise<DecisionBatchResult> {
      recording.value = true
      try {
        return await post(batchInput(rows, choice, project()))
      } finally {
        recording.value = false
      }
    },
    async undo(result: DecisionBatchResult, replaced: Map<string, Replaced | undefined>): Promise<DecisionBatchResult[]> {
      recording.value = true
      try {
        const answers: DecisionBatchResult[] = []
        for (const batch of undoBatches(result, replaced)) {
          answers.push(await post(batch))
        }
        return answers
      } finally {
        recording.value = false
      }
    },
  }
}
