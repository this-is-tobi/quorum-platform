function decodeSegment(segment: string): string {
  try {
    return decodeURIComponent(segment)
  } catch {
    return segment
  }
}

/**
 * What the form prefills as a project's slug from its repository: `<owner>-<name>` in lower case,
 * kept to a slug's characters and at most 64, none when the address is not
 * `https://<host>/<owner>/<name>`. The platform checks the address and the slug again.
 */
export function slugOf(repository: string): string {
  let address: URL
  try {
    address = new URL(repository)
  } catch {
    return ''
  }
  const parts = address.pathname.split('/').filter(part => part !== '').map(part => decodeSegment(part))
  if (address.protocol !== 'https:' || parts.length !== 2) {
    return ''
  }
  const owner = parts[0] ?? ''
  const name = (parts[1] ?? '').replace(/\.git$/, '')
  return `${owner}-${name}`.toLowerCase().replace(/[^a-z0-9._-]/g, '-').slice(0, 64).replace(/^[^a-z0-9]+|[^a-z0-9]+$/g, '')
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
