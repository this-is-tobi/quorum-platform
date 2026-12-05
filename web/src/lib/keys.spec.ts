import { afterEach, describe, expect, it } from 'vitest'
import { isTyping, overlayOpen } from './keys'

function make(kind: string): Element {
  const element = document.createElement(kind.split(' ')[0] ?? kind)
  if (kind === 'div contenteditable') {
    element.setAttribute('contenteditable', 'true')
  }
  if (kind === 'button role=combobox') {
    element.setAttribute('role', 'combobox')
  }
  document.body.append(element)
  return element
}

afterEach(() => {
  document.body.replaceChildren()
})

describe('isTyping', () => {
  it.each([
    ['input', true],
    ['textarea', true],
    ['select', true],
    ['div contenteditable', true],
    ['button role=combobox', true],
    ['button', false],
  ])('isTyping reads a %s as %s', (kind, typing) => {
    expect(isTyping(make(kind))).toBe(typing)
  })

  it('reads the inside of an editable element as typing, and no target as not', () => {
    const editable = make('div contenteditable')
    const inner = document.createElement('span')
    editable.append(inner)
    const off = document.createElement('div')
    off.setAttribute('contenteditable', 'false')
    document.body.append(off)

    expect(isTyping(inner)).toBe(true)
    expect(isTyping(off)).toBe(false)
    expect(isTyping(null)).toBe(false)
    expect(isTyping(window)).toBe(false)
  })
})

describe('overlayOpen', () => {
  function overlay(role: string, state?: string): Element {
    const element = make('div')
    element.setAttribute('role', role)
    if (state) {
      element.setAttribute('data-state', state)
    }
    return element
  }

  it('is true while a dialog, a chooser or a list of choices is open, and false after', () => {
    expect(overlayOpen()).toBe(false)
    overlay('dialog', 'closed')
    expect(overlayOpen()).toBe(false)
    const dialog = overlay('dialog', 'open')
    expect(overlayOpen()).toBe(true)
    dialog.remove()
    overlay('listbox')
    expect(overlayOpen()).toBe(true)
  })
})
