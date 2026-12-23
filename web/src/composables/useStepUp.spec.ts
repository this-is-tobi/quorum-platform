import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useSession } from './useSession'
import { asksToConfirm, placeFocusAfterStepUp, useStepUp } from './useStepUp'

const person = (secondsLeft: number, how: 'provider' | 'code' = 'provider'): components['schemas']['Me'] => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: how === 'code' ? 'local' : 'oidc', role: 'admin', permissions: ['members.write'], projects: 0, noAdmin: false, stepUp: { secondsLeft, how } })

function button(id: string) {
  const made = document.createElement('button')
  made.id = id
  document.body.append(made)
  return made
}

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-12-23T08:00:00Z') })
  useSession().reset()
  useStepUp().reset()
})

afterEach(() => {
  vi.useRealTimers()
  document.body.replaceChildren()
  sessionStorage.clear()
})

describe('useStepUp', () => {
  it('does an act at once while the sign-in counts for 30 seconds more, and asks to confirm from then on', () => {
    useSession().me.value = person(600)
    const { before, asking } = useStepUp()
    const act = vi.fn()

    vi.advanceTimersByTime(569_000)
    expect(before('role-1', act)).toBe(true)
    expect(act).toHaveBeenCalledOnce()
    expect(asking.value).toBe(false)

    vi.advanceTimersByTime(1_000)
    expect(before('role-1', act)).toBe(false)

    expect(act).toHaveBeenCalledOnce()
    expect(asking.value).toBe(true)
  })

  it('counts from the last answer that said who is signed in, so that a new sign-in counts at once', () => {
    useSession().me.value = person(0)
    const { before, asking } = useStepUp()
    expect(before('role-1', vi.fn())).toBe(false)
    asking.value = false

    vi.advanceTimersByTime(60_000)
    useSession().me.value = person(600)

    expect(before('role-1', vi.fn())).toBe(true)
    expect(asking.value).toBe(false)
  })

  it('asks when no one is known to be signed in', () => {
    expect(useStepUp().before('role-1', vi.fn())).toBe(false)
  })

  it('asks after the platform refused an act, and before the next whatever it thought was left', () => {
    useSession().me.value = person(600)
    button('save').focus()
    const { ask, asking, before } = useStepUp()

    ask()
    expect(asking.value).toBe(true)
    asking.value = false

    expect(before('save', vi.fn())).toBe(false)
  })

  it('gives the focus back to the control the act was asked from, drawn anew or not', () => {
    const { ask, before, backToControl } = useStepUp()
    button('role-1').focus()
    before('role-1', vi.fn())
    document.body.replaceChildren()
    const anew = button('role-1')

    expect(backToControl()).toBe(true)
    expect(document.activeElement).toBe(anew)

    button('save').focus()
    ask()
    ;(document.activeElement as HTMLElement).blur()
    expect(backToControl()).toBe(true)
    expect(document.activeElement?.id).toBe('save')
  })

  it('says so when the control is gone or has no name, for the dialog to place the focus itself', () => {
    const { ask, before, backToControl } = useStepUp()

    before('role-1', vi.fn())
    expect(backToControl()).toBe(false)
    ask()
    expect(backToControl()).toBe(false)
  })
})

describe('placeFocusAfterStepUp', () => {
  const page = { render: () => null }
  async function router(...addresses: string[]) {
    const made = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:path(.*)*', component: page }] })
    placeFocusAfterStepUp(made)
    for (const address of addresses) {
      await made.push(address)
    }
    await flushPromises()
    return made
  }

  beforeEach(() => {
    vi.useRealTimers()
  })

  it('puts the focus on the control once the page the person came back to draws it', async () => {
    useStepUp().before('role-1', vi.fn())
    useStepUp().leave('/settings/members?q=a')

    await router('/settings/members?q=a')
    expect(document.activeElement).toBe(document.body)
    const control = button('role-1')

    await vi.waitFor(() => expect(document.activeElement).toBe(control))
  })

  it('waits while the person is on another page, such as the one that says the sign-in was refused', async () => {
    const control = button('role-1')
    useStepUp().before('role-1', vi.fn())
    useStepUp().leave('/settings/members')

    const made = await router('/sign-in?failed=step-up-time')
    expect(document.activeElement).toBe(document.body)
    await made.push('/settings/members')
    await flushPromises()

    await vi.waitFor(() => expect(document.activeElement).toBe(control))
  })

  it('waits for the page to open when the way to it was turned away', async () => {
    const control = button('role-1')
    useStepUp().before('role-1', vi.fn())
    useStepUp().leave('/settings/members')
    const made = await router('/')
    const turnBack = made.beforeEach(() => false)
    await made.push('/settings/members')
    await flushPromises()
    expect(document.activeElement).toBe(document.body)

    turnBack()
    await made.push('/settings/members')

    await vi.waitFor(() => expect(document.activeElement).toBe(control))
  })

  it('places it once, and never takes it from a control the person has moved to', async () => {
    const other = button('search')
    useStepUp().before('role-1', vi.fn())
    useStepUp().leave('/settings/members')
    const made = await router('/settings/members')
    other.focus()

    const control = button('role-1')
    await flushPromises()
    expect(document.activeElement).toBe(other)

    other.blur()
    await made.push('/')
    await made.push('/settings/members')
    await flushPromises()
    expect(document.activeElement).not.toBe(control)
  })

  it('leaves the focus alone when nothing was asked, or when what is kept is not its own', async () => {
    const control = button('role-1')
    await router('/settings/members')
    expect(document.activeElement).not.toBe(control)

    for (const kept of ['nonsense', '{}', '{"path":"/settings/members","control":7}', 'null']) {
      sessionStorage.setItem('qp-step-up', kept)
      await router('/settings/members')
      expect(document.activeElement, kept).not.toBe(control)
    }
  })

  it('goes on where the browser keeps nothing', async () => {
    const refuse = () => {
      throw new DOMException('blocked', 'SecurityError')
    }
    const get = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(refuse)
    const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(refuse)
    try {
      expect(() => useStepUp().leave('/settings/members')).not.toThrow()
      await expect(router('/settings/members')).resolves.toBeDefined()
    } finally {
      get.mockRestore()
      set.mockRestore()
    }
  })
})

describe('asksToConfirm', () => {
  it('holds for an address that says step-up=true alone', () => {
    expect(asksToConfirm({ 'step-up': 'true' })).toBe(true)
    for (const query of [{}, { 'step-up': '' }, { 'step-up': 'false' }, { 'step-up': ['true', 'true'] }]) {
      expect(asksToConfirm(query), JSON.stringify(query)).toBe(false)
    }
  })
})
