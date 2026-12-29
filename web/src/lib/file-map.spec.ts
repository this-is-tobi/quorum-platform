import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { fileMap } from './file-map'

type Row = components['schemas']['FindingRow']

function row(number: number, file: string, line: number, judgement: Row['judgement']['value'] = 'undecided'): Row {
  return { number, file, line, judgement: { value: judgement }, profile: 'security', summary: 'a claim', list: 'kept', lifecycle: 'open', firstRun: 1, firstSeen: '2026-12-01T10:00:00Z', run: 1, runs: 1, votes: { kept: 3, total: 3, dissent: [], failed: [] } }
}

const shapeOf = (rows: Row[]) => fileMap(rows).map(folder => [folder.path, folder.files.map(file => [file.name, file.findings.map(finding => finding.number)])])

describe('fileMap', () => {
  it('groups the findings by folder and file, the files by name and each file\'s findings by line', () => {
    expect(shapeOf([row(1, 'src/api/b.ts', 9), row(2, 'src/api/a.ts', 30), row(3, 'src/api/a.ts', 4), row(4, 'src/api/a.ts', 0)])).toEqual([
      ['src/api', [['a.ts', [4, 3, 2]], ['b.ts', [1]]]],
    ])
  })

  it('puts a file of no folder under the root, which the platform writes as a dot', () => {
    expect(shapeOf([row(1, 'Dockerfile', 1)])).toEqual([['.', [['Dockerfile', [1]]]]])
  })

  it('puts the folders with the most undecided first, then the most findings, then by name', () => {
    const folders = fileMap([
      row(1, 'zeta/a.ts', 1, 'true'),
      row(2, 'gamma/a.ts', 1, 'false'),
      row(3, 'gamma/a.ts', 2, 'false'),
      row(4, 'delta/a.ts', 1),
      row(5, 'beta/a.ts', 1),
      row(6, 'beta/a.ts', 2),
      row(7, 'alpha/a.ts', 1),
      row(8, 'alpha/a.ts', 2, 'true'),
      row(9, 'epsilon/a.ts', 1, 'not-exploitable'),
    ])

    expect(folders.map(folder => folder.path)).toEqual(['beta', 'alpha', 'delta', 'gamma', 'epsilon', 'zeta'])
  })
})
