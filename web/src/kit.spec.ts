// @vitest-environment node
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

// Knip takes each folder of the kit by its index (`knip.config.ts`), so it does not report a folder that nothing imports:
// this does. A folder that only an unused folder imports is unused too.

const srcDir = fileURLToPath(new URL('.', import.meta.url))
const kitDir = join(srcDir, 'components', 'ui')

function sources(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) {
      return path === kitDir ? [] : sources(path)
    }
    return /\.(?:vue|ts)$/.test(entry.name) && !/\.(?:spec|d)\.ts$/.test(entry.name) ? [path] : []
  })
}

const imported = (files: string[]) => files.flatMap(path => Array.from(readFileSync(path, 'utf8').matchAll(/'~\/components\/ui\/([a-z-]+)'/g), match => match[1]!))

describe('the kit', () => {
  it('has no folder that nothing imports', () => {
    const folders = readdirSync(kitDir, { withFileTypes: true }).filter(entry => entry.isDirectory()).map(entry => entry.name)
    const used = new Set<string>()
    const waiting = imported(sources(srcDir))
    for (const folder of waiting) {
      if (!used.has(folder) && existsSync(join(kitDir, folder))) {
        used.add(folder)
        waiting.push(...imported(sources(join(kitDir, folder))))
      }
    }

    expect(folders.filter(folder => !used.has(folder))).toEqual([])
  })
})
