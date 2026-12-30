import { describe, expect, it } from 'vitest'
import { ApiProblem } from '~/lib/api'
import { deniedWords, failureWords, noFigures, notLoadedWords, problemTitle, rolesWords } from './problems'

describe('problemTitle', () => {
  it.each([
    ['auth.required', 401, 'Sign in first.'],
    ['auth.session-ended', 401, 'Your session ended: sign in again.'],
    ['auth.code-invalid', 401, 'That code is not valid: it may be used, expired or mistyped.'],
    ['auth.code-too-soon', 429, 'A new code was printed less than a minute ago.'],
    ['request.cross-site', 403, 'This request did not come from the platform\'s own page.'],
    ['upload.too-large', 413, 'The result is over the platform\'s cap of 64 MiB.'],
    ['upload.not-json', 422, 'The file is not JSON.'],
    ['upload.not-valid', 422, 'The result is not one quorum 0.18.0 writes, at /kept/0/votes/1/vote.'],
    ['upload.busy', 429, 'The platform is reading 4 results already: try again in a few seconds.'],
    ['filter.unknown', 422, 'Unknown filter color: use status, judgement, profile, list or file.'],
    ['internal', 500, 'Something went wrong on the platform\'s side; its log holds request 3fa.'],
  ])('shows the title of %s as the API sends it', (code, status, title) => {
    expect(problemTitle(new ApiProblem(status, code, title))).toBe(title)
  })

  it('shows 403 authz.denied as the API sends it when it is not told what was attempted', () => {
    expect(problemTitle(new ApiProblem(403, 'authz.denied', 'Your role cannot do this.'))).toBe('Your role cannot do this.')
  })

  it.each([
    [{ role: 'viewer', action: 'upload', can: ['triager', 'admin'] }, 'Your role, viewer, cannot upload: a triager or an admin can.'],
    [{ role: 'triager', action: 'add a project', can: ['admin'] }, 'Your role, triager, cannot add a project: an admin can.'],
    [{ role: 'viewer', action: 'judge', can: ['viewer', 'triager', 'admin'] }, 'Your role, viewer, cannot judge: a viewer, a triager or an admin can.'],
  ])('composes 403 authz.denied\'s sentence from %j', (denied, sentence) => {
    expect(problemTitle(new ApiProblem(403, 'authz.denied', 'Your role cannot do this.'), denied)).toBe(sentence)
  })

  it('never composes another refusal\'s sentence, whatever it is told', () => {
    const denied = { role: 'viewer', action: 'upload', can: ['admin'] }

    expect(problemTitle(new ApiProblem(422, 'upload.not-json', 'The file is not JSON.'), denied)).toBe('The file is not JSON.')
  })
})

describe('deniedWords', () => {
  it('composes the sentence of a 403 authz.denied from what was attempted, with no problem to carry it', () => {
    expect(deniedWords({ role: 'viewer', action: 'upload', can: ['triager', 'admin'] })).toBe('Your role, viewer, cannot upload: a triager or an admin can.')
  })

  it('names the organization to a person whose roles are on projects alone, an admin\'s there included', () => {
    expect(deniedWords({ role: '', action: 'read the members', can: ['admin'] })).toBe('You cannot read the members: an admin of the organization can.')
  })
})

describe('noFigures', () => {
  it('says an aggregate answered with nothing', () => {
    expect(noFigures).toBe('the platform answered the figures with nothing')
  })
})

describe('rolesWords', () => {
  it.each([
    [['admin'], 'an admin'],
    [['triager', 'admin'], 'a triager or an admin'],
    [['viewer', 'triager', 'admin'], 'a viewer, a triager or an admin'],
  ])('writes %j as %s', (roles, words) => {
    expect(rolesWords(roles)).toBe(words)
  })
})

describe('notLoadedWords', () => {
  it.each([
    ['a title that ends in a full stop', 'The platform failed.', 'The queue did not load: The platform failed. Reload to try again.'],
    ['a message with no full stop', 'Failed to fetch', 'The queue did not load: Failed to fetch. Reload to try again.'],
    ['a message with a question mark', 'Is the platform up?', 'The queue did not load: Is the platform up? Reload to try again.'],
    ['a message with spaces after it', 'Failed to fetch  ', 'The queue did not load: Failed to fetch. Reload to try again.'],
  ])('closes %s before it says how to go on', (_name, why, sentence) => {
    expect(notLoadedWords('the queue', why)).toBe(sentence)
  })
})

describe('failureWords', () => {
  it.each([
    ['a message with no final period', new TypeError('Failed to fetch'), 'The upload did not reach the platform: Failed to fetch. Try again.'],
    ['a message with a final period', new TypeError('NetworkError when attempting to fetch resource.'), 'The upload did not reach the platform: NetworkError when attempting to fetch resource. Try again.'],
    ['a message with spaces after its period', new TypeError('NetworkError when attempting to fetch resource.  '), 'The upload did not reach the platform: NetworkError when attempting to fetch resource. Try again.'],
    ['a value that is not an Error', 'offline.', 'The upload did not reach the platform: offline. Try again.'],
    ['a value that is not text', 42, 'The upload did not reach the platform: 42. Try again.'],
    ['a message that ends in two periods', new Error('Cut off..'), 'The upload did not reach the platform: Cut off.. Try again.'],
  ])('takes the doubled period away of %s', (_name, caught, sentence) => {
    expect(failureWords('The upload did not reach the platform', caught)).toBe(sentence)
  })
})
