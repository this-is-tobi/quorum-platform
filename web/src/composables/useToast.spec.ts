import { beforeEach, describe, expect, it } from 'vitest'
import { useToast } from './useToast'

beforeEach(() => {
  useToast().reset()
})

describe('useToast', () => {
  it('opens the one toast of the app with a text, which a later text replaces', () => {
    const { toast, say } = useToast()
    expect(toast).toEqual({ open: false, text: '' })

    say('Recorded: true. u sets it back to undecided.')
    expect(toast).toEqual({ open: true, text: 'Recorded: true. u sets it back to undecided.' })

    say('Someone else decided this finding since you opened it: the page now shows their decision.')
    expect(useToast().toast).toEqual({ open: true, text: 'Someone else decided this finding since you opened it: the page now shows their decision.' })
  })

  it('forgets the toast, for a test', () => {
    const { toast, say, reset } = useToast()
    say('x')
    reset()
    expect(toast).toEqual({ open: false, text: '' })
  })
})
