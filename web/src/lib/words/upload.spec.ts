import type { UploadOutcome, UploadWords } from './upload'
import { describe, expect, it } from 'vitest'
import { archivedUpload, chooseUploadProject, lateUpload, makeCommand, readingWords, readNote, unknownUploadProject, uploadAnother, uploadingWords, uploadPage, uploadWords } from './upload'

const located = { project: { slug: 'example-project', name: 'Example project' }, gaps: 0 }
const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const security = { profile: 'security', kept: 3, new: 2, seen: 1, unreviewed: 4, discarded: 5 }
const review = { profile: 'code-review', kept: 0, new: 0, seen: 0, unreviewed: 0, discarded: 7 }

const newer = 'Stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.'
const unknown = 'Stored, not read: quorum 0.19.5 is a release this platform does not hold, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.'

const securityLine = { profile: 'security', kept: 3, words: '3 kept, 2 new · 1 seen before · 4 unreviewed · 5 discarded' }

describe('the upload page\'s words', () => {
  it('says the title, the lead, and the way CI sends a result with no upload, whose last three words are a link', () => {
    expect(uploadPage.title).toBe('Upload a result')
    expect(uploadPage.lead).toBe('Run quorum anywhere, then drop the file it wrote.')
    expect(`${uploadPage.ciBefore}${uploadPage.ciLink}.`).toBe('CI can send results with no upload: set it up.')
    expect(uploadPage.ciLink).toBe('set it up')
  })

  it('says the zone, its button and the select of a project', () => {
    expect([uploadPage.drop, uploadPage.choose, uploadPage.project]).toEqual(['Drop result.json here', 'Choose a file', 'Project'])
  })

  it('says how to make a result, with the command on two lines', () => {
    expect(uploadPage.makeOne).toBe('To make one')
    expect(uploadPage.commandName).toBe('The command')
    expect(makeCommand()).toBe('git diff origin/main...HEAD \\\n  | quorum -f json > result.json')
  })

  it('names the project\'s default branch in the command when the whole of it is a branch\'s own characters', () => {
    for (const branch of ['trunk', 'release/1.x', 'v2_0-rc.1', '1.x']) {
      expect(makeCommand(branch)).toBe(`git diff origin/${branch}...HEAD \\\n  | quorum -f json > result.json`)
    }
  })

  it('names main in place of a branch a shell would read as more than a name, since the line is pasted into one', () => {
    for (const branch of ['$(id)', 'main;id', 'a b', '-x', 'main\nid', 'main\n', '`id`', 'a|b', 'a&b', '', '../x', '/x', 'caf\u00E9']) {
      expect(makeCommand(branch), JSON.stringify(branch)).toBe('git diff origin/main...HEAD \\\n  | quorum -f json > result.json')
    }
  })

  it('says which releases are read, and what becomes of a newer one', () => {
    expect(readNote('0.18.0', '0.22.0')).toBe('A result quorum 0.18.0 to 0.22.x wrote is read. A newer release\'s is stored, and read once the platform is updated.')
  })

  it('says what an upload is doing, with the file\'s name and its size', () => {
    expect(readingWords('result.json')).toBe('Reading result.json…')
    expect(uploadingWords('1.2 MiB')).toBe('Uploading 1.2 MiB…')
  })
})

describe('uploadWords', () => {
  it.each<[string, UploadOutcome, UploadWords]>([
    ['read', {
      project: 'example-project',
      outcome: { ...located, status: 'read', duplicate: false, run: { number: 7, quorumVersion: '0.18.0', status: 'read', source: range, view: 'full' }, profiles: [security, review] },
    }, {
      title: 'Stored run #7 of example-project',
      source: 'range aaaaaaa...ccccccc, quorum 0.18.0, a full result.',
      profiles: [securityLine, { profile: 'code-review', kept: 0, words: '0 kept, 0 new · 0 seen before · 0 unreviewed · 7 discarded' }],
      link: 'Open run #7',
    }],
    ['read, as a public view', {
      project: 'example-project',
      outcome: { ...located, status: 'read', duplicate: false, run: { number: 1, quorumVersion: '0.18.0', status: 'read', source: { kind: 'diff' }, view: 'public' }, profiles: [security] },
    }, {
      title: 'Stored run #1 of example-project',
      source: 'a diff, quorum 0.18.0, a public view.',
      profiles: [securityLine],
      link: 'Open run #1',
    }],
    ['duplicate', {
      project: 'example-project',
      outcome: { ...located, status: 'duplicate', duplicate: true, run: { number: 4, quorumVersion: '0.18.0', status: 'read' }, profiles: [] },
    }, {
      title: 'This result is run #4 already: it was stored once, and nothing changed.',
      profiles: [],
      link: 'Open run #4',
    }],
    ['stored-unread newer', {
      project: 'example-project',
      outcome: { ...located, status: 'stored-unread', duplicate: false, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [], note: newer },
    }, { title: newer, profiles: [] }],
    ['stored-unread unknown', {
      project: 'example-project',
      outcome: { ...located, status: 'stored-unread', duplicate: false, run: { number: 6, quorumVersion: '0.19.5', status: 'stored-unread' }, profiles: [], note: unknown },
    }, { title: unknown, profiles: [] }],
  ])('words the outcome %s', (_name, outcome, words) => {
    expect(uploadWords(outcome)).toEqual(words)
  })

  it('writes a count that runs to thousands in groups', () => {
    const many = { profile: 'security', kept: 1204, new: 1000, seen: 204, unreviewed: 1500, discarded: 12000 }
    const words = uploadWords({
      project: 'example-project',
      outcome: { ...located, status: 'read', duplicate: false, run: { number: 7, quorumVersion: '0.18.0', status: 'read', source: { kind: 'diff' }, view: 'full' }, profiles: [many] },
    })

    expect(words.profiles[0]!.words).toBe('1,204 kept, 1,000 new · 204 seen before · 1,500 unreviewed · 12,000 discarded')
  })

  it('shows no words of its own for a stored-unread result the API sent no note with', () => {
    const words = uploadWords({
      project: 'example-project',
      outcome: { ...located, status: 'stored-unread', duplicate: false, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [] },
    })

    expect(words).toEqual({ profiles: [] })
  })

  it('words a duplicate of a run that was stored unread as the duplicate it is', () => {
    const words = uploadWords({
      project: 'example-project',
      outcome: { ...located, status: 'duplicate', duplicate: true, run: { number: 5, quorumVersion: '9.0.0', status: 'stored-unread' }, profiles: [] },
    })

    expect(words).toEqual({ title: 'This result is run #5 already: it was stored once, and nothing changed.', profiles: [], link: 'Open run #5' })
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

describe('lateUpload', () => {
  it('says a late answer after the project its upload was made to, and that the result is stored where there are no words', () => {
    expect(lateUpload('Payments', 'Refused: The file is not JSON.')).toBe('Upload to Payments: Refused: The file is not JSON.')
    expect(lateUpload('Payments')).toBe('Upload to Payments: Stored, not read.')
  })
})
