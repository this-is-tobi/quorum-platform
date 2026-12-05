import { beforeEach, describe, expect, it } from 'vitest'
import { useQueueOrder } from './useQueueOrder'

beforeEach(() => {
  useQueueOrder().reset()
})

describe('useQueueOrder', () => {
  it('names the findings before and after one, in the order of the queue the person left', () => {
    const queue = useQueueOrder()
    queue.remember('example-project', '', [7, 3, 9])

    expect(queue.neighbour('example-project', '', 3, 1)).toBe(9)
    expect(queue.neighbour('example-project', '', 3, -1)).toBe(7)
    expect(queue.neighbour('example-project', '', 7, -1)).toBeUndefined()
    expect(queue.neighbour('example-project', '', 9, 1)).toBeUndefined()
  })

  it('goes on from a finding the queue no longer holds, as a decided one drops out of the filter, to the first', () => {
    const queue = useQueueOrder()
    queue.remember('example-project', '', [7, 3])

    expect(queue.neighbour('example-project', '', 5, 1)).toBe(7)
    expect(queue.neighbour('example-project', '', 5, -1)).toBeUndefined()
  })

  it('knows the order of the project and the filter it was made for alone', () => {
    const queue = useQueueOrder()
    queue.remember('example-project', 'file:src', [7, 3])

    expect(queue.holds('example-project', 'file:src')).toBe(true)
    expect(queue.holds('example-project', '')).toBe(false)
    expect(queue.holds('other-project', 'file:src')).toBe(false)
    expect(queue.neighbour('other-project', 'file:src', 7, 1)).toBeUndefined()
  })
})
