/**
 * For a modal dialog's `interact-outside`. A toast stands over the dialog and is none of it, so a press on one would count as
 * a press outside, which closes the dialog and drops what was typed in it.
 */
export function keepForToast(event: CustomEvent<{ originalEvent: Event }>): void {
  if ([event.target, event.detail.originalEvent.target].some(target => target instanceof Element && target.closest('[data-sonner-toast]') !== null)) {
    event.preventDefault()
  }
}
