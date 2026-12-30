import { describe, expect, it } from 'vitest'
import { firstRunFoot, firstRunWords, repositoryOn, signInBy, stepsLabel } from './first-run'

describe('firstRunWords', () => {
  it('holds the page\'s title and lead, the sign-in page\'s line, the three steps and the mark of a step done', () => {
    expect(firstRunWords).toEqual({
      title: 'No project yet',
      lead: 'Your organization\'s findings, kept across runs and judged by people.',
      stepsLead: 'Three steps lead to the first one.',
      line: 'Your organization\'s findings, kept across runs and triaged.',
      add: 'Add a repository',
      send: 'Send a first result',
      sendLine: { before: 'Run quorum with ', code: '-f json', after: ' and upload the file, or add one job to its CI.' },
      nextSeats: 'The next run\'s findings take these seats.',
      read: 'Read and judge',
      readLine: 'The dashboard shows what the panel kept, and what nobody has judged.',
      done: 'done',
      anyone: 'An admin adds the first repository.',
    })
  })

  it('says the repository of a step done and the branch it is read on', () => {
    expect(repositoryOn('code.example.com/acme/mobile', 'main')).toBe('code.example.com/acme/mobile, on main.')
  })

  it('names the steps', () => {
    expect(stepsLabel).toBe('Three steps to a first judgement')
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
