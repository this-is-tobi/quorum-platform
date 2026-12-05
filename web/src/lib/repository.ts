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
