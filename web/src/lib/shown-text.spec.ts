/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { shownText } from './shown-text'

interface Vector {
  name: string
  input: string
  wellFormed: boolean
  showHidden: string
}

interface Vectors {
  format: string
  hiddenClass: string
  vectors: Vector[]
}

const contracts = resolve(import.meta.dirname, '../../../internal/contracts/quorum')

function read<T>(path: string): T {
  return JSON.parse(readFileSync(resolve(contracts, path), 'utf8')) as T
}

const manifest = read<{ versions: { version: string }[] }>('manifest.json')

describe('shownText', () => {
  it('holds every release the manifest lists', () => {
    expect(manifest.versions.length).toBeGreaterThan(0)
  })

  for (const { version } of manifest.versions) {
    const file = read<Vectors>(`${version}/inert-text.vectors.json`)

    describe(`quorum ${version}'s vectors`, () => {
      it('are of the format this reads, with the class this draws', () => {
        expect(file.format).toBe('quorum-inert-text/1')
        expect(file.hiddenClass).toBe(String.raw`\p{Cc}\p{Cf}\p{Cs}\p{Default_Ignorable_Code_Point}\p{Zl}\p{Zp}`)
      })

      // The vectors whose input is not well formed are kept: a browser's strings hold lone
      // surrogates, which the end-to-end suite, whose texts pass through Go and PostgreSQL, never sees.
      it.each(file.vectors)(`$name: shows what quorum ${version} shows`, ({ input, showHidden }) => {
        expect(shownText(input)).toBe(showHidden)
      })
    })
  }

  it('draws a character past the first plane with all its digits, in upper case', () => {
    expect(shownText(`a${String.fromCodePoint(0xE0041)}b`)).toBe('a<U+E0041>b')
    expect(shownText(String.fromCharCode(0x202E))).toBe('<U+202E>')
  })

  it('draws U+0000 and the eight characters PF4 has the reader write for it alike', () => {
    expect(shownText(String.fromCharCode(0))).toBe('<U+0000>')
    expect(shownText('<U+0000>')).toBe('<U+0000>')
  })

  it('leaves what is shown as it is, so that showing it twice changes nothing', () => {
    const once = shownText(`x${String.fromCharCode(0x202E)}y${String.fromCharCode(7)}`)

    expect(shownText(once)).toBe(once)
  })
})
