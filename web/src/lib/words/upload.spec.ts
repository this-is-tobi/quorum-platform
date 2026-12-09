import type { UploadOutcome, UploadWords } from './upload'
import { describe, expect, it } from 'vitest'
import { archivedUpload, chooseUploadProject, unknownUploadProject, uploadWords } from './upload'

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const security = { profile: 'security', kept: 3, new: 2, seen: 1, unreviewed: 4, discarded: 5 }
const review = { profile: 'code-review', kept: 0, new: 0, seen: 0, unreviewed: 0, discarded: 7 }

const newer = 'Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.19.0. It is read once the platform is updated.'
const unknown = 'Stored, not read: quorum 0.19.0 is a release this platform does not hold, which reads 0.18.0 to 0.20.0. It is read once the platform is updated.'

describe('uploadWords', () => {
  it.each<[string, UploadOutcome, UploadWords]>([
    ['read', {
      project: 'example-project',
      outcome: { status: 'read', duplicate: false, run: { number: 7, quorumVersion: '0.18.0', status: 'read', source: range, view: 'full' }, profiles: [security, review] },
    }, {
      lines: [
        'Stored run #7 of example-project: range aaaaaaa...ccccccc, quorum 0.18.0, a full result.',
        'security: 3 kept (2 new, 1 seen before) · 4 unreviewed · 5 discarded',
        'code-review: 0 kept (0 new, 0 seen before) · 0 unreviewed · 7 discarded',
      ],
      link: 'Open run #7',
    }],
    ['read, as a public view', {
      project: 'example-project',
      outcome: { status: 'read', duplicate: false, run: { number: 1, quorumVersion: '0.18.0', status: 'read', source: { kind: 'diff' }, view: 'public' }, profiles: [security] },
    }, {
      lines: [
        'Stored run #1 of example-project: a diff, quorum 0.18.0, a public view.',
        'security: 3 kept (2 new, 1 seen before) · 4 unreviewed · 5 discarded',
      ],
      link: 'Open run #1',
    }],
    ['duplicate', {
      project: 'example-project',
      outcome: { status: 'duplicate', duplicate: true, run: { number: 4, quorumVersion: '0.18.0', status: 'read' }, profiles: [] },
    }, {
      lines: ['This result is run #4 already: it was stored once, and nothing changed.'],
    }],
    ['stored-unread newer', {
      project: 'example-project',
      outcome: { status: 'stored-unread', duplicate: false, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [], note: newer },
    }, { lines: [newer] }],
    ['stored-unread unknown', {
      project: 'example-project',
      outcome: { status: 'stored-unread', duplicate: false, run: { number: 6, quorumVersion: '0.19.0', status: 'stored-unread' }, profiles: [], note: unknown },
    }, { lines: [unknown] }],
  ])('words the outcome %s', (_name, outcome, words) => {
    expect(uploadWords(outcome)).toEqual(words)
  })

  it('shows no words of its own for a stored-unread result the API sent no note with', () => {
    const words = uploadWords({
      project: 'example-project',
      outcome: { status: 'stored-unread', duplicate: false, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [] },
    })

    expect(words).toEqual({ lines: [] })
  })

  it('words a duplicate of a run that was stored unread as the duplicate it is', () => {
    const words = uploadWords({
      project: 'example-project',
      outcome: { status: 'duplicate', duplicate: true, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [] },
    })

    expect(words).toEqual({ lines: ['This result is run #5 already: it was stored once, and nothing changed.'] })
  })
})

describe('unknownUploadProject', () => {
  it('says the project of the address is not one to upload to, and where to choose', () => {
    expect(unknownUploadProject('ghost')).toBe('No such project: ghost is not one you can upload to.')
    expect(chooseUploadProject).toBe('Choose a project')
  })

  it('draws the slug as the text it is, hidden characters made visible', () => {
    expect(unknownUploadProject(`gh${String.fromCharCode(0x202E)}ost`)).toBe('No such project: gh<U+202E>ost is not one you can upload to.')
  })
})

describe('archivedUpload', () => {
  it('says the project takes no new result', () => {
    expect(archivedUpload('Acme web')).toBe('Acme web is archived: it takes no new result.')
  })

  it('draws the name as the text it is, hidden characters made visible', () => {
    expect(archivedUpload(`Ac${String.fromCharCode(0x202E)}me`)).toBe('Ac<U+202E>me is archived: it takes no new result.')
  })
})
