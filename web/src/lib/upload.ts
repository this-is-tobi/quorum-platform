import type { UploadOutcome } from '~/lib/words/upload'
import { api as platform } from '~/lib/api'

/**
 * Uploads a quorum result to a project: the file's bytes, exactly as quorum wrote them
 * (the platform keeps them as they are), and what the platform answered, for a new run,
 * a duplicate and a result of a release it does not hold yet alike. A refusal is thrown
 * as the ApiProblem it is.
 */
export async function uploadResult(project: string, file: File, api = platform): Promise<UploadOutcome> {
  // The client sends a body it is given as it serializes it: the file goes whole, with no
  // text decoding that could change a byte. Its `body` is set, since it sends none otherwise.
  const { data } = await api.POST('/v1/projects/{project}/runs', {
    params: { path: { project } },
    body: '',
    bodySerializer: () => file,
  })
  if (data === undefined) {
    // The client throws every refusal, so an answer with no body is a platform that broke its document.
    throw new Error('the platform answered an upload with no outcome')
  }
  return { project, outcome: data }
}
