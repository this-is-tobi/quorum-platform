import { describe, expect, it } from 'vitest'
import { proofsLine } from './queue'

describe('the queue\'s words', () => {
  it('says that no proof is validated, the line the summary held before the queue', () => {
    expect(proofsLine).toBe('Proof: none validated, no validator runs on this platform yet.')
  })
})
