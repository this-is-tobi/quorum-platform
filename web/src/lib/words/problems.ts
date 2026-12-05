import type { ApiProblem } from '~/lib/api'

/** What a refused person attempted: their role, the action in words, and the roles that can. */
export interface Denied {
  role: string
  action: string
  can: string[]
}

const article = (role: string) => /^[aeiou]/i.test(role) ? `an ${role}` : `a ${role}`

/** Roles as a person lists them: `a triager or an admin`, `a viewer, a triager or an admin`. */
export function rolesWords(roles: string[]): string {
  const named = roles.map(article)
  return named.length < 2 ? named.join('') : `${named.slice(0, -1).join(', ')} or ${named.at(-1)}`
}

/**
 * The one sentence the app composes (PF22), for a 403 `authz.denied` when it knows what was
 * attempted: `Your role, <role>, cannot <action>: <the roles that can> can.` It is also what a
 * page says before the attempt, to a person whose role cannot make it.
 */
export function deniedWords(denied: Denied): string {
  return `Your role, ${denied.role}, cannot ${denied.action}: ${rolesWords(denied.can)} can.`
}

/**
 * What a refusal says (PF22): the problem's own title, as the API sent it, but for a 403
 * `authz.denied` when it is told what was attempted, which `deniedWords` composes.
 */
export function problemTitle(problem: ApiProblem, denied?: Denied): string {
  return problem.code === 'authz.denied' && denied ? deniedWords(denied) : problem.title
}
