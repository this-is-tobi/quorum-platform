import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { useKeys } from './useKeys'

function make(kind: string): Element {
  const element = document.createElement(kind)
  document.body.append(element)
  return element
}

function press(target: Element, key: string, init: KeyboardEventInit = {}): void {
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }))
}

afterEach(() => {
  document.body.replaceChildren()
})

describe('useKeys', () => {
  it('acts on a key, and never while typing or with Ctrl, Meta or Alt held, escape aside', () => {
    const next = vi.fn()
    const close = vi.fn()
    const help = vi.fn()
    const scope = effectScope()
    scope.run(() => useKeys({ j: next, escape: close, '?': help }))
    const page = make('button')
    const field = make('input')

    press(page, 'j')
    expect(next).toHaveBeenCalledTimes(1)

    press(page, '?', { shiftKey: true })
    expect(help).toHaveBeenCalledTimes(1)

    press(page, 'x')
    press(page, 'J')

    // Typing: the letter belongs to the field, and only escape acts.
    press(field, 'j')
    expect(next).toHaveBeenCalledTimes(1)
    press(field, 'Escape')
    expect(close).toHaveBeenCalledTimes(1)

    // A chord is the browser's or the system's, escape included.
    for (const held of [{ ctrlKey: true }, { metaKey: true }, { altKey: true }]) {
      press(page, 'j', held)
      press(page, 'Escape', held)
    }
    expect(next).toHaveBeenCalledTimes(1)
    expect(close).toHaveBeenCalledTimes(1)

    scope.stop()
    press(page, 'j')
    expect(next).toHaveBeenCalledTimes(1)
  })

  it('leaves a key that something else handled already, as a dialog does an escape it closes on', () => {
    const scope = effectScope()
    const close = vi.fn()
    scope.run(() => useKeys({ escape: close }))
    const page = make('button')
    page.addEventListener('keydown', event => event.preventDefault())

    press(page, 'Escape')

    expect(close).not.toHaveBeenCalled()
    scope.stop()
  })

  it('gives the action the event, so that it can stop what the browser would do with the key', () => {
    const scope = effectScope()
    const focus = vi.fn((event: KeyboardEvent) => event.preventDefault())
    scope.run(() => useKeys({ '/': focus }))
    const event = new KeyboardEvent('keydown', { key: '/', bubbles: true, cancelable: true })

    make('button').dispatchEvent(event)

    expect(focus).toHaveBeenCalledWith(event)
    expect(event.defaultPrevented).toBe(true)
    scope.stop()
  })

  it('waits while a dialog, a chooser or a list of choices is open, escape aside', () => {
    const scope = effectScope()
    const next = vi.fn()
    const close = vi.fn()
    scope.run(() => useKeys({ j: next, escape: close }))
    const page = make('button')
    const dialog = make('div')
    dialog.setAttribute('role', 'dialog')

    press(page, 'j')
    press(page, 'Escape')
    expect(next).not.toHaveBeenCalled()
    expect(close).toHaveBeenCalledTimes(1)

    // A dialog on its way out no longer holds the keys, nor does one that is gone.
    dialog.setAttribute('data-state', 'closed')
    press(page, 'j')
    dialog.remove()
    make('div').setAttribute('role', 'listbox')
    press(page, 'j')
    expect(next).toHaveBeenCalledTimes(1)
    scope.stop()
  })

  it('ignores a key that only names something every object has', () => {
    const scope = effectScope()
    const action = vi.fn()
    scope.run(() => useKeys({ j: action }))

    expect(() => press(make('button'), 'constructor')).not.toThrow()
    expect(action).not.toHaveBeenCalled()
    scope.stop()
  })
})
