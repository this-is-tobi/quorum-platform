import { describe, expect, it } from 'vitest'
import { allowedWords, deviceLead, deviceWords, reviewCaution, reviewWords } from './device'

describe('deviceWords', () => {
  it('holds the page\'s title, the field and its help, the two steps\' buttons and the words of a denial and of too many codes', () => {
    expect(deviceWords).toEqual({
      title: 'Allow a submission',
      code: 'Code',
      codeHelp: '8 letters; the dash is optional.',
      continue: 'Continue',
      allow: 'Allow',
      deny: 'Deny',
      denied: 'Denied. The terminal\'s request ends.',
      throttled: 'Too many codes tried: wait a few minutes.',
      action: 'submit results',
    })
  })
})

describe('deviceLead', () => {
  it('says what the terminal asks, for how long, and to type the code and allow it only if the person started it', () => {
    expect(deviceLead('Payments')).toBe(
      'quorum-runner on a terminal asks to submit results to Payments as you, for 10 minutes. Type the code it shows, then allow it only if you started it on your own machine.',
    )
  })

  it('draws the project\'s name as the text it is', () => {
    expect(deviceLead(`Pay${String.fromCharCode(0x202E)}ments`)).toContain('results to Pay<U+202E>ments as you')
  })
})

describe('reviewWords', () => {
  const now = new Date('2026-12-14T10:05:00Z')

  it('says who asks, for which project, as whom and for how long, and when the terminal started', () => {
    expect(reviewWords('Payments', 'Ada Admin', '2026-12-14T10:03:00Z', now)).toBe(
      'quorum-runner asks to submit results to Payments as Ada Admin for 10 minutes. It was started 2m ago.',
    )
  })

  it('says a start of the last minute as just now', () => {
    expect(reviewWords('Payments', 'Ada', '2026-12-14T10:04:40Z', now)).toBe(
      'quorum-runner asks to submit results to Payments as Ada for 10 minutes. It was started just now.',
    )
  })

  it('draws the project and the person as the text they are', () => {
    const hidden = String.fromCharCode(0x202E)
    expect(reviewWords(`Pay${hidden}ments`, `Ad${hidden}a`, '2026-12-14T10:03:00Z', now)).toContain('results to Pay<U+202E>ments as Ad<U+202E>a for')
  })
})

describe('reviewCaution', () => {
  it('says to allow it only if the person started it themselves', () => {
    expect(reviewCaution).toBe('Allow it only if you started it yourself, on your own machine.')
  })
})

describe('allowedWords', () => {
  it('says the terminal submits as the person until a time', () => {
    expect(allowedWords('Ada Admin', '14:02:11')).toBe('Allowed. Go back to your terminal: it submits as Ada Admin until 14:02:11.')
  })

  it('draws the person as the text they are', () => {
    expect(allowedWords(`Ad${String.fromCharCode(0x202E)}a`, '14:02:11')).toBe('Allowed. Go back to your terminal: it submits as Ad<U+202E>a until 14:02:11.')
  })
})
