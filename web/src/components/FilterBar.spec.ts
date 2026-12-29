import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import FilterBar from './FilterBar.vue'

let mounted: VueWrapper | undefined

// Built in code, since neither can be seen in a file: U+FEFF, which parts no words, and U+0085, which parts them.
const mark = String.fromCharCode(0xFEFF)
const nextLine = String.fromCharCode(0x85)

async function bar(at = '/projects/acme/findings', props: Record<string, unknown> = {}) {
  const page = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects/:project/findings', component: page }, { path: '/findings', component: page }] })
  await router.push(at)
  mounted = mount(FilterBar, { attachTo: document.body, global: { plugins: [router] }, props: { scope: 'project', profiles: ['best-practices', 'security'], projects: [], shown: 12, total: 24, ...props } })
  await flushPromises()
  return { wrapper: mounted, router }
}

// The control a label names, by the `for` of the label that says exactly its name.
function labelled(name: string) {
  const label = [...document.body.querySelectorAll<HTMLLabelElement>('label')].find(candidate => candidate.textContent?.trim() === name)
  return label === undefined ? null : document.getElementById(label.htmlFor)
}
const select = (name: string) => labelled(name) as HTMLSelectElement
const field = (name: string) => labelled(name) as HTMLInputElement
const text = (element: Element | null | undefined) => element?.textContent?.replace(/\s+/g, ' ').trim()

async function choose(control: HTMLSelectElement, value: string) {
  control.value = value
  control.dispatchEvent(new Event('change', { bubbles: true }))
  await flushPromises()
}

