/**
 * Whether the focus has been lost (WCAG 2.4.3): it is on the page's body, on a control that has left the page or is disabled,
 * inside a toast, inside an inert part of the page (a browser takes the focus out of it, a test environment may not), or on the
 * page's own container (`#main`, which takes the focus when nothing better does: the router puts it there after a navigation, and
 * Safari puts it there when a button is clicked, since it gives a clicked button no focus and the click falls to its nearest
 * focusable ancestor). A toast counts as lost for every caller, not only for its `Undo`, which goes when it is pressed: a person
 * who has moved to a toast with Alt+T while a decision records has the focus moved on to the page's next place when it
 * completes. A handler whose action removes the control that held it asks this once the page is drawn again, and names the next
 * place if so.
 */
export function focusLost(): boolean {
  const focused = document.activeElement
  return focused === null || focused === document.body || focused.id === 'main' || !focused.isConnected || focused.closest('[data-sonner-toast]') !== null || focused.closest('[inert]') !== null || (focused instanceof HTMLButtonElement && focused.disabled)
}

const pageOrDialog = 'main, [role="dialog"]'
const sectionOrSheet = `section, .qp-sheet, ${pageOrDialog}`
const reloads = 'button[data-reload]'

// The sections and sheets an element stands in, the closest first, up to its page or dialog: none for one in the app's frame.
function placesOf(element: Element): Element[] {
  const page = element.closest(pageOrDialog)
  const places: Element[] = []
  for (let place = element.parentElement?.closest(sectionOrSheet); place && page?.contains(place); place = place.parentElement?.closest(sectionOrSheet)) {
    places.push(place)
  }
  return places
}

// The title of the closest of the places that is still in the page and has one.
function titleOf(places: Element[]): HTMLElement | undefined {
  for (const place of places) {
    const title = place.isConnected ? place.querySelector<HTMLElement>('h1') ?? place.querySelector<HTMLElement>('h2, h3') : null
    if (title !== null) {
      return title
    }
  }
  return undefined
}

// A part that is drawn again is made of new elements: the level and the words of its title are what it is known by.
const knownBy = (title: HTMLElement | undefined) => title === undefined ? '' : `${title.tagName} ${title.textContent}`

// The title of that name in the closest of the places that is still in the page and holds one, the page being the last.
function titleNamed(places: Element[], name: string): HTMLElement | undefined {
  return places.filter(place => place.isConnected).flatMap(place => [...place.querySelectorAll<HTMLElement>('h1, h2, h3')]).find(title => knownBy(title) === name)
}

// Ends the watch under way: one `Reload` is watched at a time.
let forget: (() => void) | undefined

/**
 * Keeps a person's place when they press the `Reload` of a part of a page that did not load (WCAG 2.4.3): the notice
 * leaves with its button, and the focus would fall on the page's body. While the focus is lost, the part's title takes it
 * (the `h1`, `h2` or `h3` of the closest section, sheet or page), found again by its words when it is drawn anew. A part
 * that leaves the page while it loads has the closest title left stand in for its own, which takes the focus from it once
 * it is back. A part that fails again draws a new notice, whose `Reload` takes the focus back.
 *
 * The watch ends when the person moves the focus or presses the pointer (a key that moves them moves the focus), when
 * another page is shown, and when the tab is left: a read made again as the tab comes back may fail on its own, long after
 * the press, and the person may be anywhere in the page by then. A notice of the app's frame, in no page and no dialog,
 * has no title near it: nothing is watched. Called at the press, since Safari gives a clicked button no focus to go by.
 */
export function keepPlace(notice: HTMLElement): void {
  forget?.()
  const places = placesOf(notice)
  if (places.length === 0) {
    return
  }
  const page = places.at(-1)!
  const name = knownBy(titleOf(places))
  // What had failed already is another failure: its `Reload` is not this one drawn again.
  const earlier = new Set(page.querySelectorAll(reloads))
  const address = location.pathname
  let placed: HTMLElement | undefined

  function put(target: HTMLElement, shown = true) {
    placed = target
    target.focus({ preventScroll: true })
    if (shown) {
      reveal(target)
    }
  }

  function settle() {
    // After a navigation the focus is on `#main`, where the router puts it: nothing there was lost by a card of the page before.
    if (!page.isConnected || location.pathname !== address) {
      end()
      return
    }
    const held = document.activeElement
    // A dialog hands the focus of a control that leaves it to its own box, which is no better a place than none.
    const adrift = focusLost() || places.includes(held!)
    if (notice.isConnected || (!adrift && held !== placed)) {
      return
    }
    const again = [...page.querySelectorAll<HTMLElement>(reloads)].find(reload => !earlier.has(reload) && knownBy(titleOf(placesOf(reload))) === name)
    if (again !== undefined) {
      put(again)
      end()
      return
    }
    const own = titleNamed(places, name)
    const next = own ?? titleOf(places)
    // From a title that stood in, the focus goes on to the part's own and to no other.
    if (next !== undefined && next !== held && (adrift || next === own)) {
      if (!next.hasAttribute('tabindex')) {
        next.setAttribute('tabindex', '-1')
      }
      // A stand-in is not brought into view: the page would go to its top and come back. A part that had no title has none to wait for.
      put(next, own !== undefined || name === '')
    }
  }

  function movedOn(event: Event) {
    const to = event.target as Element
    // The focus on what this put it on, or around the notice (`#main`, a dialog's box) is no move of the person's.
    const ownMove = event.type === 'focusin' && (to === placed || places.includes(to))
    if (!ownMove) {
      end()
    }
  }

  const observer = new MutationObserver(settle)
  const signs = ['pointerdown', 'focusin', 'visibilitychange'] as const
  function end() {
    observer.disconnect()
    signs.forEach(type => document.removeEventListener(type, movedOn, true))
    forget = undefined
  }
  forget = end
  observer.observe(document.body, { childList: true, subtree: true })
  signs.forEach(type => document.addEventListener(type, movedOn, true))
}

// A focus the keyboard moved is drawn, and is brought into view; a pointer's is neither, so that nothing moves from under it.
function reveal(control: Element): void {
  if (control.matches(':focus-visible')) {
    control.scrollIntoView({ block: 'nearest' })
  }
}

/**
 * Brings into view a control that the keyboard reaches inside a part that scrolls. The trap that keeps the focus in a dialog
 * goes round from its last control to its first without scrolling (reka-ui's `preventScroll`), which would leave the first one
 * out of sight. A pointer's focus on a button or a box moves nothing, so that its press is not lost from under the pointer.
 */
export function revealFocused(event: FocusEvent): void {
  reveal(event.target as Element)
}
