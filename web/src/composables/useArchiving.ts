import type { components } from '~/types/api'
import { ApiProblem } from '~/lib/api'
import { shownText } from '~/lib/shown-text'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { archivedToast, restoredToast, undo } from '~/lib/words/projects'
import { useProjects } from './useProjects'
import { useToast } from './useToast'

type Project = components['schemas']['Project']

/**
 * Archiving and restoring a project, with what a person is told: the shared list is read again by the call, a
 * toast says what was done, and the archive's toast offers `Undo`, which restores the project and says so. A refusal
 * is thrown, for the caller to show where the person is looking; a refusal of the undo, which nothing waits for,
 * is a toast of its own.
 */
export function useArchiving() {
  const projects = useProjects()
  const { say, fail } = useToast()

  async function restore(project: Project): Promise<void> {
    await projects.restore(project.slug)
    say(shownText(restoredToast(project.name)))
  }

  async function undoArchive(project: Project): Promise<void> {
    try {
      await restore(project)
    } catch (error) {
      fail(shownText(error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)))
    }
  }

  return {
    restore,
    async archive(project: Project): Promise<void> {
      await projects.archive(project.slug)
      say(shownText(archivedToast(project.name)), { label: undo, run: () => void undoArchive(project) })
    },
  }
}
