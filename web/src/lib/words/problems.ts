import type { ApiProblem } from '~/lib/api'

/** What a refused person attempted: their role there, empty for one who holds none in the organization, the action in words, and the roles that can. */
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
 * page says before the attempt, to a person whose role cannot make it. A person whose roles are on projects alone is told
 * that the organization's can: they may be an admin of one.
 */
export function deniedWords(denied: Denied): string {
  if (denied.role === '') {
    return `You cannot ${denied.action}: ${rolesWords(denied.can)} of the organization can.`
  }
  return `Your role, ${denied.role}, cannot ${denied.action}: ${rolesWords(denied.can)} can.`
}

/**
 * What a refusal says (PF22): the problem's own title, as the API sent it, but for a 403
 * `authz.denied` when it is told what was attempted, which `deniedWords` composes.
 */
export function problemTitle(problem: ApiProblem, denied?: Denied): string {
  return problem.code === 'authz.denied' && denied ? deniedWords(denied) : problem.title
}

/**
 * `<What> did not load: <why> Reload to try again.`, for a part of a page whose read failed. Why is the platform's title,
 * which ends in a full stop, or a browser's message, which may not: one is put there, so that the two sentences stay two.
 */
export function notLoadedWords(what: string, why: string): string {
  const said = why.trim()
  return `${what.charAt(0).toUpperCase()}${what.slice(1)} did not load: ${/[.!?]$/.test(said) ? said : `${said}.`} Reload to try again.`
}

/** What an aggregate's read says when the platform answered it with no figures: the title of its failure, as a card's `Reload` words it. */
export const noFigures = 'the platform answered the figures with nothing'

/**
 * What a failure that never reached the platform says: `<lead>: <what was caught>. Try again.` The
 * caught value is an `Error`'s message, or the value as text, trimmed, with one final period taken off,
 * since some browsers end a failed fetch's message with one (`NetworkError when attempting to fetch
 * resource.`) and the sentence must not double it. The text is a browser's: draw the sentence through
 * `shownText`.
 */
export function failureWords(lead: string, caught: unknown): string {
  const message = (caught instanceof Error ? caught.message : String(caught)).trim()
  return `${lead}: ${message.endsWith('.') ? message.slice(0, -1) : message}. Try again.`
}
