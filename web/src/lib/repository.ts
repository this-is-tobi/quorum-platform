function decodeSegment(segment: string): string {
  try {
    return decodeURIComponent(segment)
  } catch {
    return segment
  }
}

// The owner and the name of `https://<host>/<owner>/<name>`, as written (a trailing `.git` taken off the name); none
// when the address is not that.
function ownerAndName(repository: string): [owner: string, name: string] | undefined {
  let address: URL
  try {
    address = new URL(repository)
  } catch {
    return undefined
  }
  const parts = address.pathname.split('/').filter(part => part !== '').map(part => decodeSegment(part))
  if (address.protocol !== 'https:' || parts.length !== 2) {
    return undefined
  }
  return [parts[0] ?? '', (parts[1] ?? '').replace(/\.git$/, '')]
}

/**
 * What the form prefills as a project's name from its repository: the repository's `<name>` as written, none when
 * the address is not `https://<host>/<owner>/<name>`, and at most 100 characters. The platform checks it again.
 */
export function nameOf(repository: string): string {
  return (ownerAndName(repository)?.[1] ?? '').slice(0, 100)
}

/**
 * A slug made of a name: in lower case, with no accent, kept to a slug's characters and at most 64, starting and ending with a
 * letter or a digit; empty when the name holds none of them. The platform checks the slug again.
 */
export function slugFrom(name: string): string {
  return name.normalize('NFD').replace(/\p{M}+/gu, '').toLowerCase().replace(/[^a-z0-9._-]+/g, '-').replace(/^[^a-z0-9]+/, '').slice(0, 64).replace(/[^a-z0-9]+$/, '')
}

/**
 * What the form prefills as a project's slug from its repository: `<owner>-<name>` in lower case,
 * kept to a slug's characters and at most 64, none when the address is not
 * `https://<host>/<owner>/<name>`. The platform checks the address and the slug again.
 */
export function slugOf(repository: string): string {
  const [owner, name] = ownerAndName(repository) ?? []
  if (owner === undefined || name === undefined) {
    return ''
  }
  return slugFrom(`${owner}-${name}`)
}

/** A repository's address as a link: its `href`, and the host and the path (`<owner>/<name>`) a person reads it as. */
export interface RepositoryLink {
  href: string
  host: string
  path: string
}

// What the platform accepts as a repository (its `validRepository`): https, a host that names a machine, and a path of
// exactly an owner and a name, each of letters, digits, dots, underscores and hyphens. Read on the text as it was
// typed, since a URL parser would fold a `..` away and decode what the platform refuses.
const shape = /^https:\/\/([A-Z0-9](?:[A-Z0-9.-]*[A-Z0-9])?)\/([\w.-]+)\/([\w.-]+)$/i

/**
 * The link to a project's repository, built from its validated parts: only an address the platform would accept
 * (`https://<host>/<owner>/<name>`, no credentials, port, query or fragment) is one, since the address is what a person
 * typed and a link to anything else could run it. None for any other.
 */
export function repositoryLink(repository: string): RepositoryLink | undefined {
  const [, host, owner, name] = shape.exec(repository) ?? []
  if (host === undefined || owner === undefined || name === undefined || [owner, name].some(part => part === '.' || part === '..')) {
    return undefined
  }
  const path = `${owner}/${name}`
  return { href: `https://${host.toLowerCase()}/${path}`, host: host.toLowerCase(), path }
}

/** An address cut after each slash: it breaks there on a narrow screen, never inside a word of it. */
export function afterSlashes(address: string): string[] {
  return address.split(/(?<=\/)/)
}
