import type { components } from '~/types/api'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { coverageLine, coverageWords, profileColumns, runPage, runWords } from './run'

type Run = components['schemas']['RunView']

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const context = { quorum: { first: '0.18.0', last: '0.22.0' } }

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

const claims = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: '.github/workflows/quorum.yml', ref: 'refs/heads/main', event: 'push', commit: 'd'.repeat(40), runId: 1234, runAttempt: 1 }
// A run not read holds what a read one would draw, so that a test sees it drawn should the words read it.
const unreadMeta = { incomplete: [{ profile: 'security', reason: 'quota' }], leftOut: [{ file: 'logo.png', reason: 'binary' }] }
const bare = { number: 2, provenance: 'upload' as const, uploadedBy: 'Ada', quorumVersion: '0.23.0', profiles: [{ profile: 'security', kept: 1, unreviewed: 0, discarded: 0, votes: 3 }], meta: unreadMeta, durationMs: 4200, receivedAt: '2026-11-30T10:12:00Z' }
const waiting = (extra: Partial<Run> = {}): Run => ({ ...bare, status: 'stored-unread', unread: { version: '0.23.0', newer: true, notReleased: false }, ...extra })
const refused = (extra: Partial<Run> = {}): Run => ({ ...bare, number: 5, quorumVersion: '0.22.0', status: 'refused', refusal: { code: 'upload.not-valid', title: 'The result is not one quorum 0.22.0 writes, at meta.profiles.' }, ...extra })
const kept = (...counts: number[]) => counts.map((count, index) => ({ profile: `p${index}`, kept: count, unreviewed: 0, discarded: 0, votes: 0 }))
const coverageOf = (part: number, excluded: number, unreviewed: number, gap: number) => ({ whole: 10, part, excluded, unreviewed, gap })
const fact = (words: ReturnType<typeof runWords>, label: string) => [...words.met, ...words.took].find(line => line.label === label)?.items

describe('the title of a run\'s page', () => {
  it('says how many findings a read run kept, over its profiles', () => {
    expect(runWords(full(), context).title).toBe('Run #3 kept 3 findings')
    expect(runWords(full({}, { profiles: kept(1, 0) }), context).title).toBe('Run #3 kept 1 finding')
    expect(runWords(full({}, { profiles: kept(0, 0) }), context).title).toBe('Run #3 kept no finding')
    expect(runWords(full({}, { profiles: [] }), context).title).toBe('Run #3 kept no finding')
    expect(runWords(full({}, { profiles: kept(1000, 204) }), context).title).toBe('Run #3 kept 1,204 findings')
  })

  it('says of a run not read that it is stored, or that it was refused', () => {
    expect(runWords(waiting(), context).title).toBe('Run #2 is stored, not read')
    expect(runWords(refused(), context).title).toBe('Run #5 was refused when read')
  })
})

