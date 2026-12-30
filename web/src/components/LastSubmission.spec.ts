import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import LastSubmission from './LastSubmission.vue'

const submission = { before: 'last sent ', run: 'run #7', between: ', ', number: 7, at: '2026-12-10T09:00:00Z' }

function line(props: InstanceType<typeof LastSubmission>['$props']) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects/:project/runs/:run', name: 'run', component: { render: () => null } }] })
  return mount(LastSubmission, { props, global: { plugins: [router] } })
}

describe('lastSubmission', () => {
  it('says the run CI submitted last in the words it is given, the run linked and its time a time', () => {
    const wrapper = line({ project: 'example-project', submission, waiting: false })

    expect(wrapper.text()).toContain('last sent run #7, ')
    expect(wrapper.get('a').attributes('href')).toBe('/projects/example-project/runs/7')
    expect(wrapper.get('a').text()).toBe('run #7')
    expect(wrapper.get('time').attributes('datetime')).toBe('2026-12-10T09:00:00.000Z')
  })

  it('says with a clock that it waits for a first submission, while CI has submitted nothing', () => {
    const wrapper = line({ project: 'example-project', waiting: true })

    expect(wrapper.get('p').text()).toBe('Waiting for a first submission')
    expect(wrapper.find('svg[aria-hidden="true"]').exists()).toBe(true)
  })

  it('draws nothing where there is neither, so that its box holds no empty line', () => {
    const wrapper = line({ project: 'example-project', waiting: false })

    expect(wrapper.find('p').exists()).toBe(false)
    expect(wrapper.text()).toBe('')
  })
})
