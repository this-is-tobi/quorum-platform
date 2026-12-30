import { readsResultsOf } from './shell'

/**
 * The first run's title and lead, the sign-in page's line, the three steps, which a project with no run draws too, the
 * mark of a step done, and what anyone but an admin reads.
 */
export const firstRunWords = {
  title: 'No project yet',
  lead: 'Your organization\'s findings, kept across runs and judged by people.',
  /** Said after the lead to whoever sees the steps. */
  stepsLead: 'Three steps lead to the first one.',
  line: 'Your organization\'s findings, kept across runs and triaged.',
  add: 'Add a repository',
  send: 'Send a first result',
  /** The second step's line before a project is there, cut around the flag it holds, which the page draws as code. */
  sendLine: { before: 'Run quorum with ', code: '-f json', after: ' and upload the file, or add one job to its CI.' },
  /** The second step's line of a project that no run has reached, under whose half circle of free seats it stands. */
  nextSeats: 'The next run\'s findings take these seats.',
  read: 'Read and judge',
  readLine: 'The dashboard shows what the panel kept, and what nobody has judged.',
  done: 'done',
  anyone: 'An admin adds the first repository.',
} as const

/** Under the first step, done: the project's repository as a person reads it, and the branch it is read on. */
export function repositoryOn(repository: string, branch: string): string {
  return `${repository}, on ${branch}.`
}

/** The name of the steps, and their heading on a project's dashboard. */
export const stepsLabel = 'Three steps to a first judgement'

/** The first run's last line: the releases of quorum the platform reads, and how the person signed in. */
export function firstRunFoot(first: string, last: string, signIn: string): string {
  return `${readsResultsOf(first, last)} · your sign-in: ${signIn}`
}

/** How the person signed in: the identity provider's host, or a one-time code in the local mode. Nothing until the settings are known. */
export function signInBy(config: { mode: string, issuerHost?: string } | null): string {
  if (config === null) {
    return ''
  }
  return config.mode === 'local' ? 'a one-time code on this machine' : (config.issuerHost ?? '')
}
