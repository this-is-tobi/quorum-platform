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

/** A repository's address as a link: its `href`, and the host and path a person reads it as. */
export interface RepositoryLink {
  href: string
  label: string
}

/**
 * The link to a project's repository: only an `https` address with no credentials in it is one, since the
 * address is what a person typed and a link to any other scheme would run it. None for any other.
 */
export function repositoryLink(repository: string): RepositoryLink | undefined {
  let address: URL
  try {
    address = new URL(repository)
  } catch {
    return undefined
  }
  if (address.protocol !== 'https:' || address.username !== '' || address.password !== '') {
    return undefined
  }
  return { href: address.href, label: `${address.host}${address.pathname.replace(/\/$/, '')}` }
}
