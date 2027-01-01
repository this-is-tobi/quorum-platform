import type { Component } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { toast } from 'vue-sonner'
import { usePageToasts, useToast } from './useToast'

describe('useToast', () => {
  it('shows a sentence', () => {
    useToast().say('Recorded: true. u sets it back to undecided.')

    expect(toast).toHaveBeenCalledExactlyOnceWith('Recorded: true. u sets it back to undecided.', { icon: expect.anything() })
  })

  it('draws the check icon before every toast\'s text, hidden from a screen reader, which the toast\'s own words serve', () => {
    useToast().say('Recorded: true.')
    useToast().say('Recorded: true.', { label: 'Undo', run: vi.fn() })

    for (const [, options] of vi.mocked(toast).mock.calls) {
      const icon = mount(options!.icon as Component)
      expect(icon.find('svg').classes()).toEqual(expect.arrayContaining(['lucide-circle-check', 'size-4']))
      expect(icon.find('svg').attributes('aria-hidden')).toBe('true')
    }
  })

  it('draws the action in the outline button\'s look, in the kit\'s small size', () => {
    useToast().say('Recorded: true.', { label: 'Undo', run: vi.fn() })

    const look = vi.mocked(toast).mock.calls[0]![1]!.classes!.actionButton!.split(' ')
    expect(look).toEqual(expect.arrayContaining(['rounded-full', 'border-[1.5px]', 'border-foreground', 'bg-transparent', 'text-foreground', 'hover:bg-accent', 'h-8', 'px-3.5']))
    expect(look.filter(name => name === 'bg-primary' || name.startsWith('shadow'))).toEqual([])
  })

  it('keeps a toast with an action 8 seconds, and runs the action when it is taken', () => {
    const run = vi.fn()

    useToast().say('Recorded: true.', { label: 'Undo', run })

    expect(toast).toHaveBeenCalledExactlyOnceWith('Recorded: true.', { icon: expect.anything(), action: { label: 'Undo', onClick: run }, duration: 8000, classes: { actionButton: expect.stringContaining('border') } })
    expect(run).not.toHaveBeenCalled()
  })

  it.each(['say', 'fail', 'partly'] as const)('keeps a sentence of %s as long as its caller says, with an action or without one', (kind) => {
    useToast()[kind]('Said once.', undefined, 12_000)
    useToast()[kind]('Said once.', { label: 'Open', run: vi.fn() }, 12_000)

    expect(vi.mocked(toast).mock.calls.map(call => call[1]!.duration)).toEqual([12_000, 12_000])
  })

  describe('the mark follows what happened', () => {
    it('draws the check before a sentence saying the action happened as asked, in the text colour', () => {
      useToast().say('Recorded: true.')

      const options = vi.mocked(toast).mock.lastCall![1]!
      expect(options.icon).toBeDefined()
      expect(options.classes).toBeUndefined()
    })

    it('draws a sentence saying the action did not happen with no mark, in --destructive, the text colour of an error', () => {
      useToast().fail('Your role cannot do this.')

      expect(toast).toHaveBeenCalledExactlyOnceWith('Your role cannot do this.', { classes: { title: 'text-destructive' } })
      expect(vi.mocked(toast).mock.lastCall![1]).not.toHaveProperty('icon')
    })

    it('draws a sentence saying the action happened in part with neither the check nor the colour', () => {
      useToast().partly('Recorded on 2 of 3: 1 finding was decided by someone else.')

      expect(toast).toHaveBeenCalledExactlyOnceWith('Recorded on 2 of 3: 1 finding was decided by someone else.', {})
    })

    it('keeps the action of a failure or a partial toast in the outline look, for 8 seconds', () => {
      const run = vi.fn()

      useToast().fail('Not done.', { label: 'Retry', run })
      useToast().partly('In part.', { label: 'Undo', run })

      const [failed, partial] = vi.mocked(toast).mock.calls.map(call => call[1]!)
      expect(failed).toMatchObject({ action: { label: 'Retry', onClick: run }, duration: 8000, classes: { title: 'text-destructive', actionButton: expect.stringContaining('border') } })
      expect(failed).not.toHaveProperty('icon')
      expect(partial).toMatchObject({ action: { label: 'Undo', onClick: run }, duration: 8000, classes: { actionButton: expect.stringContaining('border') } })
      expect(partial!.classes).not.toHaveProperty('title')
      expect(partial).not.toHaveProperty('icon')
    })
  })

  it('dismisses every toast, for a test', () => {
    useToast().reset()

    expect(toast.dismiss).toHaveBeenCalledExactlyOnceWith()
  })

  it('answers the id of the toast, and dismisses that one alone', () => {
    const first = useToast().say('One.')
    const second = useToast().say('Two.')

    useToast().dismiss(first)

    expect(first).not.toBe(second)
    expect(toast.dismiss).toHaveBeenCalledExactlyOnceWith(first)
  })
})

describe('usePageToasts', () => {
  it('dismisses the toasts its page raised when it forgets them, and no other', () => {
    const elsewhere = useToast().say('Another page\'s.')
    const page = usePageToasts()
    const one = page.say('One.')
    const two = page.say('Two.', { label: 'Undo', run: vi.fn() })

    page.forget()
    page.forget()

    expect(vi.mocked(toast.dismiss).mock.calls).toEqual([[one], [two]])
    expect(vi.mocked(toast.dismiss).mock.calls.flat()).not.toContain(elsewhere)
  })

  it('raises every form of toast, and forgets each', () => {
    const page = usePageToasts()
    const ids = [page.say('Done.'), page.fail('Not done.'), page.partly('In part.')]

    page.forget()

    expect(vi.mocked(toast).mock.calls.map(call => call[0])).toEqual(['Done.', 'Not done.', 'In part.'])
    expect(vi.mocked(toast.dismiss).mock.calls).toEqual(ids.map(id => [id]))
  })

  it('dismisses one toast of its page when it is told to, and does not dismiss it again when it forgets the rest', () => {
    const page = usePageToasts()
    const one = page.partly('Loading the dialog…')
    const two = page.fail('The dialog did not load.')

    page.dismiss(one)
    page.forget()

    expect(vi.mocked(toast.dismiss).mock.calls).toEqual([[one], [two]])
  })

  it('dismisses them when the page\'s scope ends', () => {
    const scope = effectScope()
    const id = scope.run(() => usePageToasts().say('Recorded.'))!

    scope.stop()

    expect(toast.dismiss).toHaveBeenCalledExactlyOnceWith(id)
  })
})
