import { afterEach, describe, expect, it, vi } from 'vitest'
import { focusLost, revealFocused } from './focus'

afterEach(() => {
  document.body.replaceChildren()
})

function add<K extends keyof HTMLElementTagNameMap>(tag: K, parent: HTMLElement = document.body): HTMLElementTagNameMap[K] {
  const element = document.createElement(tag)
  parent.append(element)
  return element
}

describe('focusLost', () => {
  it('is lost on the body, and not on a control of the page', () => {
    expect(focusLost()).toBe(true)

    add('button').focus()

    expect(focusLost()).toBe(false)
  })

  it('is lost once the control that held the focus is gone, or disabled', () => {
    const button = add('button')
    button.focus()
    button.disabled = true
    expect(focusLost()).toBe(true)

    button.disabled = false
    button.focus()
    button.remove()
    expect(focusLost()).toBe(true)
  })

  it('is lost on the page\'s own container, where the router and Safari\'s click on a button leave it', () => {
    const main = add('main')
    main.id = 'main'
    main.tabIndex = -1
    main.focus()

    expect(focusLost()).toBe(true)
  })

  it('is lost on a control inside an inert part of the page', () => {
    const inert = add('div')
    inert.setAttribute('inert', '')
    add('button', inert).focus()

    expect(focusLost()).toBe(true)
  })

  it('is lost on a button of a toast, which goes when it is pressed', () => {
    const toast = add('div')
    toast.setAttribute('data-sonner-toast', '')
    add('button', toast).focus()

    expect(focusLost()).toBe(true)
  })
})

describe('revealFocused', () => {
  it('brings into view a control the keyboard reaches, and leaves where it is one that a pointer focused', () => {
    const control = add('button')
    control.scrollIntoView = vi.fn()
    const matches = vi.spyOn(control, 'matches').mockReturnValue(true)
    revealFocused({ target: control } as unknown as FocusEvent)
    expect(matches).toHaveBeenCalledExactlyOnceWith(':focus-visible')
    expect(control.scrollIntoView).toHaveBeenCalledExactlyOnceWith({ block: 'nearest' })

    matches.mockReturnValue(false)
    revealFocused({ target: control } as unknown as FocusEvent)
    expect(control.scrollIntoView).toHaveBeenCalledTimes(1)
  })
})
