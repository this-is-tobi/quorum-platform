/*
 * The words quorum's own pages give a code, copied from the release the platform
 * vendors (0.18.0), the page and the section named beside each table, so that what the
 * app says of a failure, a gap or a flag is what quorum's reports say. A code a later
 * release adds has no words here, and is shown by its code word: never an error, and
 * the rest of the result is read all the same.
 */

/** What a failed vote records of how it failed: the API's `Failure`, whose words a later release may widen. */
interface Failure {
  kind: string
  status?: number
  noAnswer?: string
}

// A word a result carries is looked up as its own key, never through the prototype: a
// result is an attacker's text, and `constructor` is no code.
function own(table: Record<string, string>, key: string): string | undefined {
  return Object.hasOwn(table, key) ? table[key] : undefined
}

/**
 * How a vote failed, as quorum's reports word it, from the vote's `failure` alone and
 * never a word a server or a model wrote. A vote that records no failure is an unknown error.
 * (docs/20-using/80-reports.md, "How a failed vote reads".)
 */
export function failureWords(failure: Failure | null | undefined): string {
  switch (failure?.kind) {
    case 'http':
      return failure.status === undefined ? 'an http error' : `an http ${failure.status} error`
    case 'network':
      return 'a network error'
    case 'process':
      return 'a process error'
    case 'timeout':
      return 'a timeout'
    case 'aborted':
      return 'aborted'
    case 'refusal':
      return 'a refusal by the model'
    case 'invalid-response':
      return 'an invalid response'
    case 'unsupported':
      return 'unsupported by its provider'
    case 'too-large':
      return 'too large for its model'
    case 'truncated':
      return own({ thinking: 'cut off while reasoning', window: 'cut off at the server\'s window' }, failure.noAnswer ?? '') ?? 'cut off'
    case 'no-answer':
      return own({ thinking: 'only reasoning', empty: 'an empty reply' }, failure.noAnswer ?? '') ?? 'no answer'
    case 'token-cap':
      return 'stopped by the token cap'
    case 'review-deadline':
      return 'stopped by the deadline'
    case 'interrupted':
      return 'stopped by the interrupt'
    case 'provider-down':
      return 'its provider down'
    case 'unusable-reply':
      return 'an unreadable reply'
    default:
      return 'an unknown error'
  }
}

// docs/95-reference/20-json-result.md, "The adaptations": the `cause` column.
const causes: Record<string, string> = {
  'cut-off-thinking': 'a reply ran out of room while reasoning',
  'no-answer-thinking': 'a reply held only reasoning',
  'empty-reply': 'a reply in JSON mode was empty',
  'format-refused': 'the server refused the request\'s JSON mode',
  'lowering-refused': 'the server refused the lowered thinking',
  'stream-refused': 'the server refused a stream\'s options, or streaming itself',
  'stream-answered-whole': 'the server answered a streamed call whole',
  'cut-on-the-way': 'the provider\'s calls are cut at a length, so its derived reply budget is held to what the cut lets through',
  'loaded-window': 'the server loaded a window lower than the provider states',
  'byte-bound-refused': 'the byte bound refused a request the server\'s own count could hold',
}

/** Why quorum moved a setting by itself, in the words of its JSON result page. */
export function causeWords(cause: string): string {
  return own(causes, cause) ?? cause
}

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

// docs/95-reference/20-json-result.md, "A file left out" (the `reason` column) and "Coverage" (`submodule`, whose
// clause the file-left-out table words at length); docs/20-using/80-reports.md, "The summary"'s gaps (`binary`).
const leftOutReasons: Record<string, string> = {
  excluded: 'an exclude pattern of the review matches its path',
  binary: 'the diff carries no content for a binary file',
  submodule: 'the diff carries only a submodule\'s commit',
  skipped: 'a path review skipped the file',
  secret: 'held back as a secret, so no model was sent any of it',
  'deleted-secret': 'the change deletes a file named as a secret',
}

// docs/20-using/15-sources.md, "What a path review skips" (the noun phrases of its sentence on
// `--no-default-skips`); docs/95-reference/20-json-result.md, "The rules of a hold" (the credential kinds, in the words
// the page names them by).
const leftOutRules: Record<string, string> = {
  vendored: 'a vendored file',
  lockfile: 'a lockfile',
  minified: 'a minified file',
  test: 'a test file',
  secret: 'a secret',
  binary: 'a binary file',
  submodule: 'a submodule',
  lfs: 'a Git LFS pointer',
  name: 'its name is a secret\'s',
  'private-key': 'a private key',
  'aws-key': 'an AWS key',
  'github-token': 'a GitHub token',
  'slack-token': 'a Slack token or webhook',
  'google-key': 'a Google API key',
  'stripe-key': 'a Stripe key',
  'anthropic-key': 'an Anthropic key',
  'openai-key': 'an OpenAI key',
}

/** Why a file was left out and by which rule, as quorum's JSON result page words them. */
export function leftOutWords(reason: string, rule?: string): string {
  const words = own(leftOutReasons, reason) ?? reason
  return rule === undefined || words === reason ? words : `${words} (${own(leftOutRules, rule) ?? rule})`
}

// docs/30-security/30-output-handling.md, "Advisory flags", "What they look for" (a clause of each cell);
// `guideline-edited` is worded by docs/95-reference/20-json-result.md, "A flag", the table of what a file raises
// (the About column), since the other page's cell names a `{ repository }` document.
const flags: Record<string, string> = {
  'hidden-characters': 'a hidden character',
  'ai-addressed-text': 'text that speaks to an AI reviewer instead of a person',
  'secret-file': 'a file held back from the review as a secret',
  'guideline-edited': 'a section of the diff that edits, renames, copies, adds or deletes the path of a document the review read from the repository',
  'suppression-added': 'a marker a scanner or a linter reads as an order to skip the line',
  'scanner-config-edited': 'a section of the diff that edits, renames, copies, adds or deletes an ignore or config file of a scanner or of the coverage tools, or a CI workflow while the review reads a scanner or a coverage report',
}

// The same cells, for where a flag looks when its clause does not say it: `hidden-characters`' cell says it after
// a clause that points into its page ("as the class above defines it"), which is left out.
const flagPlaces: Record<string, string> = {
  'hidden-characters': 'in the name of a file or in an added line',
}

/** What an advisory flag looks for, and where when its clause does not say it, in quorum's words. */
export function flagWords(code: string): string {
  const words = own(flags, code) ?? code
  const place = own(flagPlaces, code)
  return place === undefined ? words : `${words} ${place}`
}

// docs/95-reference/20-json-result.md, "Related code": the `none` row of a verdict's record (each code's clause, after its code).
const nones: Record<string, string> = {
  'no-row': 'a scanner\'s file-level candidate, which cites no row, or a line no hunk shows of the new file',
  'cited-file': 'the cited file is one related code does not read',
  'review-cap': 'the files its excerpts need pass what is left of the review\'s 32 MiB of files',
  stopped: 'the review\'s deadline or its interrupt came first',
}

/** Why related code read nothing for a finding, in quorum's words. */
export function noneWords(none: string): string {
  return own(nones, none) ?? none
}

// docs/95-reference/20-json-result.md, "Related code": the `reason` of the `off` record (each code's clause, after its code).
const relatedOffs: Record<string, string> = {
  diff: 'a diff names no commit to read code at',
  'no-commit-yet': 'the local changes of a repository that has no commit yet',
}

/** Why a review ran without related code, in quorum's words. */
export function relatedOffWords(reason: string): string {
  return own(relatedOffs, reason) ?? reason
}
