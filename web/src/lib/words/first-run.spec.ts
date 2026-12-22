import { describe, expect, it } from 'vitest'
import { firstRunFoot, firstRunWords, signInBy, stepsLabel } from './first-run'

describe('firstRunWords', () => {
  it('holds the page\'s title, its line, the three steps and the mark of a step done', () => {
    expect(firstRunWords).toEqual({
      title: 'Welcome to quorum-platform',
      line: 'Your organization\'s findings, kept across runs and triaged.',
      add: 'Add a repository',
      send: 'Send a first result',
      sendLine: expect.any(Function),
      read: 'Read and triage',
      readLine: 'The project\'s dashboard shows what the panel kept, and what nobody has judged.',
      done: 'Done',
      anyone: 'Welcome. No project yet: an admin adds the first repository.',
    })
  })

  it('says the second step\'s line with the step to CI only for a person who may add it', () => {
    expect(firstRunWords.sendLine(true)).toEqual({ before: 'Upload a first result: run quorum with ', code: '-f json', after: ', then drop the file on Upload, or add one step to its CI.' })
    expect(firstRunWords.sendLine(false)).toEqual({ before: 'Upload a first result: run quorum with ', code: '-f json', after: ', then drop the file on Upload.' })
  })

  it('names the card of the steps', () => {
    expect(stepsLabel).toBe('Three steps to a first triage')
  })
})

describe('firstRunFoot', () => {
  it('says the releases the platform reads and how the person signed in, joined by a middle dot', () => {
    expect(firstRunFoot('0.18.0', '0.19.0', 'sso.example.com')).toBe('Reads results of quorum 0.18.0 to 0.19.x · your sign-in: sso.example.com')
  })

  it('says that later patches are read while the platform holds one release alone', () => {
    expect(firstRunFoot('0.18.0', '0.18.0', 'sso.example.com')).toBe('Reads results of quorum 0.18.0 to 0.18.x · your sign-in: sso.example.com')
  })
})

describe('signInBy', () => {
  it('is the identity provider\'s host, or a one-time code on this machine in the local mode', () => {
    expect(signInBy({ mode: 'oidc', issuerHost: 'sso.example.com' })).toBe('sso.example.com')
    expect(signInBy({ mode: 'local', issuerHost: '' })).toBe('a one-time code on this machine')
  })

  it('is empty until the platform\'s settings are known', () => {
    expect(signInBy(null)).toBe('')
  })
})
