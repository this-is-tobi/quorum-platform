import { describe, expect, it } from 'vitest'
import { confirmHref, stepUpWords } from './step-up'

describe('the words that ask a person to confirm it is them', () => {
  it('say why, how long a sign-in counts, and that the page is come back to', () => {
    expect(stepUpWords.title).toBe('Confirm it is you')
    expect(stepUpWords.why).toBe('Changing who can do what needs a sign-in from the last 10 minutes.')
    expect(stepUpWords.provider).toEqual({ then: 'You come back to this page afterwards.', go: 'Sign in again' })
    expect(stepUpWords.code).toEqual({ then: 'A new code is printed where the platform runs. You type it on the next page and come back to this one.', go: 'Get a new code' })
    expect(stepUpWords.cancel).toBe('Cancel')
    expect(stepUpWords.goBack).toBe('Go back')
  })

  it('lead to the provider with the page to come back to, its query with it', () => {
    expect(confirmHref('/settings/members')).toBe('/auth/login?step-up=true&return=%2Fsettings%2Fmembers')
    expect(confirmHref('/projects/acme/settings/members?a=b&c=d')).toBe('/auth/login?step-up=true&return=%2Fprojects%2Facme%2Fsettings%2Fmembers%3Fa%3Db%26c%3Dd')
  })
})
