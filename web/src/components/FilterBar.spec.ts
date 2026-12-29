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
const button = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('button')].find(candidate => candidate.textContent?.trim() === name)
const more = () => button('More filters')!
// What `More filters` opens, which stays in the page while it is closed.
const panel = () => document.getElementById(more().getAttribute('aria-controls')!)!
const open = () => more().getAttribute('aria-expanded') === 'true' && panel().style.display !== 'none'
const discarded = () => field('Show discarded findings') as unknown as HTMLButtonElement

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
  it('reads as a sentence whose choices each have a name, with how many it shows of how many', async () => {
    await bar()

    expect(select('Judgement').value).toBe('undecided')
    expect([...select('Judgement').options].map(option => option.textContent!.trim())).toEqual(['undecided', 'true', 'not exploitable', 'false', 'every judgement'])
    expect(select('Profile').value).toBe('all')
    expect([...select('Profile').options].map(option => option.textContent!.trim())).toEqual(['any profile', 'best-practices', 'security'])
    expect(select('Confidence').value).toBe('all')
    expect([...select('Confidence').options].map(option => option.textContent!.trim())).toEqual(['any confidence', 'high confidence', 'medium confidence', 'low confidence', 'unreviewed'])
    expect(select('Order').value).toBe('file')
    expect([...select('Order').options].map(option => option.textContent!.trim())).toEqual(['file', 'confidence', 'oldest first', 'newest first'])
    expect(text(select('Judgement').closest('[data-sentence]'))).toMatch(/^Show .*from .*at .*by /)
    expect(text(document.body)).toContain('12 of 24')
  })

  it('says how many the chosen judgement shows when the page holds that count, and the word alone for the others', async () => {
    await bar('/projects/acme/findings', { selectedCount: 12 })

    expect([...select('Judgement').options].map(option => option.textContent!.trim())).toEqual(['undecided, 12', 'true', 'not exploitable', 'false', 'every judgement'])
  })

  it('has no Project choice in a project, and puts it before the order across projects, over the projects it was given', async () => {
    await bar()
    expect(labelled('Project')).toBeNull()
    mounted!.unmount()

    await bar('/findings?q=status:open+judgement:undecided+project:beta', { scope: 'org', projects: [{ slug: 'acme', name: 'Acme' }, { slug: 'beta', name: 'Beta' }] })

    const names = [...document.body.querySelectorAll('[data-sentence] label')].map(label => text(label))
    expect(names).toEqual(['Judgement', 'Profile', 'Confidence', 'Project', 'Order'])
    expect(text(select('Judgement').closest('[data-sentence]'))).toMatch(/at .*in .*by /)
    expect(select('Project').value).toBe('beta')
    expect([...select('Project').options].map(option => [option.value, option.textContent!.trim()])).toEqual([['all', 'every project'], ['acme', 'Acme'], ['beta', 'Beta']])
  })

  it('keeps the status, the path, the discarded findings and the typed line behind More filters, closed until asked', async () => {
    await bar()
    expect(more().getAttribute('aria-expanded')).toBe('false')
    expect(panel().style.display).toBe('none')

    more().click()
    await flushPromises()

    expect(open()).toBe(true)
    expect(panel().contains(select('Status'))).toBe(true)
    expect([...select('Status').options].map(option => option.textContent!.trim())).toEqual(['open', 'resolved', 'open and resolved'])
    expect(select('Status').value).toBe('open')
    expect(field('Part of the path').placeholder).toBe('contains…')
    expect(panel().contains(field('Part of the path'))).toBe(true)
    expect(discarded().getAttribute('role')).toBe('checkbox')
    expect(discarded().getAttribute('aria-checked')).toBe('false')
    expect(field('The filter, typed').value).toBe('status:open judgement:undecided')
    expect(panel().contains(field('The filter, typed'))).toBe(true)

    more().click()
    await flushPromises()
    expect(open()).toBe(false)
  })

  it.each([
    ['a status', 'status:resolved'],
    ['a part of the path', 'file:src'],
    ['the discarded findings', 'list:all'],
    ['a word of its own', 'owner:me'],
  ])('is open when the address sets %s, which only it shows', async (_, word) => {
    await bar(`/projects/acme/findings?q=${encodeURIComponent(word)}`)

    expect(open()).toBe(true)
  })

  it('stays closed for what the sentence or a chip already shows, and opens when the address comes to set more', async () => {
    const { router } = await bar('/projects/acme/findings?q=judgement:true+level:high+profile:security+run:2&sort=level')
    expect(open()).toBe(false)

    await router.push('/projects/acme/findings?q=status:all')
    await flushPromises()

    expect(open()).toBe(true)
  })

  it('offers a project the filter names that the list does not hold, an archived one, so that the select is never blank while it applies', async () => {
    await bar('/findings?q=status:open+judgement:undecided+project:old', { scope: 'org', projects: [{ slug: 'acme', name: 'Acme' }, { slug: 'beta', name: 'Beta' }] })

    expect(select('Project').value).toBe('old')
    expect([...select('Project').options].map(option => [option.value, option.textContent!.trim()])).toEqual([['all', 'every project'], ['acme', 'Acme'], ['beta', 'Beta'], ['old', 'old']])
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
    await choose(select('Confidence'), 'high')
    expect(router.currentRoute.value.query).toEqual({ q: 'status:resolved judgement:all profile:security level:high owner:me' })

    router.back()
    await flushPromises()
    expect(router.currentRoute.value.query.q).toBe('status:resolved judgement:all profile:security owner:me')
  })

  it('takes a line of white space the server parts words with for the default one, and keeps U+FEFF as a word', async () => {
    await bar(`/projects/acme/findings?q=${encodeURIComponent(`${nextLine} `)}`)
    expect(field('The filter, typed').value).toBe('status:open judgement:undecided')
    mounted!.unmount()

    await bar(`/projects/acme/findings?q=${encodeURIComponent(mark)}`)
    expect(field('The filter, typed').value).toBe(mark)
  })

  it('leaves the address plain at the default line, and keeps the sort in it', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:open+judgement:all&sort=first-seen')

    await choose(select('Judgement'), 'undecided')

    expect(router.currentRoute.value.query).toEqual({ sort: 'first-seen' })
  })

  it('writes the checkbox of the discarded findings as list:all, and takes it away', async () => {
    const { router } = await bar()

    discarded().click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'status:open judgement:undecided list:all' })
    expect(discarded().getAttribute('aria-checked')).toBe('true')

    discarded().click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({})
  })

  it('writes the path after 300 ms without typing, and not before', async () => {
    const { router } = await bar()

    await type(field('Part of the path'), 'src')
    await type(field('Part of the path'), 'src/api')
    await vi.advanceTimersByTimeAsync(299)
    expect(router.currentRoute.value.query).toEqual({})
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ q: 'status:open judgement:undecided file:src/api' })
  })

  it('takes the white space out of a path, which a word of the line cannot hold', async () => {
    const { router } = await bar()

    await type(field('Part of the path'), `src a${mark}p${nextLine}i`)
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(router.currentRoute.value.query.q).toBe(`status:open judgement:undecided file:srca${mark}pi`)
  })

  it('writes the order into the address, by file being the plain one, and leaves the filter as it is', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:all+judgement:all')

    await choose(select('Order'), 'level')
    expect(router.currentRoute.value.query).toEqual({ q: 'status:all judgement:all', sort: 'level' })
    await choose(select('Order'), 'file')
    expect(router.currentRoute.value.query).toEqual({ q: 'status:all judgement:all' })
  })

  it('follows the order and the line of the address', async () => {
    const { router } = await bar('/projects/acme/findings?sort=level')
    expect(select('Order').value).toBe('level')

    await router.push('/projects/acme/findings?q=status:resolved+judgement:all+level:low')
    await flushPromises()

    expect(field('The filter, typed').value).toBe('status:resolved judgement:all level:low')
    expect(select('Status').value).toBe('resolved')
    expect(select('Confidence').value).toBe('low')
    expect(select('Order').value).toBe('file')
  })

  it('applies a typed line in the words the server reads in it', async () => {
    const { router } = await bar()

    await type(field('The filter, typed'), `  judgement:all${nextLine}folder:src/a${mark}b `)
    field('The filter, typed').closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ q: `judgement:all folder:src/a${mark}b` })
  })

  it('applies the line as it was typed with Enter, and nothing before', async () => {
    const { router } = await bar()

    await type(field('The filter, typed'), 'judgement:all colour:red')
    expect(router.currentRoute.value.query).toEqual({})
    field('The filter, typed').closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ q: 'judgement:all colour:red' })
    expect(select('Judgement').value).toBe('all')

    await type(field('The filter, typed'), '  status:open   judgement:undecided ')
    field('The filter, typed').closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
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
    expect(field('Part of the path').value).toBe('')
  })

  it('shows the proposals filter of a Needs attention link as a chip, removed by its button', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:all+judgement:all+identity:proposed')

    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['Possible matches'])
    expect(field('The filter, typed').value).toBe('status:all judgement:all identity:proposed')

    document.body.querySelector<HTMLElement>('[data-chip] button')!.click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'status:all judgement:all' })
  })

  it('shows the suppression filter of a link as a chip, removed by its button, and says the suppressed findings are listed with the rest as a chip of its own', async () => {
    const { router } = await bar('/projects/acme/findings?q=status:open+judgement:all+suppression:suppressed')

    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['suppressed'])
    expect(field('The filter, typed').value).toBe('status:open judgement:all suppression:suppressed')
    expect(document.body.querySelector('[data-chip] button')!.getAttribute('aria-label')).toBe('Remove the filter suppressed')

    document.body.querySelector<HTMLElement>('[data-chip] button')!.click()
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ q: 'status:open judgement:all' })

    await router.push('/projects/acme/findings?q=status:open+judgement:undecided+suppression:all')
    await flushPromises()
    expect([...document.body.querySelectorAll('[data-chip]')].map(chip => text(chip))).toEqual(['with suppressed'])
  })

  it('puts the focus on the next chip\'s button when a chip leaves, else the previous one\'s, else the first choice', async () => {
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
    expect(document.activeElement).toBe(select('Judgement'))
  })

  it('puts the focus on the first choice when Clear filters leaves', async () => {
    await bar('/projects/acme/findings?q=status:all+judgement:all+run:2')
    const clear = [...document.body.querySelectorAll<HTMLElement>('button')].find(button => button.textContent?.trim() === 'Clear filters')!

    clear.focus()
    clear.click()
    await flushPromises()

    expect(button('Clear filters')).toBeUndefined()
    expect(document.activeElement).toBe(select('Judgement'))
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

    const { router } = await bar('/projects/acme/findings?q=status:all+judgement:all+run:2&sort=level')
    const clear = [...document.body.querySelectorAll('button')].find(button => button.textContent?.trim() === 'Clear filters')!
    clear.click()
    await flushPromises()

    expect(router.currentRoute.value.query).toEqual({ sort: 'level' })
  })

  it('does not call the same filter in another order a change', async () => {
    await bar('/projects/acme/findings?q=judgement:undecided+status:open')

    expect([...document.body.querySelectorAll('button')].some(button => button.textContent?.trim() === 'Clear filters')).toBe(false)
  })

  it('opens More filters on a filter the platform refused, and says its title under the typed line, as text', async () => {
    await bar('/projects/acme/findings', { problem: `Unknown filter colour${String.fromCharCode(0x202E)}: use status.` })

    expect(open()).toBe(true)
    const line = field('The filter, typed')
    const alert = document.body.querySelector('[role="alert"]')!
    expect(text(alert)).toBe('Unknown filter colour<U+202E>: use status.')
    expect(line.getAttribute('aria-invalid')).toBe('true')
    expect(line.getAttribute('aria-describedby')).toBe(alert.id)
    expect(alert.compareDocumentPosition(line) & Node.DOCUMENT_POSITION_PRECEDING).toBe(Node.DOCUMENT_POSITION_PRECEDING)
  })

  it('opens More filters when a refusal comes after the page is drawn, and says none once it is gone', async () => {
    const { wrapper } = await bar()
    expect(open()).toBe(false)

    await wrapper.setProps({ problem: 'Unknown filter colour: use status.' })
    expect(open()).toBe(true)

    await wrapper.setProps({ problem: '' })
    expect(document.body.querySelector('[role="alert"]')).toBeNull()
    expect(field('The filter, typed').hasAttribute('aria-invalid')).toBe(false)
  })

  it.each([
    ['a filter the address sets', '/projects/acme/findings?q=status:resolved', { problem: '' }],
    ['a line the platform refused', '/projects/acme/findings', { problem: 'Unknown filter colour: use status.' }],
  ])('keeps More filters open over %s, and says why the button does nothing', async (_what, at, props) => {
    await bar(at, props)
    expect(open()).toBe(true)
    expect(more().getAttribute('aria-disabled')).toBe('true')
    const description = document.getElementById(more().getAttribute('aria-describedby')!)!
    expect(text(description)).toBe('It stays open while one of its filters is set.')
    // Read as the button's description alone: in the reading order too, it would be read twice.
    expect(description.hidden).toBe(true)

    more().click()
    await flushPromises()

    expect(open()).toBe(true)
    expect(document.body.querySelectorAll('[role="alert"]')).toHaveLength(props.problem ? 1 : 0)
  })

  it('lets a person open and close More filters while nothing holds it open', async () => {
    await bar()
    more().click()
    await flushPromises()
    expect(open()).toBe(true)
    expect(more().hasAttribute('aria-disabled')).toBe(false)
    expect(more().hasAttribute('aria-describedby')).toBe(false)

    more().click()
    await flushPromises()
    expect(open()).toBe(false)
  })

  it('opens More filters again for every line that needs it, whatever was pressed before', async () => {
    const { router } = await bar('/projects/acme/findings?q=file:src')
    await router.push('/projects/acme/findings?q=status:resolved')
    await flushPromises()
    more().click()
    await flushPromises()

    router.back()
    await flushPromises()

    expect(router.currentRoute.value.query.q).toBe('file:src')
    expect(open()).toBe(true)
  })

  it('closes More filters with the filters cleared, unless a person had opened it', async () => {
    await bar('/projects/acme/findings?q=status:resolved')
    button('Clear filters')!.click()
    await flushPromises()
    expect(open()).toBe(false)
    mounted!.unmount()
    document.body.replaceChildren()

    await bar()
    more().click()
    await flushPromises()
    await choose(select('Status'), 'resolved')
    button('Clear filters')!.click()
    await flushPromises()
    expect(open()).toBe(true)
    expect(more().hasAttribute('aria-disabled')).toBe(false)
  })

  it('does not close More filters under the person\'s focus when what held it open goes', async () => {
    await bar('/projects/acme/findings?q=file:src')
    const part = field('Part of the path')
    part.focus()

    await type(part, '')
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(open()).toBe(true)
    expect(more().hasAttribute('aria-disabled')).toBe(false)
    expect(document.activeElement).toBe(part)
  })

  it.each(['/projects/beta/findings', '/findings'])('starts More filters closed at %s, after a person opened it in a project', async (next) => {
    const { wrapper, router } = await bar()
    more().click()
    await flushPromises()

    await router.push(next)
    await wrapper.setProps({ scope: next === '/findings' ? 'org' : 'project' })
    await flushPromises()

    expect(open()).toBe(false)
  })

  it('offers the profile of a line even when the project\'s profiles do not hold it', async () => {
    await bar('/projects/acme/findings?q=profile:performance', { profiles: ['security'] })

    expect([...select('Profile').options].map(option => option.value)).toEqual(['all', 'performance', 'security'])
    expect(select('Profile').value).toBe('performance')
  })
})
