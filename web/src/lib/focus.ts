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

/**
 * Brings into view a control that the keyboard reaches inside a part that scrolls. The trap that keeps the focus in a dialog
 * goes round from its last control to its first without scrolling (reka-ui's `preventScroll`), which would leave the first one
 * out of sight. A pointer's focus on a button or a box moves nothing, so that its press is not lost from under the pointer.
 */
export function revealFocused(event: FocusEvent): void {
  const control = event.target as Element
  if (control.matches(':focus-visible')) {
    control.scrollIntoView({ block: 'nearest' })
  }
}
