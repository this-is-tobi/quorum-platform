/**
 * Whether the target of a key is a place a person types in: a field, a text area,
 * a select, a combobox (whose letters pick an option) or an editable element, or something
 * inside one.
 */
export function isTyping(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) {
    return false
  }
  if (target.matches('input, textarea, select, [role="combobox"]')) {
    return true
  }
  const editable = target.closest('[contenteditable]')
  return editable !== null && editable.getAttribute('contenteditable') !== 'false'
}

/**
 * Whether a dialog, a chooser or a list of choices is open: the keys of a page wait while one
 * is, since the keys it takes are its own (Decision 33).
 */
export function overlayOpen(): boolean {
  return document.querySelector('[role="dialog"]:not([data-state="closed"]), [role="listbox"]') !== null
}
