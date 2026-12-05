import { shallowRef } from 'vue'

interface Order {
  project: string
  /** The filter line the order was made for, as typed: empty for the default. */
  q: string
  /** The numbers of the findings, in the order of the queue. */
  numbers: number[]
}

// The order of the queue the person left, which `j` and `k` follow on a finding's page: the
// findings of the filter, whatever the decisions made since have done to what it keeps.
const order = shallowRef<Order | null>(null)

/** The order of the findings of the queue a person was in, so that `j` and `k` go on through it from a finding's page. */
export function useQueueOrder() {
  return {
    /** Keeps the numbers of a queue, in its order. */
    remember(project: string, q: string, numbers: number[]) {
      order.value = { project, q, numbers }
    },
    /** Whether the order held is the one of this project and this filter. */
    holds: (project: string, q: string) => order.value?.project === project && order.value.q === q,
    /**
     * The finding `step` places after `current` in the queue, none past either end; from a finding the
     * queue does not hold, the next is the first.
     */
    neighbour(project: string, q: string, current: number, step: 1 | -1): number | undefined {
      if (order.value?.project !== project || order.value.q !== q) {
        return undefined
      }
      const index = order.value.numbers.indexOf(current)
      return index === -1 ? (step === 1 ? order.value.numbers[0] : undefined) : order.value.numbers[index + step]
    },
    /** Forgets the order, for a test. */
    reset() {
      order.value = null
    },
  }
}