describe('the line under a run\'s title', () => {
  it('says how long it took, the votes its panel cast and the files not reviewed whole', () => {
    expect(runWords(full({}, { files: coverageOf(1, 0, 1, 1) }), context).lead).toBe('It took 7m42s, the panel cast 19 votes, and 3 files were not reviewed whole.')
  })

  it('counts a file as not reviewed whole when it was read in part, left unreviewed or named by a gap', () => {
    for (const files of [coverageOf(1, 0, 0, 0), coverageOf(0, 0, 1, 0), coverageOf(0, 0, 0, 1)]) {
      expect(runWords(full({}, { files }), context).lead).toContain('1 file was not reviewed whole.')
    }
  })

  // What the operator left out is their choice and no gap: the page tells it under what it left out and in the coverage.
  it('counts no file the run left out by the operator\'s choice', () => {
    expect(runWords(full({}, { files: coverageOf(0, 5, 0, 0) }), context).lead).toBe('It took 7m42s, and the panel cast 19 votes.')
    expect(runWords(full({}, { files: coverageOf(1, 5, 1, 1) }), context).lead).toContain('and 3 files were not reviewed whole.')
  })

  it('says each part only when the result says it', () => {
    expect(runWords(full({}, { files: coverageOf(0, 0, 0, 0) }), context).lead).toBe('It took 7m42s, and the panel cast 19 votes.')
    expect(runWords(full(), context).lead).toBe('It took 7m42s, and the panel cast 19 votes.')
    expect(runWords(full({}, { durationMs: undefined, files: coverageOf(2, 0, 0, 0) }), context).lead).toBe('The panel cast 19 votes, and 2 files were not reviewed whole.')
    expect(runWords(full({}, { profiles: [] }), context).lead).toBe('It took 7m42s.')
    expect(runWords(full({}, { durationMs: undefined, profiles: [], files: coverageOf(1204, 0, 0, 0) }), context).lead).toBe('1,204 files were not reviewed whole.')
    expect(runWords(full({}, { durationMs: undefined, profiles: [] }), context).lead).toBeUndefined()
  })

  it('counts one vote and no vote in words', () => {
    expect(runWords(full({}, { profiles: [{ profile: 'security', kept: 1, unreviewed: 0, discarded: 0, votes: 1 }] }), context).lead).toContain('the panel cast 1 vote.')
    expect(runWords(full({}, { profiles: kept(0) }), context).lead).toContain('the panel cast no vote.')
  })

  it('says no vote of a public view, which holds none', () => {
    expect(runWords(full({}, { view: 'public', files: coverageOf(2, 0, 0, 0) }), context).lead).toBe('It took 7m42s, and 2 files were not reviewed whole.')
  })

  it('says why a stored run waits, as the platform says it, and compares no version itself', () => {
    const lead = (version: string, newer: boolean) => runWords(waiting({ quorumVersion: version, unread: { version, newer, notReleased: false } }), context).lead

    expect(lead('0.23.0', true)).toBe('quorum 0.23.0 is newer than this platform, which reads 0.18.0–0.22.x. It is read once the platform is updated.')
    expect(lead('0.19.5', false)).toBe('quorum 0.19.5 is a release this platform does not hold, which reads 0.18.0–0.22.x. It is read once the platform is updated.')
    // The words follow the field alone: a release that looks newer to a comparison, said not to be, is not one.
    expect(lead('0.23.0', false)).toContain('quorum 0.23.0 is a release this platform does not hold')
    expect(runWords(waiting({ unread: undefined }), context).lead).toContain('is a release this platform does not hold')
  })

  it('promises no update to read a pre-release or a build, and says to review again with a release', () => {
    for (const version of ['9.0.0-rc.1', '0.19.0-rc.1', '0.18.0+build.1']) {
      const run = waiting({ quorumVersion: version, unread: { version, newer: false, notReleased: true } })

      expect(runWords(run, context).lead).toBe(`quorum ${version} is not a release, and this platform reads releases only. The result is kept as it is: review again with a release to see its findings.`)
      expect(runWords(run, context).state).toEqual({ mark: 'unread', title: 'Not read', lines: ['this platform reads releases only'] })
      expect(runWords(run, context).stored.kept).toBe('every byte is kept, and can be downloaded')
    }
  })

  it('says of a refused run that its findings are counted nowhere', () => {
    expect(runWords(refused(), context).lead).toBe('Its findings are in no list and no count.')
  })
})

describe('the three boxes of a run', () => {
  it('says who sent it: the person who uploaded it, CI, or a runner', () => {
    expect(runWords(full(), context).sent).toBe('Uploaded by Ada')
    expect(runWords(full({}, { uploadedBy: '' }), context).sent).toBe('Uploaded')
    expect(runWords(full({}, { provenance: 'ci', uploadedBy: '', claims }), context).sent).toBe('Sent by CI')
    expect(runWords(full({}, { provenance: 'ci', uploadedBy: '' }), context).sent).toBe('Sent by CI')
    expect(runWords(full({}, { provenance: 'runner', uploadedBy: '' }), context).sent).toBe('Run by a runner')
    expect(runWords(refused(), context).sent).toBe('Uploaded by Ada')
  })

  it('says of the stored result its release, whether it is full or a public view, and its source', () => {
    expect(runWords(full(), context).stored).toEqual({ release: 'quorum 0.18.0, a full result', source: 'range aaaaaaa...ccccccc' })
    expect(runWords(full({}, { view: 'public' }), context).stored.release).toBe('quorum 0.18.0, a public view')
    expect(runWords(full({}, { source: undefined }), context).stored.source).toBe('a source this platform cannot describe')
  })

  it('says of a stored result that was not read that every byte is kept, and names no source it does not have', () => {
    expect(runWords(waiting(), context).stored).toEqual({ release: 'quorum 0.23.0', kept: 'every byte is kept, and can be downloaded' })
    expect(runWords(refused(), context).stored).toEqual({ release: 'quorum 0.22.0' })
    expect(runWords(refused({ source: range }), context).stored).toEqual({ release: 'quorum 0.22.0', source: 'range aaaaaaa...ccccccc' })
  })

  it('says a run read whole, with how long it took to read when the platform says', () => {
    expect(runWords(full(), context).state).toEqual({ mark: 'whole', title: 'Read whole', lines: ['in 1.5s'] })
    expect(runWords(full({}, { ingestMs: undefined }), context).state).toEqual({ mark: 'whole', title: 'Read whole', lines: [] })
    expect(runWords(full({ incomplete: undefined }), context).state.title).toBe('Read whole')
  })

  it('says a run read with gaps, how many, and what a gap is', () => {
    const gap = { profile: 'security', reason: 'token-cap' }

    expect(runWords(full({ incomplete: [gap, gap, gap] }), context).state).toEqual({ mark: 'gaps', title: 'Read, with 3 gaps', lines: ['in 1.5s', 'a gap is work the review could not finish'] })
    expect(runWords(full({ incomplete: [gap] }, { ingestMs: undefined }), context).state).toEqual({ mark: 'gaps', title: 'Read, with 1 gap', lines: ['a gap is work the review could not finish'] })
  })

  it('says of a run not read that it waits for an update, or why it was refused', () => {
    expect(runWords(waiting(), context).state).toEqual({ mark: 'unread', title: 'Not read yet', lines: ['it waits for an update of the platform'] })
    expect(runWords(refused(), context).state).toEqual({ mark: 'refused', title: 'Refused when read', lines: ['The result is not one quorum 0.22.0 writes, at meta.profiles.'] })
    expect(runWords(refused({ refusal: undefined }), context).state.lines).toEqual(['the platform has no reason of it'])
  })
})

