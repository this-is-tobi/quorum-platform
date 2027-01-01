/*
 * Why part of a review went unread, and why a run was stored and not read. They stand apart from the rest of a
 * run's and a finding's words, so that a page that only says why something was not read downloads no more.
 */

import { own } from './own'

// docs/20-using/80-reports.md, "The summary"'s gaps (`binary`); docs/95-reference/20-json-result.md,
// "Incomplete reasons" (the first clause of "Recorded when", cut at its first comma or colon) and "Coverage"
// (the `reason` column: why a file or a range was not reviewed). `finding-unreadable`'s first clause runs through a
// parenthesis that names another code and holds a clause of its own, so it keeps its code word, as an unknown
// code does.
const gaps: Record<string, string> = {
  binary: 'the diff carries no content for a binary file',
  submodule: 'the diff carries only a submodule\'s commit',
  secret: 'the file was held back as a secret',
  'too-large': 'the hunk, or a section with no hunk, fits in no research part of the profile\'s model\'s window',
  'request-too-large': 'a request may not fit its provider\'s context, so it was not sent',
  'token-cap': 'the review\'s token cap stopped part of the profile\'s work',
  'review-deadline': 'the review reached its deadline',
  interrupted: 'the review was interrupted',
  'research-failed': 'a research call, of a gating profile or an advisory one, failed after its retries, or its reply was not one JSON object holding a findings array and nothing else',
  'provider-down': 'the research part that held it was never sent, since its provider was found down',
  'reply-cut-off': 'a research reply was cut off at its limit for a piece that recovery could not split further',
  'findings-capped': 'the reply lists more findings than the cap',
  'research-unusable': 'the reply, or the replies of all the parts, list findings, and not one of those read is usable',
  'vote-failed': 'a kept finding\'s failed votes, had they been keeps, would have raised it to a higher level',
  'report-unreadable': 'a scanner report no issue of which was used, or a coverage report nothing of which was used',
  'report-partial': 'a scanner or a coverage report read in part',
  'issues-capped': 'more scanner issues fell on the change than the profile\'s panel reviews',
  'not-researched': 'no research read the file',
}

/** Why part of a review went unread, as a reason of a gap or of a file's coverage, in quorum's words. */
export function gapWords(reason: string): string {
  return own(gaps, reason) ?? reason
}

/**
 * Why a run was stored and not read, after `quorum <version>`: its version is no release's, which no update of the
 * platform reads, or its release is newer than the platform's, or one it does not hold.
 */
export function storedReason(newer: boolean, notReleased: boolean | undefined): string {
  if (notReleased) {
    return 'is not a release, and this platform reads releases only'
  }
  return newer ? 'is newer than this platform' : 'is a release this platform does not hold'
}
