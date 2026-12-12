import { describe, expect, it } from 'vitest'
import { causeWords, failureWords, flagWords, gapWords, leftOutWords, noneWords, relatedOffWords } from './quorum'

// Each expected string is copied from the page and section named above its table,
// of quorum 0.18.0's documentation: the words are quorum's, never the platform's.

// docs/20-using/80-reports.md, "How a failed vote reads".
describe('failureWords', () => {
  it.each([
    ['http with a status', { kind: 'http', status: 503 }, 'an http 503 error'],
    ['http with none', { kind: 'http' }, 'an http error'],
    ['network', { kind: 'network' }, 'a network error'],
    ['process', { kind: 'process' }, 'a process error'],
    ['timeout', { kind: 'timeout' }, 'a timeout'],
    ['aborted', { kind: 'aborted' }, 'aborted'],
    ['refusal', { kind: 'refusal' }, 'a refusal by the model'],
    ['invalid-response', { kind: 'invalid-response' }, 'an invalid response'],
    ['unsupported', { kind: 'unsupported' }, 'unsupported by its provider'],
    ['too-large', { kind: 'too-large' }, 'too large for its model'],
    ['truncated while reasoning', { kind: 'truncated', noAnswer: 'thinking' }, 'cut off while reasoning'],
    ['truncated at the window', { kind: 'truncated', noAnswer: 'window' }, 'cut off at the server\'s window'],
    ['truncated otherwise', { kind: 'truncated' }, 'cut off'],
    ['truncated at a reply', { kind: 'truncated', noAnswer: 'reply' }, 'cut off'],
    ['no-answer, only reasoning', { kind: 'no-answer', noAnswer: 'thinking' }, 'only reasoning'],
    ['no-answer, empty', { kind: 'no-answer', noAnswer: 'empty' }, 'an empty reply'],
    ['no-answer otherwise', { kind: 'no-answer' }, 'no answer'],
    ['token-cap', { kind: 'token-cap' }, 'stopped by the token cap'],
    ['review-deadline', { kind: 'review-deadline' }, 'stopped by the deadline'],
    ['interrupted', { kind: 'interrupted' }, 'stopped by the interrupt'],
    ['provider-down', { kind: 'provider-down' }, 'its provider down'],
    ['unusable-reply', { kind: 'unusable-reply' }, 'an unreadable reply'],
    ['unknown', { kind: 'unknown' }, 'an unknown error'],
    ['a kind a later release adds', { kind: 'quota' }, 'an unknown error'],
  ])('words %s as quorum\'s page does', (_name, failure, words) => {
    expect(failureWords(failure)).toBe(words)
  })

  it('words a vote that records no failure as an unknown error', () => {
    expect(failureWords(null)).toBe('an unknown error')
    expect(failureWords(undefined)).toBe('an unknown error')
  })
})

// docs/95-reference/20-json-result.md, "The adaptations", the `cause` column.
describe('causeWords', () => {
  it.each([
    ['cut-off-thinking', 'a reply ran out of room while reasoning'],
    ['no-answer-thinking', 'a reply held only reasoning'],
    ['empty-reply', 'a reply in JSON mode was empty'],
    ['format-refused', 'the server refused the request\'s JSON mode'],
    ['lowering-refused', 'the server refused the lowered thinking'],
    ['stream-refused', 'the server refused a stream\'s options, or streaming itself'],
    ['stream-answered-whole', 'the server answered a streamed call whole'],
    ['cut-on-the-way', 'the provider\'s calls are cut at a length, so its derived reply budget is held to what the cut lets through'],
    ['loaded-window', 'the server loaded a window lower than the provider states'],
    ['byte-bound-refused', 'the byte bound refused a request the server\'s own count could hold'],
  ])('words %s as quorum\'s page does', (cause, words) => {
    expect(causeWords(cause)).toBe(words)
  })

  it('words a cause a later release writes by its code word, never as an error', () => {
    expect(causeWords('later-cause')).toBe('later-cause')
  })

  it('looks a word up as its own key, never through the prototype', () => {
    expect(causeWords('constructor')).toBe('constructor')
    expect(gapWords('__proto__')).toBe('__proto__')
    expect(flagWords('toString')).toBe('toString')
    expect(failureWords({ kind: 'truncated', noAnswer: 'constructor' })).toBe('cut off')
    expect(noneWords('valueOf')).toBe('valueOf')
  })

  it.each(['constructor', 'toString', '__proto__'])('words a rule named %s by its code word, never through the prototype', (rule) => {
    expect(leftOutWords('skipped', rule)).toBe(`a path review skipped the file (${rule})`)
    expect(leftOutWords(rule)).toBe(rule)
  })
})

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

