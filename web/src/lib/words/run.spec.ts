import type { components } from '~/types/api'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { coverageLine, coverageWords, profileColumns, runPage, runTitle, runWords, storedReason } from './run'

type Run = components['schemas']['RunView']

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const context = { quorum: { first: '0.18.0', last: '0.21.1' } }

const stages = { research: 1200, dedup: 5, panel: 2900 }
const profileMeta = (research: object | undefined, extra: object = {}) => ({ ...research === undefined ? {} : { research }, stages, ...extra })

function full(meta: object = {}, extra: Partial<Run> = {}): Run {
  return {
    number: 3,
    provenance: 'upload',
    uploadedBy: 'Ada',
    source: range,
    quorumVersion: '0.18.0',
    view: 'full',
    status: 'read',
    profiles: [
      { profile: 'security', kept: 2, unreviewed: 1, discarded: 4, votes: 18 },
      { profile: 'code-review', kept: 1, unreviewed: 0, discarded: 0, votes: 1 },
    ],
    startedAt: '2026-11-30T10:04:05.000Z',
    durationMs: 462000,
    receivedAt: '2026-11-30T10:12:00Z',
    ingestMs: 1500,
    meta: {
      profiles: {
        security: profileMeta({ parts: 2, listed: 7, panel: 6, capped: 0, saturated: 0 }),
        'code-review': profileMeta({ parts: 1, listed: 1, panel: 1, capped: 0, saturated: 0 }, { recovery: { parts: 1, pieces: 3, saturated: 0, unreadHunks: 2 } }),
      },
      calls: {},
      incomplete: [],
      leftOut: [],
      flags: [],
      adaptations: [],
      ...meta,
    },
    ...extra,
  }
}

// The times a run starts at are the browser's, so that every spec of them fixes the zone.
const zone = process.env.TZ
beforeEach(() => {
  process.env.TZ = 'America/New_York'
})
afterEach(() => {
  if (zone === undefined) {
    delete process.env.TZ
  } else {
    process.env.TZ = zone
  }
})

