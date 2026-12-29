import type { components } from '~/types/api'

type Row = components['schemas']['FindingRow']

interface MapFile { path: string, name: string, findings: Row[] }

export interface MapFolder { path: string, files: MapFile[] }

// The folder of a path as the platform counts folders, `.` for the root, and what is left of the path in it.
function split(path: string): [string, string] {
  const at = path.lastIndexOf('/')
  return at < 0 ? ['.', path] : [path.slice(0, at), path.slice(at + 1)]
}

// `Map.groupBy` asks more of a browser than the rest of the app does.
function grouped<T>(items: readonly T[], keyOf: (item: T) => string): [string, T[]][] {
  const groups = new Map<string, T[]>()
  for (const item of items) {
    const key = keyOf(item)
    groups.set(key, [...groups.get(key) ?? [], item])
  }
  return [...groups]
}

const byName = (a: { path: string }, b: { path: string }) => a.path < b.path ? -1 : a.path > b.path ? 1 : 0

const undecided = (folder: MapFolder) => folder.files.flatMap(file => file.findings).filter(finding => finding.judgement.value === 'undecided').length
const held = (folder: MapFolder) => folder.files.reduce((sum, file) => sum + file.findings.length, 0)

/**
 * Findings by where they are: the folders in the platform's order of them (the most undecided first, then the most
 * findings, then by path), their files by name, and each file's findings by line.
 */
export function fileMap(rows: readonly Row[]): MapFolder[] {
  return grouped(rows, row => split(row.file)[0]).map(([path, inFolder]) => ({
    path,
    files: grouped(inFolder, row => row.file)
      .map(([file, findings]) => ({ path: file, name: split(file)[1], findings: findings.toSorted((a, b) => a.line - b.line || a.number - b.number) }))
      .toSorted(byName),
  })).toSorted((a, b) => undecided(b) - undecided(a) || held(b) - held(a) || byName(a, b))
}
