import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { runRowWords, runWords, storedReason } from './run'

type Run = components['schemas']['RunView']
type Row = components['schemas']['RunRow']

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const context = { project: 'example-project', quorum: { first: '0.18.0', last: '0.19.0' } }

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

describe('runWords', () => {
  it('words a full result: its head, when it ran, each profile with its stages and what recovery did, and the lines that are none', () => {
    const words = runWords(full(), context)

    expect(words.head).toBe('Run #3 · example-project · range aaaaaaa...ccccccc · quorum 0.18.0 · a full result · uploaded by Ada')
    expect(words.facts).toBe('security, code-review · started 10:04:05 UTC on 2026-11-30 · took 7m42s · read in 1.5s')
    expect(words.profiles).toEqual([
      {
        line: 'security  research 2 parts · 7 findings listed · panel 18 votes · 2 kept, 4 discarded, 1 unreviewed',
        stages: 'stages: research 1.2s · dedup 0.0s · panel 2.9s',
      },
      {
        line: 'code-review  research 1 part · 1 finding listed · panel 1 vote · 1 kept, 0 discarded, 0 unreviewed',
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
    expect(words.download).toBe(false)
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

    expect(words.head).toBe('Run #3 · example-project · range aaaaaaa...ccccccc · quorum 0.18.0 · a public view · uploaded by Ada')
    expect(words.profiles).toEqual([{ line: 'code-review  research withheld from a public view · 1 kept, 4 discarded, 0 unreviewed', stages: 'stages: research 1.2s · dedup 0.0s · panel 2.9s' }])
    expect(words.details).toEqual([
      { label: 'adapted', items: ['none'] },
      { label: 'tokens', items: ['withheld from a public view'] },
      { label: 'calls', items: ['withheld from a public view'] },
      { label: 'gaps', items: ['none'] },
      { label: 'left out', items: ['none'] },
      { label: 'flags', items: ['none'] },
    ])
  })

  it('names the provenance of a run and who uploaded it', () => {
    expect(runWords(full({}, { provenance: 'ci', uploadedBy: '' }), context).head).toMatch(/ · sent by CI$/)
    expect(runWords(full({}, { provenance: 'runner', uploadedBy: '' }), context).head).toMatch(/ · run by a runner$/)
    expect(runWords(full({}, { uploadedBy: '' }), context).head).toMatch(/ · uploaded$/)
  })

  it('reads a profile a result names like an object\'s own key, never through its prototype', () => {
    const words = runWords(full({ profiles: {} }, { profiles: [{ profile: 'constructor', kept: 1, unreviewed: 0, discarded: 0, votes: 3 }] }), context)

    expect(words.profiles).toEqual([{ line: 'constructor · 1 kept, 0 discarded, 0 unreviewed' }])
  })

  it('words a run stored and not read, newer than the platform, with its download', () => {
    const stored = runWords({ number: 2, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'stored-unread', profiles: [], receivedAt: '2026-11-30T10:12:00Z' }, context)

    expect(stored.head).toBe('Run #2 · stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.19.0. It is read once the platform is updated.')
    expect(stored.download).toBe(true)
    expect(stored.profiles).toEqual([])
    expect(stored.details).toEqual([])
  })

  it('words a stored run of a release the platform does not hold, which is not one newer than the last', () => {
    const base = { number: 2, provenance: 'upload' as const, uploadedBy: 'Ada', status: 'stored-unread' as const, profiles: [], receivedAt: '2026-11-30T10:12:00Z' }
    const wide = { project: 'example-project', quorum: { first: '0.18.0', last: '0.20.0' } }

    expect(runWords({ ...base, quorumVersion: '0.19.0-rc.1' }, wide).head).toBe('Run #2 · stored, not read: quorum 0.19.0-rc.1 is a release this platform does not hold, which reads 0.18.0 to 0.20.0. It is read once the platform is updated.')
    expect(runWords({ ...base, quorumVersion: '0.21.0' }, wide).head).toContain('quorum 0.21.0 is newer than this platform')
    expect(runWords({ ...base, quorumVersion: '0.19.0' }, wide).head).toContain('quorum 0.19.0 is a release this platform does not hold')
    expect(runWords({ ...base, quorumVersion: '0.21.0+build' }, wide).head).toContain('is a release this platform does not hold')
  })

  it('words a run refused when it was read with the title of the problem, as it was sent', () => {
    const refused = runWords({ number: 5, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'refused', profiles: [], receivedAt: '2026-11-30T10:12:00Z', refusal: { code: 'upload.not-valid', title: 'The result is not one quorum 9.0.0 writes, at meta.profiles.' } }, context)

    expect(refused.head).toBe('Run #5 · refused when read: The result is not one quorum 9.0.0 writes, at meta.profiles.')
    expect(refused.download).toBe(false)
  })

  it('leaves out a line the result holds no field for, and says none for one it holds empty', () => {
    const bare = runWords(full({ adaptations: undefined, calls: undefined, incomplete: undefined, leftOut: undefined, flags: undefined }), context)

    expect(bare.details).toEqual([])
  })
})

describe('runRowWords', () => {
  const row = (extra: Partial<Row> = {}): Row => ({ number: 4, source: range, quorumVersion: '0.18.0', view: 'full', status: 'read', receivedAt: '2026-11-30T10:12:00Z', kept: 3, ...extra })
  const now = new Date('2026-11-30T12:12:00Z')

  it('words a run as the list shows it: its number, source, release, when it was received and how many it kept', () => {
    expect(runRowWords(row(), now)).toBe('Run #4 · range aaaaaaa...ccccccc · quorum 0.18.0 · 2h ago · 3 kept')
  })

  it('ends a run that was stored and not read with that, and one that was refused with that', () => {
    expect(runRowWords(row({ status: 'stored-unread', source: undefined, view: undefined, kept: 0, quorumVersion: '9.0.0' }), now)).toBe('Run #4 · quorum 9.0.0 · 2h ago · 0 kept · stored, not read')
    expect(runRowWords(row({ status: 'refused' }), now)).toBe('Run #4 · range aaaaaaa...ccccccc · quorum 0.18.0 · 2h ago · 3 kept · refused when read')
  })

  it('says why a run was stored and not read, after its quorum version', () => {
    expect(storedReason(true)).toBe('is newer than this platform')
    expect(storedReason(false)).toBe('is a release this platform does not hold')
  })
})