describe('what each profile found', () => {
  it('words each profile with its stages and what recovery did', () => {
    expect(runWords(full(), context).profiles).toEqual([
      {
        profile: 'security',
        research: '2 parts · 7 listed',
        panel: '18 votes',
        kept: '2',
        keptCount: 2,
        discarded: '4',
        unreviewed: '1',
        stages: 'stages: research 1.2s · dedup 0.0s · panel 2.9s',
      },
      {
        profile: 'code-review',
        research: '1 part · 1 listed',
        panel: '1 vote',
        kept: '1',
        keptCount: 1,
        discarded: '0',
        unreviewed: '0',
        stages: 'stages: research 1.2s · dedup 0.0s · panel 2.9s',
        recovered: 'recovered: 1 part split into 3 pieces, 2 hunks unread',
      },
    ])
  })

  it('groups the counts in threes, as every full count is', () => {
    const words = runWords(full({
      profiles: { security: profileMeta({ parts: 1100, listed: 1204, panel: 6, capped: 0, saturated: 0 }, { recovery: { parts: 1001, pieces: 2002, saturated: 0, unreadHunks: 3003 } }) },
      calls: { local: { model: 'm', served: [], research: { calls: 99000, failed: { http: 1500 }, stopped: 0, retried: 2500 }, vote: { calls: 408, failed: {}, stopped: 0, retried: 0 } } },
      concurrency: { local: { limit: 'auto', start: 4, lowest: 2, highest: 8, cuts: 1024, headers: true } },
      relatedCode: { status: 'on', commit: 'd'.repeat(40), rules: 'e'.repeat(64), findings: 4096, given: 2048, excerpts: 1, bytes: 1, commentLines: 0 },
    }, { profiles: [{ profile: 'security', kept: 1204, unreviewed: 0, discarded: 0, votes: 98204 }] }), context)

    expect(words.profiles[0]).toMatchObject({ research: '1,100 parts · 1,204 listed', panel: '98,204 votes', kept: '1,204', keptCount: 1204, recovered: 'recovered: 1,001 parts split into 2,002 pieces, 3,003 hunks unread' })
    expect(fact(words, 'Calls')).toEqual([{ text: 'local: 99,408 calls, 1,500 failed, 2,500 retried' }])
    expect(fact(words, 'Lanes')).toEqual([{ text: 'local: from 4, between 2 and 8, 1,024 cuts' }])
    expect(fact(words, 'Related code')).toEqual([{ text: 'read at ddddddd, the merge base: 2,048 of 4,096 findings given some' }])
  })

  it('words a public view: the research and the panel withheld, the discarded read from the result', () => {
    const view = full({}, {
      view: 'public',
      profiles: [{ profile: 'code-review', kept: 1, unreviewed: 0, discarded: 4, votes: 3 }],
      meta: { view: 'public', profiles: { 'code-review': { discarded: 4, stages } }, incomplete: [], leftOut: [], flags: [], adaptations: [] },
    })

    expect(runWords(view, context).profiles).toEqual([{ profile: 'code-review', research: 'withheld', panel: 'withheld', kept: '1', keptCount: 1, discarded: '4', unreviewed: '0', stages: 'stages: research 1.2s · dedup 0.0s · panel 2.9s' }])
  })

  it('reads a profile a result names like an object\'s own key, never through its prototype', () => {
    const words = runWords(full({ profiles: {} }, { profiles: [{ profile: 'constructor', kept: 1, unreviewed: 0, discarded: 0, votes: 3 }] }), context)

    expect(words.profiles).toEqual([{ profile: 'constructor', research: '—', panel: '—', kept: '1', keptCount: 1, discarded: '0', unreviewed: '0' }])
  })

  it('has nothing to say of the profiles, what it met or what it took for a run not read', () => {
    for (const run of [waiting(), refused()]) {
      expect(runWords(run, context)).toMatchObject({ profiles: [], met: [], took: [] })
    }
  })
})

