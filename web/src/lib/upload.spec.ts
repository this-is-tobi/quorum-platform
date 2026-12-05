import { describe, expect, it } from 'vitest'
import { ApiProblem, createApi } from './api'
import { uploadResult } from './upload'

const outcome = {
  status: 'read',
  duplicate: false,
  run: { number: 3, quorumVersion: '0.18.0', status: 'read', view: 'full', source: { kind: 'diff' } },
  profiles: [{ profile: 'security', kept: 1, new: 1, seen: 0, unreviewed: 0, discarded: 2 }],
}

function answering(response: () => Response) {
  const requests: Request[] = []
  const api = createApi(async (request) => {
    requests.push(request)
    return response()
  })
  return { api, requests }
}

describe('uploadResult', () => {
  it.each([
    [201, 'a new run'],
    [200, 'a duplicate'],
    [202, 'a result stored unread'],
  ])('answers %d, %s, with what the API said, and the project it was made to', async (status, _what) => {
    const { api, requests } = answering(() => new Response(JSON.stringify(outcome), { status, headers: { 'content-type': 'application/json' } }))
    const file = new File(['{"meta":{}}'], 'result.json', { type: 'application/json' })

    const uploaded = await uploadResult('example-project', file, api)

    expect(uploaded).toEqual({ project: 'example-project', outcome })
    expect(requests[0]!.method).toBe('POST')
    expect(new URL(requests[0]!.url).pathname).toBe('/v1/projects/example-project/runs')
    expect(requests[0]!.headers.get('X-Quorum-Platform')).toBe('1')
  })

  it('sends the file\'s bytes exactly, a byte order mark and invalid UTF-8 included', async () => {
    const { api, requests } = answering(() => new Response(JSON.stringify(outcome), { status: 201, headers: { 'content-type': 'application/json' } }))
    const bytes = new Uint8Array([0xEF, 0xBB, 0xBF, 0x7B, 0xFF, 0x7D])

    await uploadResult('example-project', new File([bytes], 'result.json'), api)

    expect(new Uint8Array(await requests[0]!.arrayBuffer())).toEqual(bytes)
  })

  it('throws a refusal as the problem it is', async () => {
    const { api } = answering(() => new Response(
      JSON.stringify({ type: 'about:blank', title: 'The file is not JSON.', status: 422, code: 'upload.not-json' }),
      { status: 422, headers: { 'content-type': 'application/problem+json' } },
    ))

    const failure = await uploadResult('example-project', new File(['x'], 'result.json'), api).catch((error: unknown) => error)

    expect(failure).toBeInstanceOf(ApiProblem)
    expect(failure).toMatchObject({ status: 422, code: 'upload.not-json', title: 'The file is not JSON.' })
  })
})
