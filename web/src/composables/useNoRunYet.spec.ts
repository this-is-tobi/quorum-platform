import { afterEach, describe, expect, it } from 'vitest'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useNoRunYet } from './useNoRunYet'

const counted = { count: 0 }
function project(slug: string, lastRun?: { number: number }) {
  return {
    slug,
    name: slug,
    repository: `https://code.example.com/acme/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: { open: counted, undecided: counted, lastRun: lastRun === undefined ? undefined : { ...lastRun, receivedAt: '2026-12-07T10:00:00Z', status: 'read' as const } },
  }
}
const person = (permissions: string[]) => ({ issuerHost: 'sso.example.com', mode: 'oidc' as const, name: 'Ada', projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const }, permissions, role: 'admin', subject: 'ada' })

afterEach(() => {
  useProjects().reset()
  useSession().reset()
})

describe('useNoRunYet', () => {
  it('offers the upload to a person who may upload to one of the projects, and to no other', () => {
    useSession().me.value = { ...person([]), role: '', projects: 1 }
    useProjects().list.value = [{ ...project('acme-web'), role: 'viewer', permissions: ['runs.read'] }]
    const { empty } = useNoRunYet()
    expect(empty.value).not.toHaveProperty('action')

    useProjects().list.value = [{ ...project('acme-web'), role: 'triager', permissions: ['runs.upload'] }]
    expect(empty.value).toHaveProperty('action')
  })

  it('is true while projects exist and none has a run', () => {
    useProjects().list.value = [project('acme-web'), project('acme-api')]

    expect(useNoRunYet().noRun.value).toBe(true)
  })

  it('is false once any project has a run, while the list is not loaded, and with no project at all', () => {
    const { noRun } = useNoRunYet()
    expect(noRun.value).toBe(false)

    useProjects().list.value = [project('acme-web'), project('acme-api', { number: 3 })]
    expect(noRun.value).toBe(false)

    useProjects().list.value = []
    expect(noRun.value).toBe(false)
  })

  it('is not true while the list is read again, however it reads, and is again when the new list says it', () => {
    const projects = useProjects()
    projects.list.value = [project('acme-web'), project('acme-api')]
    const { noRun } = useNoRunYet()
    expect(noRun.value).toBe(true)

    projects.refreshing.value = true
    expect(noRun.value).toBe(false)

    projects.list.value = [project('acme-web'), project('acme-api', { number: 1 })]
    projects.refreshing.value = false
    expect(noRun.value).toBe(false)

    projects.list.value = [project('acme-web'), project('acme-api')]
    expect(noRun.value).toBe(true)
  })

  it('counts the projects that take results alone: an archived project with a run is no run of the organization\'s', () => {
    const archived = { ...project('acme-legacy', { number: 58 }), archivedAt: '2026-11-01T10:00:00Z' }
    useProjects().list.value = [project('acme-web'), archived]
    expect(useNoRunYet().noRun.value).toBe(true)

    useProjects().list.value = [archived]
    expect(useNoRunYet().noRun.value).toBe(false)
  })

  it('words the empty state as no run in any project, with the upload for a person who may upload', () => {
    useSession().me.value = person(['runs.upload'])

    expect(useNoRunYet().empty.value).toEqual({ title: 'No run yet in any project.', action: { label: 'Upload a result', to: { name: 'upload-chooser' } } })
  })

  it('offers no upload to a person who may not upload', () => {
    useSession().me.value = person(['runs.read'])

    expect(useNoRunYet().empty.value).toEqual({ title: 'No run yet in any project.' })
  })
})