describe('what a run met and what it took', () => {
  const everything = {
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
  }

  it('lists what it met, then what it took, each in quorum\'s words and a path apart from them', () => {
    const words = runWords(full(everything), context)

    expect(words.met).toEqual([
      { label: 'Gaps', items: [{ text: 'security: a research reply was cut off at its limit for a piece that recovery could not split further', under: 'src/a.ts' }, { text: 'code-review: quota' }] },
      { label: 'Left out', items: [{ path: 'pnpm-lock.yaml', text: ': a path review skipped the file (a lockfile)' }, { path: 'logo.png', text: ': the diff carries no content for a binary file' }] },
      { label: 'Flags', items: [{ text: 'security: a hidden character in the name of a file or in an added line', under: 'src/b.ts:12' }, { text: 'a file held back from the review as a secret' }] },
      { label: 'Related code', items: [{ text: 'read at ddddddd, the merge base: 5 of 8 findings given some' }] },
    ])
    expect(words.took).toEqual([
      { label: 'Time', items: [{ text: 'started 05:04:05 on 2026-11-30 · took 7m42s' }] },
      { label: 'Tokens', items: [{ text: '5 in · 6 out' }] },
      { label: 'Calls', items: [{ text: 'local: 15 calls, 2 failed, 3 retried' }, { text: 'research: 1 call, 0 failed, 0 retried' }] },
      { label: 'Lanes', items: [{ text: 'local: from 4, between 2 and 8, 1 cut' }, { text: 'research: from 3, between 3 and 3, 0 cuts' }] },
      { label: 'Adapted', items: [{ text: 'local: thinking from high to low (a reply ran out of room while reasoning)' }, { text: 'research: window from 8192 to 4096 (later-cause)' }] },
    ])
  })

  it('says when it started and how long it took, each only when the result says it', () => {
    expect(fact(runWords(full({}, { durationMs: undefined }), context), 'Time')).toEqual([{ text: 'started 05:04:05 on 2026-11-30' }])
    expect(fact(runWords(full({}, { startedAt: undefined }), context), 'Time')).toEqual([{ text: 'took 7m42s' }])
    expect(fact(runWords(full({}, { startedAt: 'not a time' }), context), 'Time')).toEqual([{ text: 'took 7m42s' }])
    expect(fact(runWords(full({}, { startedAt: undefined, durationMs: undefined }), context), 'Time')).toBeUndefined()
  })

  it('words the time a run started in the browser\'s zone, and the date it falls on there', () => {
    process.env.TZ = 'Asia/Tokyo'

    expect(fact(runWords(full({}, { startedAt: '2026-11-30T20:04:05.000Z' }), context), 'Time')).toEqual([{ text: 'started 05:04:05 on 2026-12-01 · took 7m42s' }])
  })

  it('words the tokens with the cost when the result states one, and without it when it does not', () => {
    const tokens = (usage: object) => fact(runWords(full({ usage }), context), 'Tokens')

    expect(tokens({ inputTokens: 1234567, outputTokens: 89000, costUsd: 1.5 })).toEqual([{ text: '1,234,567 in · 89,000 out · $1.50' }])
    expect(tokens({ inputTokens: 1234567, outputTokens: 89000 })).toEqual([{ text: '1,234,567 in · 89,000 out' }])
    expect(tokens({ inputTokens: 10, outputTokens: 2, costUsd: 0.0042 })).toEqual([{ text: '10 in · 2 out · $0.0042' }])
    expect(fact(runWords(full(), context), 'Tokens')).toBeUndefined()
  })

  it('words the causes of quorum 0.19.0 and 0.20.0 as its page does, and the trained context a window was held to', () => {
    const words = runWords(full({
      adaptations: [
        { provider: 'local', setting: 'window', from: '32768', to: '8192', cause: 'loaded-window', trained: true },
        { provider: 'research', setting: 'window', from: '32768', to: '16384', cause: 'loaded-window' },
        { provider: 'local', setting: 'tokenCount', from: 'bytes', to: 'server', cause: 'byte-bound-refused' },
      ],
    }), context)

    expect(fact(words, 'Adapted')).toEqual([
      { text: 'local: window from 32768 to 8192, the model\'s trained context (the server loaded a window lower than the provider states)' },
      { text: 'research: window from 32768 to 16384 (the server loaded a window lower than the provider states)' },
      { text: 'local: tokenCount from bytes to server (the byte bound refused a request the server\'s own count could hold)' },
    ])
  })

  it('words related code that was off, and one finding read', () => {
    const off = runWords(full({ relatedCode: { status: 'off', reason: 'diff' } }), context)
    expect(fact(off, 'Related code')).toEqual([{ text: 'off: a diff names no commit to read code at' }])

    const local = runWords(full({ relatedCode: { status: 'on', commit: 'd'.repeat(40), rules: 'e'.repeat(64), findings: 1, given: 1, excerpts: 1, bytes: 1, commentLines: 0 } }, { source: { kind: 'local', head: 'f'.repeat(40), objectFormat: 'sha1' } }), context)
    expect(fact(local, 'Related code')).toEqual([{ text: 'read at ddddddd, HEAD: 1 of 1 finding given some' }])
  })

  it('says none for a list the result holds empty, and withheld for what a public view does not hold', () => {
    const words = runWords(full({}, { view: 'public' }), context)

    expect(words.met.map(line => [line.label, line.items])).toEqual([['Gaps', [{ text: 'none' }]], ['Left out', [{ text: 'none' }]], ['Flags', [{ text: 'none' }]]])
    expect(fact(words, 'Tokens')).toEqual([{ text: 'withheld from a public view' }])
    expect(fact(words, 'Calls')).toEqual([{ text: 'withheld from a public view' }])
    expect(fact(words, 'Adapted')).toEqual([{ text: 'none' }])
  })

  it('leaves out a line the result holds no field for', () => {
    const none = runWords(full({ adaptations: undefined, calls: undefined, incomplete: undefined, leftOut: undefined, flags: undefined }, { startedAt: undefined, durationMs: undefined }), context)

    expect(none.met).toEqual([])
    expect(none.took).toEqual([])
  })
})

