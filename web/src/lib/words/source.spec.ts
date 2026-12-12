import type { Source } from './source'
import { describe, expect, it } from 'vitest'
import { provenanceOf, sourceWords } from './source'

const full = (letter: string) => letter.repeat(40)
const objectFormat = 'sha1'

describe('sourceWords', () => {
  it.each<[string, Source, string]>([
    ['diff', { kind: 'diff' }, 'a diff'],
    ['range', { kind: 'range', base: full('a'), mergeBase: full('b'), head: full('c'), objectFormat }, 'range aaaaaaa...ccccccc'],
    ['local, with a commit', { kind: 'local', head: full('d'), objectFormat }, 'local changes at ddddddd'],
    ['local, before a first commit', { kind: 'local', head: null, objectFormat }, 'local changes before a first commit'],
    ['staged, with a commit', { kind: 'staged', head: full('e'), objectFormat }, 'staged changes at eeeeeee'],
    ['staged, before a first commit', { kind: 'staged', head: null, objectFormat }, 'staged changes before a first commit'],
    ['paths, one', { kind: 'paths', commit: full('f'), paths: ['.'], skips: true, objectFormat }, '1 path at fffffff'],
    ['paths, several', { kind: 'paths', commit: full('f'), paths: ['src', 'docs', 'web'], skips: false, objectFormat }, '3 paths at fffffff'],
  ])('words a %s source', (_name, source, words) => {
    expect(sourceWords(source)).toBe(words)
  })

  it('words a kind a later release adds as a source it cannot describe, never an error', () => {
    expect(sourceWords({ kind: 'image', digest: 'sha256:abc' })).toBe('a source this platform cannot describe')
  })

  it('words the empty source of a run nothing was read of as a source it cannot describe', () => {
    expect(sourceWords({})).toBe('a source this platform cannot describe')
  })
})

describe('provenanceOf', () => {
  it.each<[string, Parameters<typeof provenanceOf>[0], string]>([
    ['an upload by a person', { provenance: 'upload', uploadedBy: 'Ada' }, 'uploaded by Ada'],
    ['an upload that names no one', { provenance: 'upload', uploadedBy: '' }, 'uploaded'],
    ['a CI job\'s submission, which names no person', { provenance: 'ci', uploadedBy: '' }, 'sent by CI'],
    ['a runner\'s run', { provenance: 'runner', uploadedBy: '' }, 'run by a runner'],
  ])('words %s', (_name, run, words) => {
    expect(provenanceOf(run)).toBe(words)
  })

  it('words a provenance a later platform adds as it is written, never as a key of the table\'s prototype', () => {
    expect(provenanceOf({ provenance: 'constructor' as 'upload', uploadedBy: '' })).toBe('constructor')
  })
})
