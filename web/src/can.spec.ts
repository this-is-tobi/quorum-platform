// @vitest-environment node
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

// What a person may do is asked of a project, `can('decisions.write', slug)`, or of the organization, `can('projects.manage')`.
// A role on a project gives nothing in the organization, so a page of a project that forgets to name it hides its controls
// from a person whose one role is there, and one that lists several shows them on a project where they do nothing. These are
// the only places that ask of the organization, each with why.
const ofTheOrganization = new Map([
  ['components/ArchiveBanner.vue', ['projects.manage']], // restoring a project is the organization's admin's alone, as the next five are
  ['components/ProjectSwitcher.vue', ['projects.manage']],
  ['components/ProjectTable.vue', ['projects.manage']],
  ['pages/OverviewPage.vue', ['projects.manage']],
  ['pages/ProjectsPage.vue', ['projects.manage']],
  ['pages/ProjectSettingsPage.vue', ['projects.manage']],
  ['pages/UploadPage.vue', ['projects.manage']],
  ['components/TriageSettingsCard.vue', ['settings.write']], // the organization's expiries
  ['pages/PlatformPage.vue', ['settings.read']], // what the platform chose
  ['pages/MembersPage.vue', ['members.write']], // the roles in the organization, and the teams, as the next three are
  ['pages/TeamsPage.vue', ['members.write']],
  ['pages/TeamPage.vue', ['members.write']],
  ['pages/ProjectMembersPage.vue', ['members.read', 'members.write']], // the link of a team to its page, and whose own role is theirs to change
])

/** The permissions each file asks of the organization: a call of `can` with one argument, a text. */
function asked(files: Map<string, string>): Map<string, string[]> {
  const found = new Map<string, string[]>()
  for (const [path, text] of files) {
    const permissions = [...text.matchAll(/\bcan\('([a-z.]+)'\)/g)].map(match => match[1]!)
    if (permissions.length > 0) {
      found.set(path, [...new Set(permissions)].sort())
    }
  }
  return found
}

function sources(directory: string, root = directory): Map<string, string> {
  const found = new Map<string, string>()
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) {
      sources(path, root).forEach((text, name) => found.set(name, text))
    } else if (/\.(?:vue|ts)$/.test(entry.name) && !entry.name.endsWith('.spec.ts')) {
      found.set(relative(root, path).split(sep).join('/'), readFileSync(path, 'utf8'))
    }
  }
  return found
}

describe('what a page asks the person\'s role for', () => {
  it('is asked of the project it shows, but in the places that are the organization\'s', () => {
    const found = asked(sources(fileURLToPath(new URL('.', import.meta.url))))

    expect(Object.fromEntries([...found].sort())).toEqual(Object.fromEntries([...ofTheOrganization].sort()))
  })

  it('finds a call that names no project, in a script and in a template', () => {
    expect(asked(new Map([
      ['a.vue', 'const may = computed(() => session.can(\'runs.upload\') && !archived.value)'],
      ['b.vue', '<Button v-if="can(\'runs.upload\')" />'],
      ['c.vue', 'can(\'runs.upload\', slug.value)'],
      ['d.vue', 'canSomewhere(\'runs.upload\')'],
    ]))).toEqual(new Map([['a.vue', ['runs.upload']], ['b.vue', ['runs.upload']]]))
  })
})
