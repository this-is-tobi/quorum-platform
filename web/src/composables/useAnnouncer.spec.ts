import { beforeEach, describe, expect, it } from 'vitest'
import { useAnnouncer } from './useAnnouncer'

beforeEach(() => {
  useAnnouncer().reset()
})

describe('useAnnouncer', () => {
  it('holds nothing until a sentence is said, then the last one said, wherever it is read', () => {
    expect(useAnnouncer().message.value).toBe('')

    useAnnouncer().say('Theme is now Dark.')
    expect(useAnnouncer().message.value).toBe('Theme is now Dark.')

    useAnnouncer().say('Density is now Compact.')
    expect(useAnnouncer().message.value).toBe('Density is now Compact.')
  })

  it('is emptied on a reset', () => {
    useAnnouncer().say('Theme is now Dark.')

    useAnnouncer().reset()

    expect(useAnnouncer().message.value).toBe('')
  })
})
