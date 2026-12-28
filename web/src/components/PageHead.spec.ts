import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import PageHead from './PageHead.vue'

describe('pageHead', () => {
  it('draws the title as the page\'s heading, with no lead and no action beside it', () => {
    const head = mount(PageHead, { props: { title: 'Audit log' } })

    expect(head.find('header h1').text()).toBe('Audit log')
    expect(head.find('h1').classes()).toContain('qp-title')
    expect(head.findAll('header > div')).toHaveLength(1)
  })

  it('draws the lead under the title and the actions beside them', () => {
    const head = mount(PageHead, {
      props: { title: 'Teams' },
      slots: { lead: '<p>People in groups.</p>', actions: '<button type="button">New team</button>' },
    })

    expect(head.find('header p').text()).toBe('People in groups.')
    expect(head.find('header button').text()).toBe('New team')
    expect(head.find('header > div:last-child button').exists()).toBe(true)
    expect(head.find('h1').element.compareDocumentPosition(head.find('p').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('draws a title that holds a hidden character as its labels', () => {
    const head = mount(PageHead, { props: { title: `Te${String.fromCharCode(0x202E)}am` } })

    expect(head.find('h1').text()).toBe('Te<U+202E>am')
  })

  it('gives the focus to the title when it is asked to, which no tab reaches', () => {
    const head = mount(PageHead, { props: { title: 'Teams' }, attachTo: document.body })

    expect(head.find('h1').attributes('tabindex')).toBe('-1')
    head.vm.focus()

    expect(document.activeElement).toBe(head.find('h1').element)
    head.unmount()
  })
})
