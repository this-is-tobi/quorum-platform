import { readsResultsOf } from './shell'

/** The first run's title, its line (the sign-in page's too), its three steps, the mark of a step done, and what anyone but an admin reads. */
export const firstRunWords = {
  title: 'Welcome to quorum-platform',
  line: 'Your organization\'s findings, kept across runs and triaged.',
  add: 'Add a repository',
  send: 'Send a first result',
  /** The second step's line: the step to CI is named to a person who may add it (the dashboard's empty state does the same). */
  sendLine: (withCi: boolean) => ({ before: 'Upload a first result: run quorum with ', code: '-f json', after: `, then drop the file on Upload${withCi ? ', or add one step to its CI' : ''}.` }),
  read: 'Read and triage',
  readLine: 'The project\'s dashboard shows what the panel kept, and what nobody has judged.',
  done: 'Done',
  anyone: 'Welcome. No project yet: an admin adds the first repository.',
} as const

/** The name of the card of steps, on the first run and on the dashboard of the first project. */
export const stepsLabel = 'Three steps to a first triage'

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
