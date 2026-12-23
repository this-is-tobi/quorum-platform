import { computed } from 'vue'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { uploadResult } from '~/lib/words/dashboard'
import { noRunInAnyProject } from '~/lib/words/graphs'

/**
 * Whether the organization has projects and no run has come to any of them, which is when every card of the
 * overview says so (the design's 5.1) and the tiles read `—`. It reads the shell's list, and the projects of it that
 * take results alone (an archived project's run is no run of the organization's), so it is false until the list is
 * loaded and while it holds no such project. A list that says no run
 * while it is read again is not known to say it still (a run may have come since): it is false, never true, until
 * the new list is there, so that no `No run yet` flashes over a summary with figures. `empty` is the words of
 * a card in that state, with the upload for a person who may upload to one of them, as a project's own dashboard has it.
 */
export function useNoRunYet() {
  const projects = useProjects()
  const session = useSession()
  const noRun = computed(() => {
    const list = projects.active.value
    return !projects.refreshing.value && projects.list.value !== null && list.length > 0 && list.every(project => project.counts !== undefined && project.counts.lastRun === undefined)
  })
  const empty = computed(() => session.canSomewhere('runs.upload')
    ? { title: noRunInAnyProject, action: { label: uploadResult, to: { name: 'upload-chooser' } } }
    : { title: noRunInAnyProject })
  return { noRun, empty }
}
