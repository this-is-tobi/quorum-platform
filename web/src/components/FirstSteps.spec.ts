import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import FirstSteps from './FirstSteps.vue'

const form = '<p data-testid="form">the form</p>'

function steps(props: { added: boolean, sent?: boolean, mayAddCi?: boolean }) {
  return mount(FirstSteps, { props: { mayAddCi: true, ...props }, slots: { default: form } })
}

describe('firstSteps', () => {
  it('is a card named by its words, never by a reference to a heading, with the three steps in order', () => {
    const wrapper = steps({ added: false })
    const card = wrapper.find('section')

    expect(card.attributes('aria-label')).toBe('Three steps to a first triage')
    expect(card.attributes('aria-labelledby')).toBeUndefined()
    expect(wrapper.findAll('li h2').map(heading => heading.text())).toEqual(['Add a repository', 'Send a first result', 'Read and triage'])
    expect(wrapper.findAll('li p').map(line => line.text()).filter(text => text !== 'the form')).toEqual([
      'Upload a first result: run quorum with -f json, then drop the file on Upload, or add one step to its CI.',
      'The project\'s dashboard shows what the panel kept, and what nobody has judged.',
    ])
    expect(wrapper.find('ol').element.tagName).toBe('OL')
  })

  it('sets `-f json` as code in the second step\'s line', () => {
    const line = steps({ added: false }).findAll('li')[1]!.find('p')

    expect(line.find('code').text()).toBe('-f json')
    expect(line.text()).toBe('Upload a first result: run quorum with -f json, then drop the file on Upload, or add one step to its CI.')
  })

  it('names the step to its CI only where the person may add it', () => {
    const line = steps({ added: true, mayAddCi: false }).findAll('li')[1]!.find('p')

    expect(line.find('code').text()).toBe('-f json')
    expect(line.text()).toBe('Upload a first result: run quorum with -f json, then drop the file on Upload.')
  })

  it('draws the first step\'s form while no project is added, and marks that step as the current one', () => {
    const wrapper = steps({ added: false })
    const items = wrapper.findAll('li')

    expect(items[0]!.find('[data-testid="form"]').exists()).toBe(true)
    expect(items[0]!.find('[data-testid="form"]').element.closest('[hidden]')).toBeNull()
    expect(items.map(item => item.attributes('aria-current'))).toEqual(['step', undefined, undefined])
    expect(wrapper.text()).not.toContain('Done')
  })

  it('marks the first step Done with a circle-check once a project is added, hides the form it keeps, and moves on to the second', () => {
    const wrapper = steps({ added: true })
    const items = wrapper.findAll('li')

    expect(items[0]!.find('[data-testid="form"]').element.closest('[hidden]')).not.toBeNull()
    expect(items[0]!.text()).toContain('Done')
    expect(items[0]!.find('svg.lucide-circle-check').exists()).toBe(true)
    expect(items[0]!.find('svg').attributes('aria-hidden')).toBe('true')
    expect(items[1]!.text()).not.toContain('Done')
    expect(items.map(item => item.attributes('aria-current'))).toEqual([undefined, 'step', undefined])
  })

  it('marks the second step Done once a run is read, and leaves none the current one but the last', () => {
    const wrapper = steps({ added: true, sent: true })
    const items = wrapper.findAll('li')

    expect(items.map(item => item.text().includes('Done'))).toEqual([true, true, false])
    expect(items.map(item => item.attributes('aria-current'))).toEqual([undefined, undefined, 'step'])
  })

  it('numbers the steps for the eye only', () => {
    const numbers = steps({ added: false }).findAll('li > span:first-child')

    expect(numbers.map(number => number.text())).toEqual(['1', '2', '3'])
    expect(numbers.map(number => number.attributes('aria-hidden'))).toEqual(['true', 'true', 'true'])
  })
})
