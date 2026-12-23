import type { components } from '~/types/api'
import { count } from './values'

type Exports = components['schemas']['Exports']
type Split = 'tune' | 'held-out'

/** What the dialog of the exports says, but for the sentences that follow what the platform counted. */
export const exportWords = {
  open: 'Export',
  /** The dialog's code, for the words of its load. */
  dialog: 'the dialog',
  loading: 'what the files hold',
  title: (project: string) => `Export the findings of ${project}`,
  what: 'Each file is of the whole project, whatever the list is filtered by.',
  findings: {
    title: 'Findings',
    use: 'One SARIF file, for GitHub code scanning or DefectDojo.',
    none: 'Nothing to export yet.',
    suppressed: (dismissed?: number) => dismissed === undefined ? 'Include those that people set aside' : `Include the ${count(dismissed)} that people set aside`,
    suppressedNote: 'For DefectDojo. GitHub would open an alert for each.',
    download: 'Download the findings',
  },
  cases: {
    title: 'Cases for quorum bench',
    use: 'The labelled findings, to measure the panel on.',
    none: 'No label makes a case yet.',
    downloads: { tune: 'Download the cases to tune with', 'held-out': 'Download the held-out cases' },
    heldOutNote: 'Never tune a prompt or a guideline with the held-out cases.',
  },
  saved: (name: string) => `Downloaded ${name}. The audit log says who took it.`,
  failed: 'The file did not come',
  settings: 'Open the settings',
} as const

const findings = (n: number) => `${count(n)} ${n === 1 ? 'finding' : 'findings'}`

/** How many findings the file would hold: `53 findings, 12 of them set aside.` */
export function findingsWords({ results, dismissed }: Pick<Exports['sarif'], 'results' | 'dismissed'>, suppressed: boolean): string {
  if (results === 0) {
    return suppressed ? `${findings(dismissed)}, set aside.` : 'No finding but those people set aside.'
  }
  return suppressed && dismissed > 0
    ? `${findings(results + dismissed)}, ${count(dismissed)} of them set aside.`
    : `${findings(results)}.`
}

/** How many cases one of the two files would hold, and how they are labelled: `48 cases to tune with: 20 true, 28 false.` */
export function casesWords(split: Split, held: Exports['benchCases']['tune']): string {
  const what = split === 'tune' ? 'to tune with' : 'held out'
  return held.cases === 0
    ? `No case ${what} yet.`
    : `${count(held.cases)} ${held.cases === 1 ? 'case' : 'cases'} ${what}: ${count(held.true)} true, ${count(held.false)} false.`
}

// Why a finding is in no file, one and several, in the order they are said in: what people said, then what the file lacks.
const reasons: ReadonlyArray<readonly [why: string, one: string, several: string]> = [
  ['no-label', 'nobody said true or false', 'nobody said true or false'],
  ['disagreement', 'as many people say true as false', 'as many people say true as false'],
  ['no-commit', 'its run names no commit', 'their runs name no commit'],
  ['no-line', 'it has no line', 'they have no line'],
  ['no-path', 'its file is no place in a repository', 'their files are no place in a repository'],
  ['no-text', 'its claim or its category is empty', 'their claims or their categories are empty'],
  ['not-blind', 'held out by its id, and not labelled blind', 'held out by their ids, and not labelled blind'],
]
const bounds = { findings: 'a file holds at most 25,000 findings', cases: 'a file holds at most 1,000 cases and 1 MiB' } as const

/** What a file leaves out, a sentence for each reason, the ones this release does not know last and by their names: `3 left out: their runs name no commit.` */
export function leftOutWords(file: keyof typeof bounds, leftOut: Readonly<Record<string, number>>): string[] {
  const known = [...reasons, ['over-bounds', bounds[file], bounds[file]] as const]
  const names = known.map(([why]) => why)
  const later = Object.keys(leftOut).filter(why => !names.includes(why)).map(why => [why, why, why] as const)
  return [...known, ...later].flatMap(([why, one, several]) => {
    const n = leftOut[why] ?? 0
    return n === 0 ? [] : [`${count(n)} left out: ${n === 1 ? one : several}.`]
  })
}

/** How many of the project's runs withhold their discarded findings, and nothing when none does. */
export function publicViewWords({ runs, of }: Exports['publicViews']): string {
  if (runs === 0) {
    return ''
  }
  if (runs === 1) {
    return `${of === 1 ? 'The one run' : `1 of ${count(of)} runs`} is a public view, which withholds what was discarded.`
  }
  return `${count(runs)} of ${count(of)} runs are public views, which withhold what was discarded.`
}
