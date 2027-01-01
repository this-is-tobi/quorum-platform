import { describe, expect, it } from 'vitest'
import { gapWords, storedReason } from './unread'

// docs/20-using/80-reports.md, "The summary"'s gaps; docs/95-reference/20-json-result.md, "Incomplete reasons" (the first clause of "Recorded when") and "Coverage" (the `reason` column).
describe('gapWords', () => {
  it.each([
    ['binary', 'the diff carries no content for a binary file'],
    ['submodule', 'the diff carries only a submodule\'s commit'],
    ['secret', 'the file was held back as a secret'],
    ['too-large', 'the hunk, or a section with no hunk, fits in no research part of the profile\'s model\'s window'],
    ['request-too-large', 'a request may not fit its provider\'s context, so it was not sent'],
    ['token-cap', 'the review\'s token cap stopped part of the profile\'s work'],
    ['review-deadline', 'the review reached its deadline'],
    ['interrupted', 'the review was interrupted'],
    ['research-failed', 'a research call, of a gating profile or an advisory one, failed after its retries, or its reply was not one JSON object holding a findings array and nothing else'],
    ['provider-down', 'the research part that held it was never sent, since its provider was found down'],
    ['reply-cut-off', 'a research reply was cut off at its limit for a piece that recovery could not split further'],
    ['findings-capped', 'the reply lists more findings than the cap'],
    ['finding-unreadable', 'finding-unreadable'],
    ['research-unusable', 'the reply, or the replies of all the parts, list findings, and not one of those read is usable'],
    ['vote-failed', 'a kept finding\'s failed votes, had they been keeps, would have raised it to a higher level'],
    ['report-unreadable', 'a scanner report no issue of which was used, or a coverage report nothing of which was used'],
    ['report-partial', 'a scanner or a coverage report read in part'],
    ['issues-capped', 'more scanner issues fell on the change than the profile\'s panel reviews'],
    ['not-researched', 'no research read the file'],
  ])('words %s as quorum\'s page does', (reason, words) => {
    expect(gapWords(reason)).toBe(words)
  })

  it('words a reason a later release adds by its code word, never as an error', () => {
    expect(gapWords('quota')).toBe('quota')
  })
})

describe('storedReason', () => {
  it('says why a run was stored and not read, after its quorum version', () => {
    expect(storedReason(true, false)).toBe('is newer than this platform')
    expect(storedReason(false, undefined)).toBe('is a release this platform does not hold')
  })

  it('says of a pre-release or a build that it is no release, whatever else the run says', () => {
    expect(storedReason(false, true)).toBe('is not a release, and this platform reads releases only')
    expect(storedReason(true, true)).toBe('is not a release, and this platform reads releases only')
  })
})
