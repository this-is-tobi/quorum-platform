import { shownText } from '~/lib/shown-text'
import { relativeTime } from '~/lib/words/values'

/**
 * The device page's words (the sign-in card of the design's `not-in-mockup.html`, in two steps): the title, the code's field and its
 * help, the buttons of each step, what a denial says and what a person who typed too many wrong codes is told. `action` is what a
 * role that may not upload is told it cannot do, which `deniedWords` completes: `Your role, viewer, cannot submit results: a triager
 * or an admin can.`
 */
export const deviceWords = {
  title: 'Allow a submission',
  code: 'Code',
  codeHelp: '8 letters; the dash is optional.',
  continue: 'Continue',
  allow: 'Allow',
  deny: 'Deny',
  denied: 'Denied. The terminal\'s request ends.',
  throttled: 'Too many codes tried: wait a few minutes.',
  action: 'submit results',
} as const

/** What the page says before the code is typed. The project's name is a person's, so shown text. */
export function deviceLead(project: string): string {
  return `quorum-runner on a terminal asks to submit results to ${shownText(project)} as you, for 10 minutes. Type the code it shows, then allow it only if you started it on your own machine.`
}

/**
 * What the second step shows of the request, which the person reads before they choose (RFC 8628 section 5.4): who asks, for which
 * project, as whom, for how long, and how long ago the terminal began, as the app says a time. The names are texts of people.
 */
export function reviewWords(project: string, person: string, startedAt: string, now: Date): string {
  return `quorum-runner asks to submit results to ${shownText(project)} as ${shownText(person)} for 10 minutes. It was started ${relativeTime(startedAt, now)}.`
}

/** The second step's caution, after the request: the one thing that makes allowing it safe. */
export const reviewCaution = 'Allow it only if you started it yourself, on your own machine.'

/** What the page says once the code was allowed: whom the terminal submits as and until when, `until` being a time of day. */
export function allowedWords(person: string, until: string): string {
  return `Allowed. Go back to your terminal: it submits as ${shownText(person)} until ${until}.`
}
