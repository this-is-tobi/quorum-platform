import type { UploadOutcome, UploadWords } from './upload'
import { describe, expect, it } from 'vitest'
import { archivedUpload, chooseUploadProject, unknownUploadProject, uploadAnother, uploadWords } from './upload'

const located = { project: { slug: 'example-project', name: 'Example project' }, gaps: 0 }
const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const security = { profile: 'security', kept: 3, new: 2, seen: 1, unreviewed: 4, discarded: 5 }
const review = { profile: 'code-review', kept: 0, new: 0, seen: 0, unreviewed: 0, discarded: 7 }

const newer = 'Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.'
const unknown = 'Stored, not read: quorum 0.19.5 is a release this platform does not hold, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.'

describe('uploadWords', () => {
  it.each<[string, UploadOutcome, UploadWords]>([
    ['read', {
      project: 'example-project',
      outcome: { ...located, status: 'read', duplicate: false, run: { number: 7, quorumVersion: '0.18.0', status: 'read', source: range, view: 'full' }, profiles: [security, review] },
    }, {
      title: 'Stored run #7 of example-project',
      lines: [
        'range aaaaaaa...ccccccc, quorum 0.18.0, a full result.',
        'security: 3 kept (2 new, 1 seen before) · 4 unreviewed · 5 discarded',
        'code-review: 0 kept (0 new, 0 seen before) · 0 unreviewed · 7 discarded',
      ],
      link: 'Open run #7',
    }],
    ['read, as a public view', {
      project: 'example-project',
      outcome: { ...located, status: 'read', duplicate: false, run: { number: 1, quorumVersion: '0.18.0', status: 'read', source: { kind: 'diff' }, view: 'public' }, profiles: [security] },
    }, {
      title: 'Stored run #1 of example-project',
      lines: [
        'a diff, quorum 0.18.0, a public view.',
        'security: 3 kept (2 new, 1 seen before) · 4 unreviewed · 5 discarded',
      ],
      link: 'Open run #1',
    }],
    ['duplicate', {
      project: 'example-project',
      outcome: { ...located, status: 'duplicate', duplicate: true, run: { number: 4, quorumVersion: '0.18.0', status: 'read' }, profiles: [] },
    }, {
      title: 'This result is run #4 already: it was stored once, and nothing changed.',
      lines: [],
      link: 'Open run #4',
    }],
    ['stored-unread newer', {
      project: 'example-project',
      outcome: { ...located, status: 'stored-unread', duplicate: false, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [], note: newer },
    }, { title: newer, lines: [] }],
    ['stored-unread unknown', {
      project: 'example-project',
      outcome: { ...located, status: 'stored-unread', duplicate: false, run: { number: 6, quorumVersion: '0.19.5', status: 'stored-unread' }, profiles: [], note: unknown },
    }, { title: unknown, lines: [] }],
  ])('words the outcome %s', (_name, outcome, words) => {
    expect(uploadWords(outcome)).toEqual(words)
  })

  it('shows no words of its own for a stored-unread result the API sent no note with', () => {
    const words = uploadWords({
      project: 'example-project',
      outcome: { ...located, status: 'stored-unread', duplicate: false, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [] },
    })

    expect(words).toEqual({ lines: [] })
  })

  it('words a duplicate of a run that was stored unread as the duplicate it is', () => {
    const words = uploadWords({
      project: 'example-project',
      outcome: { ...located, status: 'duplicate', duplicate: true, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [] },
    })

    expect(words).toEqual({ title: 'This result is run #5 already: it was stored once, and nothing changed.', lines: [], link: 'Open run #5' })
  })

  it('names the project by the name it is given, and by its slug when none is', () => {
    const outcome: UploadOutcome = {
      project: 'acme-payments',
      outcome: { ...located, status: 'read', duplicate: false, run: { number: 7, quorumVersion: '0.18.0', status: 'read', source: { kind: 'diff' }, view: 'full' }, profiles: [] },
    }

    expect(uploadWords(outcome, 'Acme payments').title).toBe('Stored run #7 of Acme payments')
    expect(uploadWords(outcome).title).toBe('Stored run #7 of acme-payments')
  })

  it('words the button that brings the zone back', () => {
    expect(uploadAnother).toBe('Upload another')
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
