/**
 * What each role holds (Decision 21), as the platform's permissions name them: the
 * views read the roles that can do what a person cannot, to tell them which to ask.
 */
const permissionsOf = {
  viewer: ['projects.read', 'runs.read', 'findings.read'],
  triager: ['projects.read', 'runs.read', 'findings.read', 'runs.upload', 'decisions.write'],
  admin: ['projects.read', 'runs.read', 'findings.read', 'runs.upload', 'decisions.write', 'projects.write', 'members.read', 'members.write', 'settings.read'],
} as const

/** The roles that hold a permission, the lowest first; none for a name no role holds. */
export function rolesWith(permission: string): string[] {
  return Object.entries(permissionsOf)
    .filter(([, held]) => (held as readonly string[]).includes(permission))
    .map(([role]) => role)
}
