import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import FirstSteps from './FirstSteps.vue'
import PathText from './PathText.vue'

const form = '<p data-testid="form">the form</p>'
const project = { repository: 'https://Code.example.com/acme/mobile', defaultBranch: 'main' }

function steps(props: { added: boolean, project?: typeof project }) {
  return mount(FirstSteps, { props, slots: { default: form } })
}

const lines = (wrapper: ReturnType<typeof steps>) => wrapper.findAll('li').map(item => item.find('p:not([data-testid])'))

describe('firstSteps', () => {
  describe('on the first run', () => {
    it('is named by its words, never by a reference to a heading, with the three steps in order and no heading over them', () => {
      const wrapper = steps({ added: false })
      const section = wrapper.find('section')

      expect(section.attributes('aria-label')).toBe('Three steps to a first judgement')
      expect(section.attributes('aria-labelledby')).toBeUndefined()
      expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Add a repository', 'Send a first result', 'Read and judge'])
      expect(wrapper.find('h3').exists()).toBe(false)
      expect(wrapper.find('ol').element.tagName).toBe('OL')
    })

    it('says how a result is sent, with `-f json` as code, and what the dashboard then shows', () => {
      const [, send, read] = lines(steps({ added: false }))

      expect(send!.find('code').text()).toBe('-f json')
      expect(send!.find('code').classes()).toContain('whitespace-nowrap')
      expect(send!.text()).toBe('Run quorum with -f json and upload the file, or add one job to its CI.')
      expect(read!.text()).toBe('The dashboard shows what the panel kept, and what nobody has judged.')
    })

    it('draws the first step\'s form while no project is added, and marks that step as the current one', () => {
      const wrapper = steps({ added: false })
      const items = wrapper.findAll('li')

      expect(items[0]!.find('[data-testid="form"]').exists()).toBe(true)
      expect(items[0]!.find('[data-testid="form"]').element.closest('[hidden]')).toBeNull()
      expect(items.map(item => item.attributes('aria-current'))).toEqual(['step', undefined, undefined])
      expect(wrapper.text()).not.toContain('done')
    })

    it('says the first step done once a project is added, hides the form it keeps, and moves on to the second', () => {
      const wrapper = steps({ added: true })
      const items = wrapper.findAll('li')

      expect(items[0]!.find('[data-testid="form"]').element.closest('[hidden]')).not.toBeNull()
      expect(items.map(item => item.text().includes('done'))).toEqual([true, false, false])
      expect(items[0]!.find('svg').attributes('aria-hidden')).toBe('true')
      expect(items.map(item => item.attributes('aria-current'))).toEqual([undefined, 'step', undefined])
    })
  })

  describe('on the dashboard of a project that no run has reached', () => {
    it('stands under a heading of its own, with the steps one level under it', () => {
      const wrapper = steps({ added: true, project })

      expect(wrapper.find('section').attributes('aria-label')).toBe('Three steps to a first judgement')
      expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Three steps to a first judgement'])
      expect(wrapper.findAll('li h3').map(heading => heading.text())).toEqual(['Add a repository', 'Send a first result', 'Read and judge'])
    })

    it('says the repository and the branch under the step done, what takes the seats under the second, and no form', () => {
      const wrapper = steps({ added: true, project })

      expect(lines(wrapper).map(line => line.text())).toEqual([
        'code.example.com/acme/mobile, on main.',
        'The next run\'s findings take these seats.',
        'The dashboard shows what the panel kept, and what nobody has judged.',
      ])
      expect(wrapper.find('[data-testid="form"]').exists()).toBe(false)
      expect(wrapper.findAll('li').map(item => item.attributes('aria-current'))).toEqual([undefined, 'step', undefined])
      expect(wrapper.findAll('li')[0]!.text()).toContain('done')
    })

    it('breaks the repository after a slash, where a narrow screen needs it, and not inside a word', () => {
      const wrapper = steps({ added: true, project })
      const line = lines(wrapper)[0]!

      expect(line.findAll('wbr')).toHaveLength(2)
      expect(line.text()).toBe('code.example.com/acme/mobile, on main.')
      // As every path of the app is broken.
      expect(wrapper.findComponent(PathText).props('text')).toBe('code.example.com/acme/mobile, on main.')
    })

    it('writes a repository it cannot read as it is, with the characters a person could not see', () => {
      const wrapper = steps({ added: true, project: { repository: `code.example.com/${String.fromCharCode(0x202E)}`, defaultBranch: 'main' } })

      expect(lines(wrapper)[0]!.text()).toBe('code.example.com/<U+202E>, on main.')
      expect(wrapper.find('[data-shown-text]').exists()).toBe(true)
    })
  })

  it('numbers the steps for the eye only', () => {
    const numbers = steps({ added: false }).findAll('li > span:first-child')

    expect(numbers.map(number => number.text())).toEqual(['1', '2', '3'])
    expect(numbers.map(number => number.attributes('aria-hidden'))).toEqual(['true', 'true', 'true'])
  })
})
