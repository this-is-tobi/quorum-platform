import type { components } from '~/types/api'
import { shownText } from '~/lib/shown-text'
import { sourceWords } from './source'

type Outcome = components['schemas']['Outcome']

/** What the platform answered to an upload, and the project it was made to. */
export interface UploadOutcome {
  project: string
  outcome: Outcome
}

/** The words of an upload's answer: its lines, and apart from them the words of the link to the run it read. */
export interface UploadWords {
  lines: string[]
  /** `Open run #<n>`, which the page draws as a link to the run: none but for a run stored and read. */
  link?: string
}

/**
 * The lines an upload's answer reads as (Decision 34): the run stored and a line for
 * each profile, then the link to it, apart; the duplicate that changed nothing; or, for a
 * result of a release the platform does not hold, the note the API composed, shown as it
 * was sent, and no words of the app's own when it sent none.
 */
export function uploadWords({ project, outcome }: UploadOutcome): UploadWords {
  const { run } = outcome
  switch (outcome.status) {
    case 'duplicate':
      return { lines: [`This result is run #${run.number} already: it was stored once, and nothing changed.`] }
    case 'stored-unread':
      return { lines: outcome.note ? [outcome.note] : [] }
    default:
      return {
        lines: [
          `Stored run #${run.number} of ${project}: ${sourceWords(run.source ?? {})}, quorum ${run.quorumVersion}, ${run.view === 'public' ? 'a public view' : 'a full result'}.`,
          ...outcome.profiles.map(p => `${p.profile}: ${p.kept} kept (${p.new} new, ${p.seen} seen before) · ${p.unreviewed} unreviewed · ${p.discarded} discarded`),
        ],
        link: `Open run #${run.number}`,
      }
  }
}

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
