import { describe, expect, it } from 'vitest'
import { ref, shallowRef } from 'vue'
import { useCardState } from './useCardState'

function card(empty = false) {
  const data = shallowRef<object | null>(null)
  const error = ref<string>()
  return { data, error, ...useCardState({ data, error }, 'the age of undecided findings', () => empty) }
}

describe('useCardState', () => {
  it('is loading while the card has no figures and no failure', () => {
    expect(card().state.value).toBe('loading')
  })

  it('is ready with figures, and keeps them shown while a read again is under way', () => {
    const shown = card()
    shown.data.value = {}

    expect(shown.state.value).toBe('ready')
    expect(shown.failure.value).toBeUndefined()
  })

  it('is empty with figures that hold nothing to draw', () => {
    const none = card(true)
    none.data.value = {}

    expect(none.state.value).toBe('empty')
  })

  it('is failed once the read was refused, and says why in the card\'s words', () => {
    const refused = card()
    refused.error.value = 'No such project.'

    expect(refused.state.value).toBe('error')
    expect(refused.failure.value).toBe('The age of undecided findings did not load: No such project. Reload to try again.')
  })
})
