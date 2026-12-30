import { describe, expect, it } from 'vitest'
import { runMark } from './run-mark'

describe('runMark', () => {
  it.each([
    ['read with no gap', { status: 'read', gaps: 0 }, 'whole'],
    ['read, with no count of gaps', { status: 'read' }, 'whole'],
    ['read with gaps', { status: 'read', gaps: 3 }, 'gaps'],
    ['stored and not read', { status: 'stored-unread' }, 'unread'],
    ['refused when it was read', { status: 'refused' }, 'refused'],
  ] as const)('marks a run %s', (_, run, mark) => {
    expect(runMark(run)).toBe(mark)
  })
})