describe('runPage', () => {
  it('names the actions and the parts of the page, and the state of a run the platform does not hold', () => {
    expect(runPage).toEqual({
      findings: 'Findings of this run',
      download: 'Download',
      stored: 'Stored',
      profiles: 'What each profile found',
      coverage: 'What it covered',
      met: 'What it met',
      took: 'What it took',
      loading: 'the run',
      noSuchRun: { title: 'No such run.', back: 'Back to the runs' },
    })
  })

  it('offers the findings of a read run alone, and the download of every run but a refused one', () => {
    expect(runWords(full(), context)).toMatchObject({ findings: true, download: true })
    expect(runWords(waiting(), context)).toMatchObject({ findings: false, download: true })
    expect(runWords(refused(), context)).toMatchObject({ findings: false, download: false })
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

  it('lists a file reviewed with nothing left of it that a gap of its profile names, once, under the first gap\'s reason', () => {
    const reviewed = (file: string) => ({ file, status: 'reviewed' })
    const words = coverageWords(full({
      profiles: {
        security: { coverage: ['src/a.ts', 'src/b.ts', 'src/c.ts', 'src/d.ts'].map(reviewed) },
        'code-review': { coverage: [reviewed('src/c.ts')] },
      },
      incomplete: [
        { profile: 'security', reason: 'token-cap', file: 'src/a.ts' },
        { profile: 'security', reason: 'reply-cut-off', file: 'src/b.ts' },
        { profile: 'security', reason: 'quota', file: 'src/b.ts' },
        // Another profile's gap names no file of this one.
        { profile: 'code-review', reason: 'quota', file: 'src/c.ts' },
        // A gap that names no file names none of them.
        { profile: 'security', reason: 'quota' },
      ],
    }, { files }))

    expect(words?.files.map(file => [file.file, file.words])).toEqual([
      ['src/a.ts', 'had a gap (the review\'s token cap stopped part of the profile\'s work) · security'],
      ['src/b.ts', 'had a gap (a research reply was cut off at its limit for a piece that recovery could not split further) · security'],
      ['src/c.ts', 'had a gap (quota) · code-review'],
    ])
  })

  it('lists a file by the first entry its coverage gives it, as the platform counts it', () => {
    const words = coverageWords(full({ profiles: { security: { coverage: [{ file: 'src/a.ts', status: 'reviewed' }, { file: 'src/a.ts', status: 'partial' }] } } }, { files }))

    expect(words?.files).toEqual([])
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
