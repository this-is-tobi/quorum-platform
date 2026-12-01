import type { VueWrapper } from '@vue/test-utils'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import KeysDialog from './KeysDialog.vue'

const mounted: VueWrapper[] = []

function mountDialog(open: boolean) {
  const wrapper = mount(KeysDialog, { props: { open }, attachTo: document.body })
  mounted.push(wrapper)
  return wrapper
}

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('keysDialog', () => {
  it('lists Decision 33\'s whole map while it is open', async () => {
    mountDialog(true)
    await nextTick()

    const panel = document.body.querySelector('[role="dialog"]')
    expect(panel?.textContent).toContain('Keys')
    expect(panel?.querySelectorAll('tbody tr')).toHaveLength(11)
    expect(panel?.textContent).toContain('the map of keys, in a dialog')
  })

  it('draws nothing while it is closed, and asks to close from its button', async () => {
    mountDialog(false)
    await nextTick()
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()

    const opened = mountDialog(true)
    await nextTick()
    const close = Array.from(document.body.querySelectorAll('button')).find(b => b.textContent?.trim() === 'Close')
    close?.click()

    expect(opened.emitted('update:open')).toEqual([[false]])
  })
})
