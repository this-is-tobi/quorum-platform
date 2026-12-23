import type { Router } from 'vue-router'
import { nextTick, shallowRef, watch } from 'vue'
import { useSession } from '~/composables/useSession'
import { focusLost } from '~/lib/focus'

// An act is begun only while the sign-in counts for this long yet, so that the platform does not refuse it on its way.
const margin = 30_000
// How long the page a person came back to may take to draw the control they had chosen.
const patience = 10_000
const kept = 'qp-step-up'

const asking = shallowRef(false)
// The id of the control the act was asked from, empty when it has none.
let control = ''

// The answer that says who is signed in counts the seconds from itself, whatever the browser's clock says of the time.
const { me } = useSession()
let until = 0
watch(me, (person) => {
  until = Date.now() + (person?.stepUp.secondsLeft ?? 0) * 1000
}, { immediate: true, flush: 'sync' })

function focusOn(id: string): boolean {
  const found = id === '' ? null : document.getElementById(id)
  found?.focus()
  return found !== null
}

function open(id: string) {
  control = id
  asking.value = true
}

/**
 * The sign-in from the last 10 minutes that a change of who can do what needs, shared by the whole app. An act on access is
 * asked for through `before`, which does it while the sign-in counts, and otherwise opens the one dialog (`StepUpDialog`, which
 * `App.vue` draws) that has the person sign in again. Nothing they had chosen is done for them once they are back: they choose
 * it again, from the control that then holds the focus (`placeFocusAfterStepUp`).
 */
export function useStepUp() {
  return {
    /** Whether the dialog is open. */
    asking,
    /** Does an act on access, asked from the control of the id, or opens the dialog instead: whether it was done. */
    before(id: string, act: () => void): boolean {
      if (Date.now() >= until - margin) {
        open(id)
        return false
      }
      act()
      return true
    },
    /** Opens the dialog after the platform refused an act for want of a recent sign-in, whatever time was thought to be left. */
    ask() {
      until = 0
      open(document.activeElement?.id ?? '')
    },
    /** Gives the focus back to the control the act was asked from: whether it is there to take it. */
    backToControl: () => focusOn(control),
    /** Keeps where the person was, for this tab alone, as they leave to sign in again. */
    leave(address: string) {
      try {
        sessionStorage.setItem(kept, JSON.stringify({ path: address.split('?')[0], control }))
      } catch {
        // Storage can be blocked, as in a private window: the page they come back to then places the focus as any does.
      }
    },
    /** Forgets everything, for a test. */
    reset() {
      asking.value = false
      control = ''
    },
  }
}

function recall(): { path: string, control: string } | undefined {
  try {
    const held: unknown = JSON.parse(sessionStorage.getItem(kept) ?? 'null')
    if (typeof held === 'object' && held !== null && 'path' in held && 'control' in held && typeof held.path === 'string' && typeof held.control === 'string') {
      return { path: held.path, control: held.control }
    }
  } catch {
    // Blocked, or not what this keeps.
  }
  return undefined
}

/**
 * Puts the focus on the control a person had chosen, once they are back from signing in again on the page that holds it and the
 * page has drawn it, unless they have moved to another by then. It is placed once.
 */
export function placeFocusAfterStepUp(router: Router): void {
  let stop = () => {}
  router.afterEach(async (to, _from, failure) => {
    if (failure) {
      return
    }
    stop()
    const back = recall()
    if (back === undefined || back.path !== to.path) {
      return
    }
    sessionStorage.removeItem(kept)
    await nextTick()
    const place = () => document.getElementById(back.control) !== null && (!focusLost() || focusOn(back.control))
    if (back.control === '' || place()) {
      return
    }
    const drawn = new MutationObserver(() => {
      if (place()) {
        stop()
      }
    })
    const late = setTimeout(() => drawn.disconnect(), patience)
    stop = () => {
      drawn.disconnect()
      clearTimeout(late)
    }
    drawn.observe(document.body, { childList: true, subtree: true })
  })
}

/** Whether a sign-in page's address asks a person who may be signed in to confirm it is them, as a step-up's does. */
export function asksToConfirm(query: Record<string, unknown>): boolean {
  return query['step-up'] === 'true'
}
