import type { components } from '~/types/api'
import { fileURL } from '~/lib/forge'

type SourceLink = components['schemas']['SourceLink']

/**
 * `View on <host>`, the link that stands beside the place of a finding found by a CI job's run: its file and line at the commit
 * the run's review ended at, on the job's forge. The platform names the forge's host, the repository and the commit (`link`),
 * only for such a run, and the address is built here where the file is drawn, from `forge.ts`, which holds each part to
 * the shape of one again: none when the platform names none, or when a part is not the shape of an address's.
 *
 * It lives apart from the finding's other words so that the queue, which imports those, does not carry the address's code.
 */
export function viewOnForge(link: SourceLink | undefined, file: string, line: number | undefined): { text: string, href: string } | undefined {
  const href = link === undefined ? undefined : fileURL(link, link.commit, file, line)
  return link === undefined || href === undefined ? undefined : { text: `View on ${link.host.toLowerCase()}`, href }
}
