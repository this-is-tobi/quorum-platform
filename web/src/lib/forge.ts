import type { components } from '~/types/api'

type CIClaims = components['schemas']['CIClaims']

/**
 * Where a repository is: the host of a forge and the repository's `owner/name`, which a CI job's claims name and a
 * finding's link carries. `forge` is there when the claims say which forge it is, and then only GitHub's addresses are
 * known: those of another forge are shaped differently, and an address built from a guessed forge is a wrong one.
 */
export type Place = Pick<CIClaims, 'host' | 'repository'> & { forge?: string }

// What a forge's address is made of is a CI's own word, so each part is held to the shape a forge names before an
// address is made of it, and what is not that has no link. The platform checks the same shapes before it names a link
// (internal/findings/link.go): neither side takes the other's word.
//
// A host is dotted labels of letters, digits and hyphens, none beginning or ending with a hyphen, which takes a host name and
// an address alike, as an operator's issuer names it, and nothing a URL reads as more: a port, a slash, a credential, a
// query, a scheme and an address in brackets all fail.
const hostShape = /^[A-Z0-9](?:[A-Z0-9-]{0,61}[A-Z0-9])?(?:\.[A-Z0-9](?:[A-Z0-9-]{0,61}[A-Z0-9])?)*$/i
const maxHost = 253
// A repository is an owner and a name of letters, digits, dots, underscores and hyphens, the shape the platform holds a
// trust binding's repository to.
const repositoryShape = /^([\w.-]{1,100})\/([\w.-]{1,100})$/
// A commit is a full hash: 40 hexadecimal characters for SHA-1, 64 for SHA-256, in lower case as git writes one.
const commitShape = /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/
const knownForge = 'github'

const isDotSegment = (segment: string) => segment === '.' || segment === '..'

/** `https://<host>/<owner>/<name>` as a path of segments, none but the parts of a place that passed every shape; else none. */
function repositoryPath(place: Place): { host: string, path: string } | undefined {
  const { host, repository } = place
  const [, owner, name] = repositoryShape.exec(repository) ?? []
  if ((place.forge !== undefined && place.forge !== knownForge) || host.length > maxHost || !hostShape.test(host)
    || owner === undefined || name === undefined || isDotSegment(owner) || isDotSegment(name)) {
    return undefined
  }
  return { host: host.toLowerCase(), path: `${encodeURIComponent(owner)}/${encodeURIComponent(name)}` }
}

const wholeNumber = (value: number | undefined): value is number => value !== undefined && Number.isSafeInteger(value) && value > 0

/** A repository's own page, `https://<host>/<owner>/<name>`; none when the host or the repository is not the shape of one. */
export function repositoryURL(place: Place): string | undefined {
  const at = repositoryPath(place)
  return at === undefined ? undefined : `https://${at.host}/${at.path}`
}

/** A commit's page of the repository; none unless the commit is a full hash, 40 or 64 lower-case hexadecimal characters. */
export function commitURL(place: Place, commit: string): string | undefined {
  const base = commitShape.test(commit) ? repositoryURL(place) : undefined
  return base === undefined ? undefined : `${base}/commit/${commit}`
}

/** A pull request's page, for claims whose ref names one. */
export function pullRequestURL(place: Place & Pick<Partial<CIClaims>, 'pullRequest'>): string | undefined {
  const base = repositoryURL(place)
  return base === undefined || !wholeNumber(place.pullRequest) ? undefined : `${base}/pull/${place.pullRequest}`
}

/** The page of one attempt of a workflow run, from the run's id and its attempt. */
export function runURL(place: Place & Pick<CIClaims, 'runId' | 'runAttempt'>): string | undefined {
  const base = repositoryURL(place)
  return base === undefined || !wholeNumber(place.runId) || !wholeNumber(place.runAttempt)
    ? undefined
    : `${base}/actions/runs/${place.runId}/attempts/${place.runAttempt}`
}

/**
 * A file at a commit, `<repository>/blob/<commit>/<path>`, with `#L<line>` when the line is a positive whole number. Each
 * segment of the path is written as a URI component, so that none can say more than a name, and a path with an empty
 * segment, a `.` or a `..` has no address: it is not a file's name.
 */
export function fileURL(place: Place, commit: string, path: string, line?: number): string | undefined {
  const base = commitShape.test(commit) ? repositoryURL(place) : undefined
  const segments = path.split('/')
  if (base === undefined || segments.some(segment => segment === '' || isDotSegment(segment))) {
    return undefined
  }
  try {
    return `${base}/blob/${commit}/${segments.map(encodeURIComponent).join('/')}${wholeNumber(line) ? `#L${line}` : ''}`
  } catch {
    // A segment that holds a lone surrogate is no text a URI can carry.
    return undefined
  }
}
