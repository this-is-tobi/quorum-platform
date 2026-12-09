import type { components } from '~/types/api'
import { shownText } from '~/lib/shown-text'
import { openRun } from './attention'
import { sourceWords } from './source'

type Outcome = components['schemas']['Outcome']

/** What the platform answered to an upload, and the project it was made to. */
export interface UploadOutcome {
  project: string
  outcome: Outcome
}

/** The words of an upload's answer, as the card draws them: its head, its lines under it, and apart from them the words of the link to the run. */
export interface UploadWords {
  /** The card's head: `Stored run #<n> of <project>`, or the outcome's own words. None for a result stored unread that the API sent no note with. */
  title?: string
  lines: string[]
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
      return { title: `This result is run #${run.number} already: it was stored once, and nothing changed.`, lines: [], link: openRun(run.number) }
    case 'stored-unread':
      return outcome.note ? { title: outcome.note, lines: [] } : { lines: [] }
    default:
      return {
        title: `Stored run #${run.number} of ${name}`,
        lines: [
          `${sourceWords(run.source ?? {})}, quorum ${run.quorumVersion}, ${run.view === 'public' ? 'a public view' : 'a full result'}.`,
          ...outcome.profiles.map(p => `${p.profile}: ${p.kept} kept (${p.new} new, ${p.seen} seen before) · ${p.unreviewed} unreviewed · ${p.discarded} discarded`),
        ],
        link: openRun(run.number),
      }
  }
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
