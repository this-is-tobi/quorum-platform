import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, useTemplateRef } from 'vue'
import { stubResizeObserver } from '~/test/resize'
import { useShownLabels } from './useShownLabels'

const weeks = Array.from({ length: 12 }, (_, index) => `Sep ${index + 10}`)

/** The indexes of the labels a plot 1,200 px wide draws, under a reader whose text is as large as `rootSize`. */
async function drawnAt(rootSize: string, textInRem: boolean) {
  document.documentElement.style.fontSize = rootSize
  const observer = stubResizeObserver()
  let shown: ReturnType<typeof useShownLabels> | undefined
  const wrapper = mount(defineComponent({
    setup() {
      const plot = useTemplateRef<HTMLElement>('plot')
      shown = useShownLabels(plot, () => weeks, () => [], textInRem)
      return () => h('div', { ref: 'plot' })
    },
  }))
  await flushPromises()
  expect(observer.observed()).toContain(wrapper.element)
  observer.resize(wrapper.element, 1200)
  await wrapper.vm.$nextTick()
  return shown!.labels.value.flatMap((label, index) => label ? [index] : [])
}

afterEach(() => {
  document.documentElement.style.fontSize = ''
  vi.unstubAllGlobals()
})

describe('useShownLabels', () => {
  it('draws every label that has room at the usual text size', async () => {
    expect(await drawnAt('16px', true)).toHaveLength(12)
  })

  it('draws every second label of an HTML chart when the reader\'s text is twice the size', async () => {
    expect(await drawnAt('32px', true)).toEqual([0, 2, 4, 6, 8, 11])
  })

  it('counts the figures of an svg chart in pixels, whatever the reader\'s text', async () => {
    expect(await drawnAt('32px', false)).toHaveLength(12)
  })
})