describe('runWords', () => {
  it('words a full result: its head, when it ran, each profile with its stages and what recovery did, and the lines that are none', () => {
    const words = runWords(full(), context)

    expect(words.head).toBe('Run #3')
    expect(words.about).toBe('range aaaaaaa...ccccccc · quorum 0.18.0 · a full result · uploaded by Ada')
    expect(words.facts).toBe('security, code-review · started 05:04:05 on 2026-11-30 · took 7m42s · read in 1.5s')
    expect(words.profiles).toEqual([
      {
        profile: 'security',
        research: '2 parts · 7 listed',
        panel: '18 votes',
        kept: '2',
        discarded: '4',
        unreviewed: '1',
        stages: 'stages: research 1.2s · dedup 0.0s · panel 2.9s',
      },
      {
        profile: 'code-review',
        research: '1 part · 1 listed',
        panel: '1 vote',
        kept: '1',
        discarded: '0',
        unreviewed: '0',
        stages: 'stages: research 1.2s · dedup 0.0s · panel 2.9s',
        recovered: 'recovered: 1 part split into 3 pieces, 2 hunks unread',
      },
    ])
    expect(words.details).toEqual([
      { label: 'adapted', items: ['none'] },
      { label: 'calls', items: ['none'] },
      { label: 'gaps', items: ['none'] },
      { label: 'left out', items: ['none'] },
      { label: 'flags', items: ['none'] },
    ])
    expect(words.cards.map(card => card.title)).toEqual(['Gaps', 'Adapted', 'Tokens and calls', 'Left out', 'Flags'])
    expect(words.download).toBe(false)
  })

  it('groups the listed count of a research in threes, as every full count is', () => {
    const words = runWords(full({ profiles: { security: profileMeta({ parts: 2, listed: 1204, panel: 6, capped: 0, saturated: 0 }) } }), context)

    expect(words.profiles[0]!.research).toBe('2 parts · 1,204 listed')
  })

  it('words the time a run started in the browser\'s zone, and the date it falls on there', () => {
    process.env.TZ = 'Asia/Tokyo'

    expect(runWords(full({}, { startedAt: '2026-11-30T20:04:05.000Z' }), context).facts).toContain('started 05:04:05 on 2026-12-01')
    expect(runWords(full({}, { startedAt: 'not a time' }), context).facts).not.toContain('started')
  })

  it('words the tokens with the cost when the result states one, and without it when it does not', () => {
    const withCost = runWords(full({ usage: { inputTokens: 1234567, outputTokens: 89000, costUsd: 1.5 } }), context)
    const without = runWords(full({ usage: { inputTokens: 1234567, outputTokens: 89000 } }), context)
    const small = runWords(full({ usage: { inputTokens: 10, outputTokens: 2, costUsd: 0.0042 } }), context)

    expect(withCost.details.find(line => line.label === 'tokens')?.items).toEqual(['1,234,567 in · 89,000 out · $1.50'])
    expect(without.details.find(line => line.label === 'tokens')?.items).toEqual(['1,234,567 in · 89,000 out'])
    expect(small.details.find(line => line.label === 'tokens')?.items).toEqual(['10 in · 2 out · $0.0042'])
    expect(runWords(full(), context).details.some(line => line.label === 'tokens')).toBe(false)
  })

  it('words the causes of quorum 0.19.0 and 0.20.0 as its page does, and the trained context a window was held to', () => {
    const words = runWords(full({
      adaptations: [
        { provider: 'local', setting: 'window', from: '32768', to: '8192', cause: 'loaded-window', trained: true },
        { provider: 'research', setting: 'window', from: '32768', to: '16384', cause: 'loaded-window' },
        { provider: 'local', setting: 'tokenCount', from: 'bytes', to: 'server', cause: 'byte-bound-refused' },
      ],
    }), context)

    expect(words.details.find(line => line.label === 'adapted')?.items).toEqual([
      'local: window from 32768 to 8192, the model\'s trained context (the server loaded a window lower than the provider states)',
      'research: window from 32768 to 16384 (the server loaded a window lower than the provider states)',
      'local: tokenCount from bytes to server (the byte bound refused a request the server\'s own count could hold)',
    ])
  })

  it('words what adapted, the lanes, the calls, the gaps, what was left out, the flags and the related code, each in quorum\'s words', () => {
    const words = runWords(full({
      adaptations: [{ provider: 'local', setting: 'thinking', from: 'high', to: 'low', cause: 'cut-off-thinking' }, { provider: 'research', setting: 'window', from: '8192', to: '4096', cause: 'later-cause' }],
      concurrency: { local: { limit: 'auto', start: 4, lowest: 2, highest: 8, cuts: 1, headers: true }, research: { limit: 3, start: 3, lowest: 3, highest: 3, cuts: 0, headers: false } },
      usage: { inputTokens: 5, outputTokens: 6 },
      calls: {
        local: { model: 'm', served: [], research: { calls: 5, failed: { http: 1, timeout: 1 }, stopped: 0, retried: 2 }, vote: { calls: 10, failed: {}, stopped: 0, retried: 1 } },
        research: { model: 'm', served: [], vote: { calls: 1, failed: {}, stopped: 0, retried: 0 } },
      },
      incomplete: [{ profile: 'security', reason: 'reply-cut-off', file: 'src/a.ts', detail: 'x' }, { profile: 'code-review', reason: 'quota', detail: 'y' }],
      leftOut: [{ file: 'pnpm-lock.yaml', reason: 'skipped', rule: 'lockfile' }, { file: 'logo.png', reason: 'binary' }],
      flags: [{ code: 'hidden-characters', profile: 'security', file: 'src/b.ts', line: 12, detail: 'z' }, { code: 'secret-file', detail: 'w' }],
      relatedCode: { status: 'on', commit: 'd'.repeat(40), rules: 'e'.repeat(64), findings: 8, given: 5, excerpts: 9, bytes: 1, commentLines: 0 },
    }), context)

    expect(words.details).toEqual([
      { label: 'adapted', items: ['local: thinking from high to low (a reply ran out of room while reasoning)', 'research: window from 8192 to 4096 (later-cause)'] },
      { label: 'lanes', items: ['local: from 4, between 2 and 8, 1 cut', 'research: from 3, between 3 and 3, 0 cuts'] },
      { label: 'tokens', items: ['5 in · 6 out'] },
      { label: 'calls', items: ['local: 15 calls, 2 failed, 3 retried', 'research: 1 call, 0 failed, 0 retried'] },
      { label: 'gaps', items: ['security: a research reply was cut off at its limit for a piece that recovery could not split further · src/a.ts', 'code-review: quota'] },
      { label: 'left out', items: ['pnpm-lock.yaml: a path review skipped the file (a lockfile)', 'logo.png: the diff carries no content for a binary file'] },
      { label: 'flags', items: ['security: a hidden character in the name of a file or in an added line · src/b.ts:12', 'a file held back from the review as a secret'] },
      { label: 'related', items: ['read at ddddddd, the merge base: 5 of 8 findings given some'] },
    ])
  })

  it('words related code that was off, and one finding read', () => {
    const off = runWords(full({ relatedCode: { status: 'off', reason: 'diff' } }), context)
    expect(off.details.find(line => line.label === 'related')?.items).toEqual(['off: a diff names no commit to read code at'])

    const local = runWords(full({ relatedCode: { status: 'on', commit: 'd'.repeat(40), rules: 'e'.repeat(64), findings: 1, given: 1, excerpts: 1, bytes: 1, commentLines: 0 } }, { source: { kind: 'local', head: 'f'.repeat(40), objectFormat: 'sha1' } }), context)
    expect(local.details.find(line => line.label === 'related')?.items).toEqual(['read at ddddddd, HEAD: 1 of 1 finding given some'])
  })

  it('words a public view: the research withheld, the discarded read from the result, the tokens and the calls withheld', () => {
    const view = full({ view: 'public' }, {
      view: 'public',
      profiles: [{ profile: 'code-review', kept: 1, unreviewed: 0, discarded: 4, votes: 3 }],
      meta: { view: 'public', profiles: { 'code-review': { discarded: 4, stages } }, incomplete: [], leftOut: [], flags: [], adaptations: [] },
    })
    const words = runWords(view, context)

    expect(words.head).toBe('Run #3')
    expect(words.about).toBe('range aaaaaaa...ccccccc · quorum 0.18.0 · a public view · uploaded by Ada')
    expect(words.profiles).toEqual([{ profile: 'code-review', research: 'withheld', panel: 'withheld', kept: '1', discarded: '4', unreviewed: '0', stages: 'stages: research 1.2s · dedup 0.0s · panel 2.9s' }])
    expect(words.details).toEqual([
      { label: 'adapted', items: ['none'] },
      { label: 'tokens', items: ['withheld from a public view'] },
      { label: 'calls', items: ['withheld from a public view'] },
      { label: 'gaps', items: ['none'] },
      { label: 'left out', items: ['none'] },
      { label: 'flags', items: ['none'] },
    ])
  })

  it('leaves the provenance of a run whose CI claims it holds to the line the page draws under it', () => {
    const claims = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: '.github/workflows/quorum.yml', ref: 'refs/heads/main', event: 'push', commit: 'd'.repeat(40), runId: 1234, runAttempt: 1 }

    expect(runWords(full({}, { provenance: 'ci', uploadedBy: '', claims }), context).about).toBe('range aaaaaaa...ccccccc · quorum 0.18.0 · a full result')
    expect(runWords(full({}, { provenance: 'upload', claims }), context).about).toMatch(/ · uploaded by Ada$/)
  })

  it('names the provenance of a run and who uploaded it', () => {
    expect(runWords(full({}, { provenance: 'ci', uploadedBy: '' }), context).about).toMatch(/ · sent by CI$/)
    expect(runWords(full({}, { provenance: 'runner', uploadedBy: '' }), context).about).toMatch(/ · run by a runner$/)
    expect(runWords(full({}, { uploadedBy: '' }), context).about).toMatch(/ · uploaded$/)
  })

  it('reads a profile a result names like an object\'s own key, never through its prototype', () => {
    const words = runWords(full({ profiles: {} }, { profiles: [{ profile: 'constructor', kept: 1, unreviewed: 0, discarded: 0, votes: 3 }] }), context)

    expect(words.profiles).toEqual([{ profile: 'constructor', research: '—', panel: '—', kept: '1', discarded: '0', unreviewed: '0' }])
  })

  it('words a run stored and not read, newer than the platform, with its download', () => {
    const stored = runWords({ number: 2, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'stored-unread', unread: { version: '9.0.0', newer: true }, profiles: [], receivedAt: '2026-11-30T10:12:00Z' }, context)

    expect(stored.head).toBe('Run #2 · stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.21.1. It is read once the platform is updated.')
    expect(stored.download).toBe(true)
    expect(stored.profiles).toEqual([])
    expect(stored.details).toEqual([])
  })

  it('words why a stored run waits as the platform says it, and compares no version itself', () => {
    const base = { number: 2, provenance: 'upload' as const, uploadedBy: 'Ada', status: 'stored-unread' as const, profiles: [], receivedAt: '2026-11-30T10:12:00Z' }
    const unread = (version: string, newer: boolean) => ({ ...base, quorumVersion: version, unread: { version, newer } })

    expect(runWords(unread('0.19.0-rc.1', false), context).head).toBe('Run #2 · stored, not read: quorum 0.19.0-rc.1 is a release this platform does not hold, which reads 0.18.0 to 0.21.1. It is read once the platform is updated.')
    expect(runWords(unread('0.22.0', true), context).head).toContain('quorum 0.22.0 is newer than this platform')
    // The words follow the field alone: a release that looks newer to a comparison, said not to be, is not one.
    expect(runWords(unread('0.22.0', false), context).head).toContain('quorum 0.22.0 is a release this platform does not hold')
    expect(runWords({ ...base, quorumVersion: '0.22.0' }, context).head).toContain('is a release this platform does not hold')
  })

  it('words a run refused when it was read with the title of the problem, as it was sent', () => {
    const refused = runWords({ number: 5, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'refused', profiles: [], receivedAt: '2026-11-30T10:12:00Z', refusal: { code: 'upload.not-valid', title: 'The result is not one quorum 9.0.0 writes, at meta.profiles.' } }, context)

    expect(refused.head).toBe('Run #5 · refused when read: The result is not one quorum 9.0.0 writes, at meta.profiles.')
    expect(refused.download).toBe(false)
  })

  it('leaves out a line the result holds no field for, and says none for one it holds empty', () => {
    const bare = runWords(full({ adaptations: undefined, calls: undefined, incomplete: undefined, leftOut: undefined, flags: undefined }), context)

    expect(bare.details).toEqual([])
    expect(bare.cards).toEqual([])
  })

  it('groups the lines into cards in the order the page draws them, the tokens and the calls in one', () => {
    const words = runWords(full({ usage: { inputTokens: 5, outputTokens: 6 }, relatedCode: { status: 'off', reason: 'diff' }, calls: { local: { model: 'm', served: [], vote: { calls: 1, failed: {}, stopped: 0, retried: 0 } } } }), context)

    expect(words.cards.map(card => [card.title, card.lines.map(line => line.label)])).toEqual([
      ['Gaps', ['gaps']],
      ['Adapted', ['adapted']],
      ['Tokens and calls', ['tokens', 'calls']],
      ['Left out', ['left out']],
      ['Flags', ['flags']],
      ['Related', ['related']],
    ])
  })
})

