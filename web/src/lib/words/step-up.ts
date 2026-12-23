/** What a person is told and offered when a change of who can do what needs them to sign in again first. */
export const stepUpWords = {
  title: 'Confirm it is you',
  why: 'Changing who can do what needs a sign-in from the last 10 minutes.',
  /** At the identity provider, and on one machine with a code of its console: what comes next, and what goes there. */
  provider: { then: 'You come back to this page afterwards.', go: 'Sign in again' },
  code: { then: 'A new code is printed where the platform runs. You type it on the next page and come back to this one.', go: 'Get a new code' },
  cancel: 'Cancel',
  goBack: 'Go back',
} as const

/** The address that asks the identity provider to sign the person in again, and brings them back to the page of the path. */
export function confirmHref(back: string): string {
  return `/auth/login?step-up=true&return=${encodeURIComponent(back)}`
}