async function type(control: HTMLInputElement, value: string) {
  control.value = value
  control.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('filterBar', () => {
  it('draws the filter line, five controls with their labels, the switch, the sort and how many it shows', async () => {
    await bar()

    expect(field('Filter').value).toBe('status:open judgement:undecided')
    expect(select('Status').value).toBe('open')
    expect([...select('Status').options].map(option => option.textContent)).toEqual(['Open', 'Resolved', 'All'])
    expect(select('Judgement').value).toBe('undecided')
    expect([...select('Judgement').options].map(option => option.textContent)).toEqual(['Undecided', 'True', 'False', 'Not exploitable', 'All'])
    expect(select('Profile').value).toBe('all')
    expect([...select('Profile').options].map(option => option.textContent)).toEqual(['All', 'best-practices', 'security'])
    expect(select('Level').value).toBe('all')
    expect([...select('Level').options].map(option => option.textContent)).toEqual(['All', 'High', 'Medium', 'Low', 'Unreviewed'])
    expect(field('Path').placeholder).toBe('contains…')
    expect(document.body.querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('false')
    expect(text(document.body)).toContain('Show discarded findings')
    expect(select('Sort').value).toBe('level')
    expect([...select('Sort').options].map(option => option.textContent)).toEqual(['Level, then latest seen', 'Oldest first', 'Newest first', 'Path'])
    expect(text(document.body)).toContain('12 of 24')
    expect(document.body.querySelector('select[name], select')!.closest('[data-slot="native-select-wrapper"]')).not.toBeNull()
  })

  it('has no Project select in a project, and puts it first across projects, over the projects it was given', async () => {
    await bar()
    expect(labelled('Project')).toBeNull()
    mounted!.unmount()

    await bar('/findings?q=status:open+judgement:undecided+project:beta', { scope: 'org', projects: [{ slug: 'acme', name: 'Acme' }, { slug: 'beta', name: 'Beta' }] })

    const labels = [...document.body.querySelectorAll('label')].map(label => label.textContent?.trim())
    expect(labels.indexOf('Project')).toBe(1)
    expect(labels.indexOf('Filter')).toBe(0)
    expect(select('Project').value).toBe('beta')
    expect([...select('Project').options].map(option => [option.value, option.textContent])).toEqual([['all', 'All'], ['acme', 'Acme'], ['beta', 'Beta']])
  })

  it('offers a project the filter names that the list does not hold, an archived one, so that the select is never blank while it applies', async () => {
    await bar('/findings?q=status:open+judgement:undecided+project:old', { scope: 'org', projects: [{ slug: 'acme', name: 'Acme' }, { slug: 'beta', name: 'Beta' }] })

    expect(select('Project').value).toBe('old')
    expect([...select('Project').options].map(option => [option.value, option.textContent])).toEqual([['all', 'All'], ['acme', 'Acme'], ['beta', 'Beta'], ['old', 'old']])
    mounted!.unmount()

    await bar('/findings?q=project:beta', { scope: 'org', projects: [{ slug: 'acme', name: 'Acme' }, { slug: 'beta', name: 'Beta' }] })

    expect([...select('Project').options].map(option => option.value)).toEqual(['all', 'acme', 'beta'])
  })

  it('does not call the default words in another order a filter: no Clear filters', async () => {
    await bar('/projects/acme/findings?q=judgement:undecided+status:open')

    expect([...document.body.querySelectorAll('button')].some(button => button.textContent?.trim() === 'Clear filters')).toBe(false)
  })

  it('writes a control\'s change into the address\' q, one history entry a change, the other words kept', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:open+judgement:undecided+owner:me')

    await choose(select('Judgement'), 'all')
    expect(router.currentRoute.value.query).toEqual({ q: 'status:open judgement:all owner:me' })
    await choose(select('Status'), 'resolved')
    await choose(select('Profile'), 'security')
    await choose(select('Level'), 'high')
    expect(router.currentRoute.value.query).toEqual({ q: 'status:resolved judgement:all profile:security level:high owner:me' })

    router.back()
    await flushPromises()
    expect(router.currentRoute.value.query.q).toBe('status:resolved judgement:all profile:security owner:me')
  })

  it('leaves the address plain at the default line, and keeps the sort in it', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:open+judgement:all&sort=first-seen')

    await choose(select('Judgement'), 'undecided')

    expect(router.currentRoute.value.query).toEqual({ sort: 'first-seen' })
  })

  it('writes the switch as list:all, and takes it away', async () => {
    const { router } = await bar()
    const toggle = document.body.querySelector<HTMLElement>('[role="switch"]')!

    toggle.click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'status:open judgement:undecided list:all' })

    await bar('/projects/acme/findings?q=status:open+judgement:undecided+list:all')
    expect(document.body.querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true')
  })

  it('writes the path after 300 ms without typing, and not before', async () => {
    const { router } = await bar()

    await type(field('Path'), 'src')
    await type(field('Path'), 'src/api')
    await vi.advanceTimersByTimeAsync(299)
    expect(router.currentRoute.value.query).toEqual({})
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ q: 'status:open judgement:undecided file:src/api' })
  })

  it('takes the white space out of a path, which a word of the line cannot hold', async () => {
    const { router } = await bar()

    await type(field('Path'), `src a${mark}p${nextLine}i`)
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(router.currentRoute.value.query.q).toBe(`status:open judgement:undecided file:srca${mark}pi`)
  })

  it('writes the sort into the address, and leaves the filter as it is', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:all+judgement:all')

    await choose(select('Sort'), 'first-seen')
    expect(router.currentRoute.value.query).toEqual({ q: 'status:all judgement:all', sort: 'first-seen' })
    await choose(select('Sort'), 'level')
    expect(router.currentRoute.value.query).toEqual({ q: 'status:all judgement:all' })
  })

  it('follows the sort and the line of the address', async () => {
    const { router } = await bar('/projects/acme/findings?sort=file')
    expect(select('Sort').value).toBe('file')

    await router.push('/projects/acme/findings?q=status:resolved+judgement:all+level:low')
    await flushPromises()

    expect(field('Filter').value).toBe('status:resolved judgement:all level:low')
    expect(select('Status').value).toBe('resolved')
    expect(select('Level').value).toBe('low')
    expect(select('Sort').value).toBe('level')
  })

  it('applies a typed line in the words the server reads in it', async () => {
    const { router } = await bar()

    await type(field('Filter'), `  judgement:all${nextLine}folder:src/a${mark}b `)
    field('Filter').closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ q: `judgement:all folder:src/a${mark}b` })
  })

  it('applies the line as it was typed with Enter, and nothing before', async () => {
    const { router } = await bar()

    await type(field('Filter'), 'judgement:all colour:red')
    expect(router.currentRoute.value.query).toEqual({})
    field('Filter').closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ q: 'judgement:all colour:red' })
    expect(select('Judgement').value).toBe('all')

    await type(field('Filter'), '  status:open   judgement:undecided ')
    field('Filter').closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({})
  })

  it('shows a link\'s run, new and age filters as chips, each removed by its button', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:open+judgement:undecided+run:16+new:3+age:31-90')

    const chips = [...document.body.querySelectorAll('[data-chip]')]
    expect(chips.map(chip => text(chip))).toEqual(['Run #16', 'New in run #3', '31 to 90 days old'])
    expect([...document.body.querySelectorAll('[data-chip] button')].map(button => button.getAttribute('aria-label'))).toEqual(['Remove the filter Run #16', 'Remove the filter New in run #3', 'Remove the filter 31 to 90 days old'])

    document.body.querySelector<HTMLElement>('[data-chip] button')!.click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'status:open judgement:undecided new:3 age:31-90' })
  })

  it('shows the folder of a count\'s link as a chip, its unseen characters drawn, removed by its button', async () => {
    const { router } = await bar(`/projects/acme/findings?q=${encodeURIComponent('status:open judgement:undecided folder:src/a\u202Eb')}`)

    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['folder src/a<U+202E>b'])
    expect(document.body.querySelector('[data-chip] button')!.getAttribute('aria-label')).toBe('Remove the filter folder src/a<U+202E>b')

    document.body.querySelector<HTMLElement>('[data-chip] button')!.click()
    await flushPromises()

    expect(router.currentRoute.value.query.q).toBeUndefined()
    expect(document.body.querySelectorAll('[data-chip]')).toHaveLength(0)
  })

  it('keeps a folder whose name holds U+FEFF whole, drawn on its chip and written back by a control', async () => {
    const folder = `src/a${mark}b`
    const { router } = await bar(`/projects/acme/findings?q=${encodeURIComponent(`folder:${folder}`)}`)

    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['folder src/a<U+FEFF>b'])
    await choose(select('Judgement'), 'all')

    expect(router.currentRoute.value.query.q).toBe(`status:open judgement:all folder:${folder}`)
  })

  it('words the root\'s folder, which the path field leaves alone', async () => {
    await bar('/projects/acme/findings?q=folder:.')

    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['at the root'])
    expect(field('Path').value).toBe('')
  })

  it('shows the proposals filter of a Needs attention link as a chip, removed by its button', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:all+judgement:all+identity:proposed')

    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['Possible matches'])
    expect(field('Filter').value).toBe('status:all judgement:all identity:proposed')

    document.body.querySelector<HTMLElement>('[data-chip] button')!.click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'status:all judgement:all' })
  })

  it('shows the suppression filter of a link as a chip, removed by its button, and says the suppressed findings are listed with the rest as a chip of its own', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:open+judgement:all+suppression:suppressed')

    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['suppressed'])
    expect(field('Filter').value).toBe('status:open judgement:all suppression:suppressed')
    expect(document.body.querySelector('[data-chip] button')!.getAttribute('aria-label')).toBe('Remove the filter suppressed')

    document.body.querySelector<HTMLElement>('[data-chip] button')!.click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'status:open judgement:all' })

    await router.push('/projects/acme/findings?q=status:open+judgement:undecided+suppression:all')
    await flushPromises()
    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['with suppressed'])
  })

  it('puts the focus on the next chip\'s button when a chip leaves, else the previous one\'s, else the Filter line', async () => {
    await bar('/projects/acme/findings?q=status:open+judgement:undecided+run:16+new:3+age:31-90')
    const buttons = () => [...document.body.querySelectorAll<HTMLElement>('[data-chip] button')]
    const names = () => buttons().map(button => button.getAttribute('aria-label'))

    buttons()[1]!.focus()
    buttons()[1]!.click()
    await flushPromises()
    expect(names()).toEqual(['Remove the filter Run #16', 'Remove the filter 31 to 90 days old'])
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Remove the filter 31 to 90 days old')

    buttons()[1]!.focus()
    buttons()[1]!.click()
    await flushPromises()
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Remove the filter Run #16')

    buttons()[0]!.focus()
    buttons()[0]!.click()
    await flushPromises()
    expect(buttons()).toHaveLength(0)
    expect(document.activeElement).toBe(field('Filter'))
  })

  it('puts the focus on the Filter line when Clear filters leaves', async () => {
    await bar('/projects/acme/findings?q=status:all+judgement:all+run:2')
    const clear = [...document.body.querySelectorAll<HTMLElement>('button')].find(button => button.textContent?.trim() === 'Clear filters')!

    clear.focus()
    clear.click()
    await flushPromises()

    expect([...document.body.querySelectorAll('button')].some(button => button.textContent?.trim() === 'Clear filters')).toBe(false)
    expect(document.activeElement).toBe(field('Filter'))
  })

  it('words an age with no end, and draws no chip for no such filter', async () => {
    await bar('/projects/acme/findings?q=age:7-')
    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['7 days old or more'])
    mounted!.unmount()

    await bar()
    expect(document.body.querySelectorAll('[data-chip]')).toHaveLength(0)
  })

  it('offers Clear filters only when the line differs from the default, and clears them but not the sort', async () => {
    await bar()
    expect([...document.body.querySelectorAll('button')].some(button => button.textContent?.trim() === 'Clear filters')).toBe(false)
    mounted!.unmount()

    const { router } = await bar('/projects/acme/findings?q=status:all+judgement:all+run:2&sort=file')
    const clear = [...document.body.querySelectorAll('button')].find(button => button.textContent?.trim() === 'Clear filters')!
    clear.click()
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ sort: 'file' })
  })

  it('does not call the same filter in another order a change', async () => {
    await bar('/projects/acme/findings?q=judgement:undecided+status:open')

    expect([...document.body.querySelectorAll('button')].some(button => button.textContent?.trim() === 'Clear filters')).toBe(false)
  })

  it('shows the title of a filter the platform refused in an alert, under the line, as text', async () => {
    await bar('/projects/acme/findings?q=colour:red', { problem: `Unknown filter colour${String.fromCharCode(0x202E)}: use status.` })

    const alert = document.body.querySelector('[role="alert"]')!
    expect(alert.getAttribute('data-slot')).toBe('alert')
    expect(text(alert)).toBe('Unknown filter colour<U+202E>: use status.')
    expect(alert.compareDocumentPosition(field('Filter')) & Node.DOCUMENT_POSITION_PRECEDING).toBe(Node.DOCUMENT_POSITION_PRECEDING)
  })

  it('offers the profile of a line even when the project\'s profiles do not hold it', async () => {
    await bar('/projects/acme/findings?q=profile:performance', { profiles: ['security'] })

    expect([...select('Profile').options].map(option => option.value)).toEqual(['all', 'performance', 'security'])
    expect(select('Profile').value).toBe('performance')
  })
})