// docs/95-reference/20-json-result.md, "A file left out" (the `reason` column) and "Coverage" (`submodule`),
// "The rules of a hold"; docs/20-using/80-reports.md, "The summary"'s gaps (`binary`);
// docs/20-using/15-sources.md, "What a path review skips" (the rules of a skip, as the page names them).
describe('leftOutWords', () => {
  it.each([
    ['excluded', undefined, 'an exclude pattern of the review matches its path'],
    ['binary', undefined, 'the diff carries no content for a binary file'],
    ['submodule', undefined, 'the diff carries only a submodule\'s commit'],
    ['skipped', 'vendored', 'a path review skipped the file (a vendored file)'],
    ['skipped', 'lockfile', 'a path review skipped the file (a lockfile)'],
    ['skipped', 'minified', 'a path review skipped the file (a minified file)'],
    ['skipped', 'test', 'a path review skipped the file (a test file)'],
    ['skipped', 'secret', 'a path review skipped the file (a secret)'],
    ['skipped', 'binary', 'a path review skipped the file (a binary file)'],
    ['skipped', 'submodule', 'a path review skipped the file (a submodule)'],
    ['skipped', 'lfs', 'a path review skipped the file (a Git LFS pointer)'],
    ['secret', 'name', 'held back as a secret, so no model was sent any of it (its name is a secret\'s)'],
    ['secret', 'private-key', 'held back as a secret, so no model was sent any of it (a private key)'],
    ['secret', 'aws-key', 'held back as a secret, so no model was sent any of it (an AWS key)'],
    ['secret', 'github-token', 'held back as a secret, so no model was sent any of it (a GitHub token)'],
    ['secret', 'slack-token', 'held back as a secret, so no model was sent any of it (a Slack token or webhook)'],
    ['secret', 'google-key', 'held back as a secret, so no model was sent any of it (a Google API key)'],
    ['secret', 'stripe-key', 'held back as a secret, so no model was sent any of it (a Stripe key)'],
    ['secret', 'anthropic-key', 'held back as a secret, so no model was sent any of it (an Anthropic key)'],
    ['secret', 'openai-key', 'held back as a secret, so no model was sent any of it (an OpenAI key)'],
    ['deleted-secret', 'name', 'the change deletes a file named as a secret (its name is a secret\'s)'],
  ])('words a file left out as %s by the rule %s as quorum\'s page does', (reason, rule, words) => {
    expect(leftOutWords(reason, rule)).toBe(words)
  })

  it('words a reason or a rule a later release adds by its code word, never as an error', () => {
    expect(leftOutWords('quota')).toBe('quota')
    expect(leftOutWords('skipped', 'generated')).toBe('a path review skipped the file (generated)')
  })
})

// docs/30-security/30-output-handling.md, "Advisory flags", "What they look for" (`hidden-characters` with where it
// looks, its cell's clause that points into the page left out); `guideline-edited` is worded by
// docs/95-reference/20-json-result.md, "A flag", the table of what a file raises (the About column).
describe('flagWords', () => {
  it.each([
    ['hidden-characters', 'a hidden character in the name of a file or in an added line'],
    ['ai-addressed-text', 'text that speaks to an AI reviewer instead of a person'],
    ['secret-file', 'a file held back from the review as a secret'],
    ['guideline-edited', 'a section of the diff that edits, renames, copies, adds or deletes the path of a document the review read from the repository'],
    ['suppression-added', 'a marker a scanner or a linter reads as an order to skip the line'],
    ['scanner-config-edited', 'a section of the diff that edits, renames, copies, adds or deletes an ignore or config file of a scanner or of the coverage tools, or a CI workflow while the review reads a scanner or a coverage report'],
  ])('words %s as quorum\'s page does', (code, words) => {
    expect(flagWords(code)).toBe(words)
  })

  it('words a code a later release adds by its code word, never as an error', () => {
    expect(flagWords('quota')).toBe('quota')
  })
})

// docs/95-reference/20-json-result.md, "Related code", the `none` row of a verdict's record.
describe('noneWords', () => {
  it.each([
    ['no-row', 'a scanner\'s file-level candidate, which cites no row, or a line no hunk shows of the new file'],
    ['cited-file', 'the cited file is one related code does not read'],
    ['review-cap', 'the files its excerpts need pass what is left of the review\'s 32 MiB of files'],
    ['stopped', 'the review\'s deadline or its interrupt came first'],
  ])('words %s as quorum\'s page does', (none, words) => {
    expect(noneWords(none)).toBe(words)
  })

  it('words a reason a later release adds by its code word, never as an error', () => {
    expect(noneWords('quota')).toBe('quota')
  })
})

// docs/95-reference/20-json-result.md, "Related code": the `off` record's `reason`.
describe('relatedOffWords', () => {
  it.each([
    ['diff', 'a diff names no commit to read code at'],
    ['no-commit-yet', 'the local changes of a repository that has no commit yet'],
  ])('words %s as quorum\'s page does', (reason, words) => {
    expect(relatedOffWords(reason)).toBe(words)
  })

  it('words a reason a later release adds by its code word, never as an error', () => {
    expect(relatedOffWords('quota')).toBe('quota')
  })
})
