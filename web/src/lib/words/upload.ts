import type { components } from '~/types/api'
import { shownText } from '~/lib/shown-text'
import { openRun } from './attention'
import { releaseRange } from './shell'
import { sourceWords } from './source'
import { count } from './values'

type Outcome = components['schemas']['Outcome']

/** What the platform answered to an upload, and the project it was made to. */
export interface UploadOutcome {
  project: string
  outcome: Outcome
}

/** The upload page's own words: its head, its zone, and what stands beside the zone to say how a result is made. */
export const uploadPage = {
  title: 'Upload a result',
  lead: 'Run quorum anywhere, then drop the file it wrote.',
  // Around the link, whose words are the sentence's last three.
  ciBefore: 'CI can send results with no upload: ',
  ciLink: 'set it up',
  project: 'Project',
  drop: 'Drop result.json here',
  choose: 'Choose a file',
  makeOne: 'To make one',
  commandName: 'The command',
} as const

/**
 * The two lines that write a result of a project's changes against its default branch. A person typed that branch and the
 * line is pasted into a shell, so it is named only when the whole of it is letters, digits, `.`, `_`, `-` and `/`, starting
 * with a letter or a digit; else `main`.
 */
export function makeCommand(branch = ''): string {
  return `git diff origin/${/^[\da-z][\w./-]*$/i.test(branch) ? branch : 'main'}...HEAD \\\n  | quorum -f json > result.json`
}

/** Which releases of quorum the platform reads, from the config's range, and what becomes of a result of a newer release. */
export function readNote(first: string, last: string): string {
  return `A result quorum ${releaseRange(first, last)} wrote is read. A newer release's is stored, and read once the platform is updated.`
}

/** What the zone's place says while the file is read: its name is a person's, so the page draws the sentence through `ShownText`. */
export function readingWords(name: string): string {
  return `Reading ${name}…`
}

export function uploadingWords(size: string): string {
  return `Uploading ${size}…`
}

/** What a profile of an upload kept: its name, how many findings its seats stand for, and its figures in words. */
interface UploadProfile {
  profile: string
  kept: number
  words: string
}

/** The words of an upload's answer, as the sheet draws them: its head, the line of its source, a line for each profile, and apart from them the words of the link to the run. */
export interface UploadWords {
  /** The sheet's head: `Stored run #<n> of <project>`, or the outcome's own words. None for a result stored unread that the API sent no note with. */
  title?: string
  source?: string
  profiles: UploadProfile[]
  /** `Open run #<n>`, which the page draws as a link to the run: for a run stored and read, and for the duplicate that names it. */
  link?: string
}

/**
 * The words an upload's answer reads as (Decision 34, drawn as the design's 5.8 card): the run stored as the head, a
 * line for its source and one for each profile, then the link to it, apart; the duplicate that changed nothing, as
 * the head, with the link to the run it names; or, for a result of a release the platform does not hold, the note the
 * API composed as the head, shown as it was sent, and no words of the app's own when it sent none. The project is
 * named as the rest of the app names it: `name` is its name, or its slug when the list holds no entry for it.
 */
export function uploadWords({ project, outcome }: UploadOutcome, name: string = project): UploadWords {
  const { run } = outcome
  switch (outcome.status) {
    case 'duplicate':
      return { title: `This result is run #${run.number} already: it was stored once, and nothing changed.`, profiles: [], link: openRun(run.number) }
    case 'stored-unread':
      return outcome.note ? { title: outcome.note, profiles: [] } : { profiles: [] }
    default:
      return {
        title: `Stored run #${run.number} of ${name}`,
        source: `${sourceWords(run.source ?? {})}, quorum ${run.quorumVersion}, ${run.view === 'public' ? 'a public view' : 'a full result'}.`,
        profiles: outcome.profiles.map(p => ({
          profile: p.profile,
          kept: p.kept,
          words: `${count(p.kept)} kept, ${count(p.new)} new · ${count(p.seen)} seen before · ${count(p.unreviewed)} unreviewed · ${count(p.discarded)} discarded`,
        })),
        link: openRun(run.number),
      }
  }
}

/**
 * What a toast says of an upload whose answer came once its page was left, or was another project's: the words the page
 * would have drawn, after the project the upload was made to. A result stored unread with no note has none, and is said to
 * be stored. The name is a person's, so the toast draws the sentence through `shownText`.
 */
export function lateUpload(name: string, words = 'Stored, not read.'): string {
  return `Upload to ${name}: ${words}`
}

/** The card's button that takes the answer away and brings the zone back. */
export const uploadAnother = 'Upload another'

/** What the upload page says of a project in its address that the list does not hold: the slug is the address's, so shown text. */
export function unknownUploadProject(slug: string): string {
  return `No such project: ${shownText(slug)} is not one you can upload to.`
}

/** The link of that sentence, which leads to the upload that has no project, where one is chosen. */
export const chooseUploadProject = 'Choose a project'

/** What the upload page says of an archived project in its address, in place of the zone: the name is a person's, so shown text. */
export function archivedUpload(name: string): string {
  return `${shownText(name)} is archived: it takes no new result.`
}
