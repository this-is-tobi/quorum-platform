import { describe, expect, it } from 'vitest'
import { attentionTitle, attentionWhat, compareThem, gaps, judgeThem, matchesLine, matchesWhat, newNotJudged, openFindings, openRun, possibleMatches, refused, staleFindings, storedUnread, undecidedOld } from './attention'

describe('the words of what needs attention', () => {
  it('names the part and its links, by what the person may do', () => {
    expect(attentionTitle).toBe('What else needs a person')
    expect(attentionWhat).toBe('what needs attention')
    expect(openFindings).toBe('Open the findings')
    expect(judgeThem).toBe('Judge them')
    expect(compareThem).toBe('Compare them')
    expect(openRun(18)).toBe('Open run #18')
  })

  it('says the findings nobody decided for 14 days', () => {
    expect(staleFindings(4, 9)).toBe('4 have had no decision for 14 days, of 9 shown that long')
    expect(staleFindings(1, 1)).toBe('1 has had no decision for 14 days, of 1 shown that long')
    expect(staleFindings(1204, 2000)).toBe('1,204 have had no decision for 14 days, of 2,000 shown that long')
  })

  it('says the undecided findings older than 30 days, with the project only across projects', () => {
    expect(undecidedOld(12, 'acme-payments')).toBe('12 undecided findings older than 30 days in acme-payments')
    expect(undecidedOld(8)).toBe('8 undecided findings older than 30 days')
    expect(undecidedOld(1)).toBe('1 undecided finding older than 30 days')
    expect(undecidedOld(1204)).toBe('1,204 undecided findings older than 30 days')
  })

  it('says the proposals that wait for an answer, with the project only across projects', () => {
    expect(possibleMatches(3, 'acme-payments')).toBe('3 possible matches to confirm in acme-payments')
    expect(possibleMatches(3)).toBe('3 possible matches to confirm')
    expect(possibleMatches(1, 'acme-payments')).toBe('1 possible match to confirm in acme-payments')
    expect(possibleMatches(1204)).toBe('1,204 possible matches to confirm')
  })

  it('says the matches that wait across projects, then how people answered the others, and what did not load', () => {
    expect(matchesLine(20, 'Of the 19 people decided, 14 were one finding and 5 were two.')).toBe('20 possible matches to confirm. Of the 19 people decided, 14 were one finding and 5 were two.')
    expect(matchesLine(1)).toBe('1 possible match to confirm')
    expect(matchesWhat).toBe('how people answered the possible matches')
  })

  it('says the findings a run found first that nobody judged', () => {
    expect(newNotJudged(3, 16, 'acme-web')).toBe('3 new in run #16 of acme-web, not judged yet')
    expect(newNotJudged(3, 16)).toBe('3 new in run #16, not judged yet')
  })

  it('says a run stored and not read, by whether its release is newer than the platform', () => {
    expect(storedUnread(18, 'acme-web', '0.23.0', true, false)).toBe('Run #18 of acme-web is stored, not read: quorum 0.23.0 is newer than this platform.')
    expect(storedUnread(18, undefined, '0.23.0', true, false)).toBe('Run #18 is stored, not read: quorum 0.23.0 is newer than this platform.')
    expect(storedUnread(4, undefined, '0.19.5', false, undefined)).toBe('Run #4 is stored, not read: quorum 0.19.5 is a release this platform does not hold.')
    expect(storedUnread(4, undefined, '9.0.0-rc.1', false, true)).toBe('Run #4 is stored, not read: quorum 9.0.0-rc.1 is not a release, and this platform reads releases only.')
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