describe('runPage', () => {
  it('titles the page with the run\'s number', () => {
    expect(runTitle(16)).toBe('Run #16')
  })

  it('names the actions and the cards of the page, and the state of a run the platform does not hold', () => {
    expect(runPage).toEqual({
      findings: 'Open its findings',
      download: 'Download the result',
      profiles: 'Profiles',
      coverage: 'Coverage',
      loading: 'the run',
      noSuchRun: { title: 'No such run.', back: 'Back to the runs' },
    })
  })
})

describe('profileColumns', () => {
  it('names the columns of the profiles\' table', () => {
    expect(profileColumns).toEqual({ profile: 'Profile', research: 'Research', panel: 'Panel', kept: 'Kept', discarded: 'Discarded', unreviewed: 'Unreviewed' })
  })
})

describe('coverageLine', () => {
  it('words how many files were reviewed whole, in part and left', () => {
    expect(coverageLine(41, 38, 2, 1)).toBe('41 files: 38 reviewed whole · 2 in part · 1 left')
    expect(coverageLine(1, 1, 0, 0)).toBe('1 file: 1 reviewed whole · 0 in part · 0 left')
    expect(coverageLine(1204, 1000, 100, 104)).toBe('1,204 files: 1,000 reviewed whole · 100 in part · 104 left')
  })
})

