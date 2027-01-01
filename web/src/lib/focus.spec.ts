import { afterEach, describe, expect, it, vi } from 'vitest'
import { focusLost, keepPlace, revealFocused } from './focus'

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

describe('keepPlace', () => {
  // The watch hears of a change of the page after it, as the browser tells it: a turn of the event loop later.
  const drawn = () => new Promise(resolve => setTimeout(resolve))

  function page(): HTMLElement {
    const main = add('main')
    main.id = 'main'
    main.tabIndex = -1
    return main
  }

  function titled(parent: HTMLElement, level: 'h1' | 'h2', words: string): HTMLHeadingElement {
    const title = add(level, parent)
    title.textContent = words
    return title
  }

  function failed(parent: HTMLElement) {
    const notice = add('div', parent)
    const reload = add('button', notice)
    reload.setAttribute('data-reload', '')
    return { notice, reload }
  }

  function card(parent: HTMLElement, words = 'Labels') {
    const section = add('section', parent)
    return { section, title: titled(section, 'h2', words), ...failed(section) }
  }

  function press({ notice, reload }: { notice: HTMLElement, reload: HTMLElement }) {
    reload.focus()
    keepPlace(notice)
  }

  it('gives the focus to the title of the part once the notice has left, and out of the Tab order', async () => {
    const main = page()
    titled(main, 'h1', 'Dashboard')
    const part = card(main)
    press(part)

    part.notice.remove()
    await drawn()

    expect(document.activeElement).toBe(part.title)
    expect(part.title.getAttribute('tabindex')).toBe('-1')
  })

  it('leaves the focus on the Reload while the notice stays', async () => {
    const part = card(page())
    press(part)

    add('p', part.section)
    await drawn()

    expect(document.activeElement).toBe(part.reload)
    expect(part.title.hasAttribute('tabindex')).toBe(false)
  })

  it('counts a press that gave the button no focus, as Safari\'s click does', async () => {
    const main = page()
    const part = card(main)
    main.focus()
    keepPlace(part.notice)

    part.notice.remove()
    await drawn()

    expect(document.activeElement).toBe(part.title)
  })

  it.each([
    ['a press of the pointer', (other: HTMLElement) => other.dispatchEvent(new Event('pointerdown', { bubbles: true }))],
    ['a move of the focus', (other: HTMLElement) => other.focus()],
  ])('leaves a person who moved on with %s where they are', async (_, move) => {
    const main = page()
    const part = card(main)
    const other = add('button', main)
    press(part)

    move(other)
    other.remove()
    part.notice.remove()
    await drawn()

    expect(document.activeElement).not.toBe(part.title)
    expect(part.title.hasAttribute('tabindex')).toBe(false)
  })

  it('is not ended by the focus on what stands around the notice, which is where a window comes back to', async () => {
    const main = page()
    const part = card(main)
    press(part)

    main.focus()
    part.notice.remove()
    await drawn()

    expect(document.activeElement).toBe(part.title)
  })

  it('takes nothing while the notice stands, after a press that gave its button no focus', async () => {
    const main = page()
    const part = card(main)
    main.focus()
    keepPlace(part.notice)

    add('p', part.section)
    await drawn()

    expect(document.activeElement).toBe(main)
    expect(part.title.hasAttribute('tabindex')).toBe(false)
  })

  it('ends once the tab is left, so that a part which fails on its own afterwards takes nothing', async () => {
    const part = card(page())
    press(part)
    part.notice.remove()
    await drawn()
    expect(document.activeElement).toBe(part.title)

    document.dispatchEvent(new Event('visibilitychange'))
    failed(part.section)
    await drawn()

    expect(document.activeElement).toBe(part.title)
  })

  it('stands on the title around a part that has left, and gives the focus to the part\'s own once it is back', async () => {
    const main = page()
    const around = titled(main, 'h1', 'Two findings wait')
    const part = card(main, 'What else needs a person')
    press(part)

    part.section.remove()
    await drawn()
    expect(document.activeElement).toBe(around)

    card(main, 'By profile').notice.remove()
    await drawn()
    expect(document.activeElement, 'another part\'s title').toBe(around)

    const back = add('section', main)
    const own = titled(back, 'h2', 'What else needs a person')
    await drawn()
    expect(document.activeElement).toBe(own)
    expect(own.getAttribute('tabindex')).toBe('-1')
  })

  // What a browser says of a focus a key moved, which it draws, and what brings an element into view.
  function watched(title: HTMLElement, ringed = true) {
    vi.spyOn(title, 'matches').mockImplementation(selector => selector === ':focus-visible' && ringed)
    const scrolled = vi.fn()
    title.scrollIntoView = scrolled
    return { scrolled, focused: vi.spyOn(title, 'focus') }
  }

  it.each([true, false])('brings the title into view only when its focus is drawn (%s)', async (ringed) => {
    const part = card(page())
    const title = watched(part.title, ringed)
    press(part)

    part.notice.remove()
    await drawn()

    expect(title.focused).toHaveBeenCalledExactlyOnceWith({ preventScroll: true })
    expect(title.scrolled.mock.calls).toEqual(ringed ? [[{ block: 'nearest' }]] : [])
  })

  it('does not bring a stand-in into view, which would take the page to its top and back', async () => {
    const main = page()
    const around = watched(titled(main, 'h1', 'Two findings wait'))
    const part = card(main)
    press(part)

    part.section.remove()
    await drawn()

    expect(around.focused).toHaveBeenCalledExactlyOnceWith({ preventScroll: true })
    expect(around.scrolled).not.toHaveBeenCalled()
  })

  it('ends with its dialog, and takes nothing of it should the dialog be drawn again', async () => {
    page()
    const dialog = add('div')
    dialog.setAttribute('role', 'dialog')
    const title = titled(dialog, 'h2', 'Suppress #3')
    const part = failed(dialog)
    press(part)

    dialog.remove()
    await drawn()
    part.notice.remove()
    document.body.append(dialog)
    await drawn()

    expect(document.activeElement).not.toBe(title)
    expect(title.hasAttribute('tabindex')).toBe(false)
  })

  it('takes the title that is drawn in its place when a part is replaced, and the one after', async () => {
    const main = page()
    const first = card(main, 'example')
    press(first)

    first.section.remove()
    const second = titled(add('section', main), 'h1', 'example')
    await drawn()
    expect(document.activeElement).toBe(second)

    second.parentElement!.remove()
    const third = titled(add('section', main), 'h1', '3 findings wait')
    await drawn()
    expect(document.activeElement).toBe(third)
  })

  it('takes the title of the page once it has one, for a part that has none while it loads', async () => {
    const main = page()
    const section = add('section', main)
    const part = failed(section)
    press(part)

    part.notice.remove()
    await drawn()
    expect(document.activeElement).toBe(document.body)

    const title = titled(section, 'h1', 'Run #2 kept 3 findings')
    await drawn()
    expect(document.activeElement).toBe(title)
  })

  it('gives the focus back to the Reload of a part that fails again, from its title', async () => {
    const part = card(page())
    press(part)
    part.notice.remove()
    await drawn()
    expect(document.activeElement).toBe(part.title)

    const again = failed(part.section)
    await drawn()

    expect(document.activeElement).toBe(again.reload)
  })

  it('gives the focus to the Reload of a part that is replaced and fails again, known by its title', async () => {
    const main = page()
    const first = card(main)
    press(first)

    first.section.remove()
    const second = card(main)
    await drawn()

    expect(document.activeElement).toBe(second.reload)
  })

  it('knows a part that had no title when it fails again', async () => {
    const section = add('section', page())
    const part = failed(section)
    press(part)
    part.notice.remove()
    await drawn()

    const again = failed(section)
    await drawn()

    expect(document.activeElement).toBe(again.reload)
  })

  it('takes neither the Reload of another part that fails, nor one that had failed already', async () => {
    const main = page()
    const part = card(main)
    const beside = failed(part.section)
    press(part)

    part.notice.remove()
    await drawn()
    expect(document.activeElement).toBe(part.title)

    card(main, 'By profile')
    await drawn()
    expect(document.activeElement).toBe(part.title)
    expect(beside.reload.isConnected).toBe(true)
  })

  it('does nothing once another page is shown, whose `#main` the router focuses', async () => {
    const main = page()
    const part = card(main)
    press(part)
    const address = location.href

    history.pushState(null, '', '/elsewhere')
    main.focus()
    part.section.remove()
    const next = card(main)
    await drawn()
    history.pushState(null, '', address)

    expect(document.activeElement).toBe(main)
    expect(next.title.hasAttribute('tabindex')).toBe(false)
  })

  it('does nothing for a notice in the app\'s frame, which has no title near it', async () => {
    const header = add('header')
    const title = titled(page(), 'h1', 'Projects')
    const part = failed(header)
    press(part)

    part.notice.remove()
    await drawn()

    expect(document.activeElement).not.toBe(title)
    expect(title.hasAttribute('tabindex')).toBe(false)
  })

  it('takes a dialog\'s own title, from the dialog\'s box, which takes the focus a control leaves behind', async () => {
    titled(page(), 'h1', 'Finding')
    const dialog = add('div')
    dialog.setAttribute('role', 'dialog')
    dialog.tabIndex = -1
    const title = titled(dialog, 'h2', 'Suppress #3')
    const part = failed(dialog)
    press(part)

    part.notice.remove()
    dialog.focus()
    await drawn()

    expect(document.activeElement).toBe(title)
  })

  it('watches the last Reload pressed, and no other', async () => {
    const main = page()
    const first = card(main)
    const second = card(main, 'By profile')
    press(first)
    keepPlace(second.notice)

    second.notice.remove()
    first.notice.remove()
    await drawn()

    expect(document.activeElement).toBe(second.title)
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
