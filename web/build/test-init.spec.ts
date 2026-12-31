import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { flushPromises, mount } from '@vue/test-utils'
import { Glob } from 'bun'
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger, TooltipContent, TooltipPortal, TooltipProvider, TooltipRoot, TooltipTrigger } from 'reka-ui'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'
import { ApiProblem } from '~/lib/api'

describe('how a spec is run, by bunfig.toml and test-init.ts', () => {
  const called = vi.fn()

  beforeAll(() => called())

  // First in its file: nothing but test-init.ts can have loaded the two contents before them.
  it('has a popover and a tooltip there as soon as they are open', async () => {
    const popover = () => h(PopoverRoot, { open: true }, () => [h(PopoverTrigger), h(PopoverPortal, () => h(PopoverContent, () => 'in the popover'))])
    const tooltip = () => h(TooltipProvider, () => h(TooltipRoot, { open: true }, () => [h(TooltipTrigger), h(TooltipPortal, () => h(TooltipContent, () => 'in the tooltip'))]))
    const wrapper = mount({ render: () => [popover(), tooltip()] }, { attachTo: document.body })

    await flushPromises()

    expect(document.body.textContent).toContain('in the popover')
    expect(document.body.textContent).toContain('in the tooltip')
    wrapper.unmount()
  })

  it('has loaded every part reka-ui imports the first time it is used', () => {
    const dist = join(import.meta.dirname, '../node_modules/reka-ui/dist')
    const lazy = [...new Glob('*/*.js').scanSync(dist)]
      .flatMap(file => [...readFileSync(join(dist, file), 'utf8').matchAll(/loader: \(\) => import\("\.\.\/(\w+)\.js"\)/g)])
      .map(found => join(dist, `${found[1]}.js`))

    expect(lazy.length).toBeGreaterThan(0)
    expect(lazy.filter(path => !(path in require.cache))).toEqual([])
  })

  // Were the calls cleared before each test, "not called" would no longer mean since the file began.
  it('shows a test the calls a mock had before it', () => {
    expect(called).toHaveBeenCalledTimes(1)
  })

  // A run of one file is one process: ended by a spec, it would end with that spec's exit code, 0 included. Not 0 here,
  // so that a run of this file alone is red where nothing stops the call.
  it('fails a test that ends the process', () => {
    expect(() => process.exit(3)).toThrow('process.exit unexpectedly called with "3"')
  })

  // Each of these is an Error in a browser, and the app asks.
  it.each([
    ['new URL', () => new URL('no')],
    ['Response.json', () => new Response('no').json()],
    ['Request.json', () => new Request('http://localhost/', { method: 'POST', body: 'no' }).json()],
    ['new DOMException', () => { throw new DOMException('said', 'AbortError') }],
  ])('catches from %s an Error, as a browser does', async (_, throwing) => {
    const caught = await Promise.resolve().then(throwing).catch((error: unknown) => error)

    expect(caught).toBeInstanceOf(Error)
    expect(caught).not.toBeInstanceOf(ApiProblem)
  })

  it('has a zone that is not UTC, in which a time written in the wrong zone reads wrong', () => {
    expect(new Date('2026-07-01T12:00:00Z').getTimezoneOffset()).not.toBe(0)
  })
})