describe('coverageWords', () => {
  const files = { whole: 38, part: 2, excluded: 1, unreviewed: 0, gap: 0 }
  const coverage = [
    { file: 'src/a.ts', status: 'reviewed' },
    { file: 'src/io/legacy.ts', status: 'partial', reason: 'token-cap' },
    { file: 'src/b.ts', status: 'reviewed', left: [{ start: 1, end: 4, reason: 'token-cap' }] },
    { file: 'docs/notes.md', status: 'excluded', reason: 'skipped' },
    { file: 'src/c.ts', status: 'unreviewed' },
  ]

  it('counts the files by what the platform says, and names each one not reviewed whole as the result lists it', () => {
    const words = coverageWords(full({ profiles: { security: { coverage }, 'code-review': { coverage: [coverage[1]] } }, leftOut: [{ file: 'docs/notes.md', reason: 'skipped', rule: 'lockfile' }] }, { files }))

    expect(words?.line).toBe('41 files: 38 reviewed whole · 2 in part · 1 left')
    expect(words?.bar).toEqual({ whole: 38, part: 2, left: 1 })
    expect(words?.files.map(file => [file.file, file.words])).toEqual([
      ['src/io/legacy.ts', 'reviewed in part (the review\'s token cap stopped part of the profile\'s work) · security'],
      ['src/b.ts', 'reviewed in part · security'],
      ['docs/notes.md', 'excluded (a path review skipped the file (a lockfile)) · security'],
      ['src/c.ts', 'not reviewed · security'],
      ['src/io/legacy.ts', 'reviewed in part (the review\'s token cap stopped part of the profile\'s work) · code-review'],
    ])
  })

  it('counts a file left to a gap as left, says none for a run that covered no file, and nothing for a run not read', () => {
    expect(coverageWords(full({}, { files: { whole: 3, part: 0, excluded: 0, unreviewed: 1, gap: 2 } }))?.line).toBe('6 files: 3 reviewed whole · 0 in part · 3 left')
    expect(coverageWords(full({}, { files: { whole: 0, part: 0, excluded: 0, unreviewed: 0, gap: 0 } }))?.line).toBe('none')
    expect(coverageWords(full())).toBeUndefined()
  })

  it('reads a coverage a result names like an object\'s own key, never through its prototype', () => {
    const words = coverageWords(full({ profiles: {} }, { profiles: [{ profile: 'constructor', kept: 0, unreviewed: 0, discarded: 0, votes: 0 }], files }))

    expect(words?.files).toEqual([])
  })
})

describe('storedReason', () => {
  it('says why a run was stored and not read, after its quorum version', () => {
    expect(storedReason(true)).toBe('is newer than this platform')
    expect(storedReason(false)).toBe('is a release this platform does not hold')
  })
})
