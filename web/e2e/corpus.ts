import { readFileSync } from 'node:fs'
import { root } from './server'

/** One input of the XSS corpus: what a result's text could be made to say to a page. */
export interface CorpusInput {
  name: string
  input: string
}

/** One vector of quorum's inert-text vectors, which the end-to-end suite reads as the Go side does. */
export interface Vector {
  name: string
  input: string
  wellFormed: boolean
  showHidden: string
}

/** A JSON file of the repository, read as the caller says its shape is. */
function read<T>(path: string): T {
  return JSON.parse(readFileSync(`${root}${path}`, 'utf8'))
}

/**
 * The XSS corpus, from the one file that `gen-hostile` reads as well to write `hostile.json`, the result
 * these inputs travel in: a list kept in two places would drift.
 */
export const corpus = read<{ format: string, inputs: CorpusInput[] }>('internal/ingest/testdata/xss-corpus.json')

/** The first release the platform holds, whose vectors `hostile.json` is made of. */
const release = read<{ versions: Array<{ version: string }> }>('internal/contracts/quorum/manifest.json').versions[0]!.version

/** The vendored inert-text vectors of the first held release, whose `format` the spec checks before it reads them. */
export const vectors = read<{ format: string, vectors: Vector[] }>(`internal/contracts/quorum/${release}/inert-text.vectors.json`)
