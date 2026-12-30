import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useProjects } from '~/composables/useProjects'
import { fakePlatform } from '~/test/platform'
import ProblemNotice from './ProblemNotice.vue'
import ProjectsFailed from './ProjectsFailed.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

let fake: ReturnType<typeof fakePlatform>

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
})

describe('projectsFailed', () => {
  it('says the projects did not load, with the title the platform gave, and how to go on', () => {
    const wrapper = mount(ProjectsFailed, { props: { title: 'Something went wrong on the platform\'s side.' } })

    expect(wrapper.find('[role="alert"]').text()).toBe('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.Reload')
  })

  it('draws a title that holds a hidden character as its label', () => {
    const wrapper = mount(ProjectsFailed, { props: { title: `Went${String.fromCharCode(0x202E)} wrong.` } })

    expect(wrapper.find('p').text()).toBe('Projects did not load: Went<U+202E> wrong. Reload to try again.')
  })

  it('is the shared failed part, in a sheet or inside one as its place says', () => {
    const own = mount(ProjectsFailed, { props: { title: 'No.' } })
    const inside = mount(ProjectsFailed, { props: { title: 'No.', bare: true } })

    expect(own.findComponent(ProblemNotice).get('[role="alert"]').classes()).toContain('qp-sheet')
    expect(inside.findComponent(ProblemNotice).get('[role="alert"]').classes()).not.toContain('qp-sheet')
  })

  it('asks for the list again on Reload', async () => {
    fake.answer('GET /v1/projects', { body: [] })
    const wrapper = mount(ProjectsFailed, { props: { title: 'No.' } })

    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(fake.made('GET /v1/projects')).toHaveLength(1)
    expect(useProjects().list.value).toEqual([])
  })
})
