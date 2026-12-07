import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { anyPathRouter } from '~/test/router'
import { useMarkLink } from './useMarkLink'

async function inRouter() {
  const router = anyPathRouter()
  await router.push('/')
  let link!: ReturnType<typeof useMarkLink>
  mount({ setup() {
    link = useMarkLink()
    return () => null
  } }, { global: { plugins: [router] } })
  return { router, link }
}

describe('useMarkLink', () => {
  it('writes the address a mark opens, so a middle click or a copy of the link reaches it', async () => {
    const { link } = await inRouter()

    expect(link.hrefOf({ path: '/p/acme/findings', query: { judgement: 'undecided' } })).toBe('/p/acme/findings?judgement=undecided')
    expect(link.hrefOf('/p/acme')).toBe('/p/acme')
    expect(link.hrefOf(undefined)).toBeUndefined()
  })

  it('follows a plain click through the router, and leaves a modified click to the browser', async () => {
    const { router, link } = await inRouter()
    const push = vi.spyOn(router, 'push')

    const plain = new MouseEvent('click', { cancelable: true, button: 0 })
    link.follow(plain, '/p/acme')
    const newTab = new MouseEvent('click', { cancelable: true, button: 0, ctrlKey: true })
    link.follow(newTab, '/p/acme')
    const middle = new MouseEvent('click', { cancelable: true, button: 1 })
    link.follow(middle, '/p/acme')
    link.follow(new MouseEvent('click', { cancelable: true, button: 0 }), undefined)

    expect(plain.defaultPrevented).toBe(true)
    expect(newTab.defaultPrevented).toBe(false)
    expect(middle.defaultPrevented).toBe(false)
    expect(push).toHaveBeenCalledTimes(1)
    expect(push).toHaveBeenCalledWith('/p/acme')
  })
})
