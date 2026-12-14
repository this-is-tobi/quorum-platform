import { describe, expect, it } from 'vitest'
import { attentionArchived, attentionEmpty, attentionTitle, attentionWhat, gaps, newNotJudged, openFindings, openRun, possibleMatches, refused, storedUnread, undecidedOld } from './attention'

describe('the words of what needs attention', () => {
  it('names the card, its two links and its empty line', () => {
    expect(attentionTitle).toBe('Needs attention')
    expect(attentionWhat).toBe('what needs attention')
    expect(openFindings).toBe('Open the findings')
    expect(openRun(18)).toBe('Open run #18')
    expect(attentionEmpty).toBe('Nothing needs attention: every last run was read whole, its new findings are judged, and no undecided finding is older than 30 days.')
    expect(attentionArchived('acme-payments')).toBe('Nothing needs attention: acme-payments is archived.')
  })

  it('says the undecided findings older than 30 days, with the project on the overview only', () => {
    expect(undecidedOld(12, 'acme-payments')).toBe('12 undecided findings older than 30 days in acme-payments')
    expect(undecidedOld(8)).toBe('8 undecided findings older than 30 days')
    expect(undecidedOld(1)).toBe('1 undecided finding older than 30 days')
    expect(undecidedOld(1204)).toBe('1,204 undecided findings older than 30 days')
  })

  it('says the proposals that wait for an answer, with the project on the overview only', () => {
    expect(possibleMatches(3, 'acme-payments')).toBe('3 possible matches to confirm in acme-payments')
    expect(possibleMatches(3)).toBe('3 possible matches to confirm')
    expect(possibleMatches(1, 'acme-payments')).toBe('1 possible match to confirm in acme-payments')
    expect(possibleMatches(1204)).toBe('1,204 possible matches to confirm')
  })

  it('says the findings a run found first that nobody judged', () => {
    expect(newNotJudged(3, 16, 'acme-web')).toBe('3 new in run #16 of acme-web, not judged yet')
    expect(newNotJudged(3, 16)).toBe('3 new in run #16, not judged yet')
  })

  it('says a run stored and not read, by whether its release is newer than the platform', () => {
    expect(storedUnread(18, 'acme-web', '0.22.0', true)).toBe('Run #18 of acme-web is stored, not read: quorum 0.22.0 is newer than this platform.')
    expect(storedUnread(18, undefined, '0.22.0', true)).toBe('Run #18 is stored, not read: quorum 0.22.0 is newer than this platform.')
    expect(storedUnread(4, undefined, '0.9.0-rc.1', false)).toBe('Run #4 is stored, not read: quorum 0.9.0-rc.1 is a release this platform does not hold.')
  })

  it('says a run refused when it was read, with the title of its refusal', () => {
    expect(refused(9, 'acme-api', 'The result is not valid JSON.')).toBe('Run #9 of acme-api was refused when read: The result is not valid JSON.')
    expect(refused(9, undefined, 'The result is not valid JSON.')).toBe('Run #9 was refused when read: The result is not valid JSON.')
  })

  it('says the gaps of a run in quorum\'s words for the reason, and a code it does not know as its code', () => {
    expect(gaps(9, 'acme-api', 2, 'review-deadline')).toBe('Run #9 of acme-api had 2 gaps: the review reached its deadline.')
    expect(gaps(9, undefined, 1, 'interrupted')).toBe('Run #9 had 1 gap: the review was interrupted.')
    expect(gaps(9, undefined, 1, 'a-later-code')).toBe('Run #9 had 1 gap: a-later-code.')
  })
})
