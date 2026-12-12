import { describe, expect, it } from 'vitest'
import { viewOnForge } from './forge'

const sha = '1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695'
const link = { host: 'github.com', repository: 'example/project', commit: sha }

describe('viewOnForge', () => {
  it('links the file and its line at the commit of the run, under the forge\'s host', () => {
    expect(viewOnForge(link, 'src/db/query.ts', 88)).toEqual({ text: 'View on github.com', href: `https://github.com/example/project/blob/${sha}/src/db/query.ts#L88` })
  })

  it('links the file alone for a finding at no line, and writes each part of a path as a component', () => {
    expect(viewOnForge(link, 'src/db/query.ts', undefined)?.href).toBe(`https://github.com/example/project/blob/${sha}/src/db/query.ts`)
    expect(viewOnForge(link, 'src/db/query.ts', 0)?.href).toBe(`https://github.com/example/project/blob/${sha}/src/db/query.ts`)
    expect(viewOnForge(link, 'a b/c#d.ts', 88)?.href).toBe(`https://github.com/example/project/blob/${sha}/a%20b/c%23d.ts#L88`)
  })

  it('names the host in lower case, as the address does', () => {
    expect(viewOnForge({ ...link, host: 'GitHub.com' }, 'src/db/query.ts', 88)).toEqual({ text: 'View on github.com', href: `https://github.com/example/project/blob/${sha}/src/db/query.ts#L88` })
  })

  it('has no link for a run that is no CI run\'s, which carries none', () => {
    expect(viewOnForge(undefined, 'src/db/query.ts', 88)).toBeUndefined()
  })

  it.each([
    ['a host with a port', { host: 'localhost:18080' }],
    ['a host that is a script', { host: 'javascript:alert(1)' }],
    ['a repository of three segments', { repository: 'a/b/c' }],
    ['a repository of dot segments', { repository: '../..' }],
    ['a commit that is a name', { commit: 'HEAD' }],
    ['a commit of capitals', { commit: sha.toUpperCase() }],
  ])('has no link for %s, whatever the platform sent', (_, edit) => {
    expect(viewOnForge({ ...link, ...edit }, 'src/db/query.ts', 88)).toBeUndefined()
  })

  it.each([
    ['a path with a dot segment', '../x'],
    ['an empty path', ''],
    ['a path from the root', '/etc/passwd'],
  ])('has no link for %s', (_, file) => {
    expect(viewOnForge(link, file, 88)).toBeUndefined()
  })
})
