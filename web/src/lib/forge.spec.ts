import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { commitURL, fileURL, pullRequestURL, repositoryURL, runURL } from './forge'

type CIClaims = components['schemas']['CIClaims']

const sha1 = '1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695'
const sha256 = 'a'.repeat(64)

const github: CIClaims = {
  forge: 'github',
  host: 'github.com',
  repository: 'example/project',
  repositoryId: 74,
  workflow: '.github/workflows/quorum.yml',
  ref: 'refs/heads/main',
  event: 'push',
  commit: sha1,
  runId: 1234,
  runAttempt: 1,
}

const claimsOf = (edit: Partial<CIClaims>): CIClaims => ({ ...github, ...edit })

describe('the addresses of a forge, built from a CI job\'s claims', () => {
  it('gives GitHub\'s own, each on https and the host the claims name', () => {
    expect(repositoryURL(github)).toBe('https://github.com/example/project')
    expect(commitURL(github, sha1)).toBe(`https://github.com/example/project/commit/${sha1}`)
    expect(pullRequestURL(claimsOf({ pullRequest: 231 }))).toBe('https://github.com/example/project/pull/231')
    expect(runURL(github)).toBe('https://github.com/example/project/actions/runs/1234/attempts/1')
    expect(fileURL(github, sha1, 'src/a b.ts', 42)).toBe(`https://github.com/example/project/blob/${sha1}/src/a%20b.ts#L42`)
  })

  it('takes a commit of 64 characters, and writes the host in lower case', () => {
    expect(commitURL(github, sha256)).toBe(`https://github.com/example/project/commit/${sha256}`)
    expect(repositoryURL(claimsOf({ host: 'GitHub.COM' }))).toBe('https://github.com/example/project')
  })

  it('takes a host of one label and a host of several', () => {
    expect(repositoryURL(claimsOf({ host: 'forge' }))).toBe('https://forge/example/project')
    expect(repositoryURL(claimsOf({ host: 'code.example.com' }))).toBe('https://code.example.com/example/project')
    expect(repositoryURL(claimsOf({ host: 'xn--bcher-kva.example' }))).toBe('https://xn--bcher-kva.example/example/project')
  })

  it('takes the dots, hyphens and underscores of a repository', () => {
    expect(repositoryURL(claimsOf({ repository: 'a.b-c/d_e.f' }))).toBe('https://github.com/a.b-c/d_e.f')
    expect(repositoryURL(claimsOf({ repository: '.github/.github' }))).toBe('https://github.com/.github/.github')
  })

  it.each([
    ['a javascript: address', 'javascript:alert(1)'],
    ['a host with a port', 'github.com:8443'],
    ['a host with a port, as a local forge has it', 'localhost:18080'],
    ['a host with a slash', 'github.com/evil'],
    ['a host with a path of dots', 'github.com/../x'],
    ['a host with a credential', 'user@github.com'],
    ['a host with a backslash', 'github.com\\evil.example'],
    ['a host with a space', 'github .com'],
    ['a host with a query', 'github.com?x=1'],
    ['a host with a fragment', 'github.com#x'],
    ['a host with an empty label', 'github..com'],
    ['a host that begins with a dot', '.github.com'],
    ['a host that ends with a dot', 'github.com.'],
    ['a host that begins with a hyphen', '-github.com'],
    ['a host whose label ends with a hyphen', 'github-.com'],
    ['a host of an address', '[::1]'],
    ['a host that is an IPv4 address with a port', '127.0.0.1:80'],
    ['a label of 64 characters', `${'a'.repeat(64)}.com`],
    ['a host over 253 characters', `${'a.'.repeat(127)}com`],
    ['no host', ''],
  ])('gives no address for %s', (_, host) => {
    const claims = claimsOf({ host, pullRequest: 231 })
    expect(repositoryURL(claims)).toBeUndefined()
    expect(commitURL(claims, sha1)).toBeUndefined()
    expect(pullRequestURL(claims)).toBeUndefined()
    expect(runURL(claims)).toBeUndefined()
    expect(fileURL(claims, sha1, 'src/a.ts', 1)).toBeUndefined()
  })

  it.each([
    ['three segments', 'a/b/c'],
    ['one segment', 'project'],
    ['no owner', '/project'],
    ['no name', 'example/'],
    ['two dot segments', '../..'],
    ['a dot segment first', '../x'],
    ['a dot segment between', 'a/./b'],
    ['a name of two dots', 'example/..'],
    ['an owner of one dot', './project'],
    ['a query', 'example/project?x=1'],
    ['a fragment', 'example/project#x'],
    ['a space', 'example/pro ject'],
    ['a percent', 'example/pro%2Eject'],
    ['a backslash', 'example\\project'],
    ['a name over 100 characters', `example/${'a'.repeat(101)}`],
    ['nothing', ''],
  ])('gives no address for a repository of %s', (_, repository) => {
    const claims = claimsOf({ repository, pullRequest: 231 })
    expect(repositoryURL(claims)).toBeUndefined()
    expect(commitURL(claims, sha1)).toBeUndefined()
    expect(pullRequestURL(claims)).toBeUndefined()
    expect(runURL(claims)).toBeUndefined()
    expect(fileURL(claims, sha1, 'src/a.ts', 1)).toBeUndefined()
  })

  it.each([
    ['a name', 'HEAD'],
    ['a branch', 'main'],
    ['capitals', sha1.toUpperCase()],
    ['39 characters', sha1.slice(1)],
    ['41 characters', `${sha1}0`],
    ['63 characters', sha256.slice(1)],
    ['65 characters', `${sha256}a`],
    ['characters that are no hexadecimal', 'g'.repeat(40)],
    ['a path', '../../x'],
    ['nothing', ''],
  ])('gives no address for a commit of %s', (_, commit) => {
    expect(commitURL(github, commit)).toBeUndefined()
    expect(fileURL(github, commit, 'src/a.ts', 1)).toBeUndefined()
  })

  it.each([
    ['a dot segment first', '../x'],
    ['a dot segment between', 'a/../b'],
    ['a dot segment alone', '.'],
    ['two dots alone', '..'],
    ['a dot segment inside', 'a/./b'],
    ['a dot segment last', 'a/..'],
    ['an empty segment between', 'a//b'],
    ['an empty segment first, a path from the root', '/etc/passwd'],
    ['an empty segment last', 'src/'],
    ['no path', ''],
    ['a lone surrogate', `src/${String.fromCharCode(0xD800)}.ts`],
  ])('gives no address for a path with %s', (_, path) => {
    expect(fileURL(github, sha1, path, 1)).toBeUndefined()
  })

  it('writes each segment of a path as a component, so that none can say more than a name', () => {
    expect(fileURL(github, sha1, 'a#b/c?d%e.ts', 3)).toBe(`https://github.com/example/project/blob/${sha1}/a%23b/c%3Fd%25e.ts#L3`)
    expect(fileURL(github, sha1, 'src\\a.ts')).toBe(`https://github.com/example/project/blob/${sha1}/src%5Ca.ts`)
    expect(fileURL(github, sha1, 'src/.hidden/...')).toBe(`https://github.com/example/project/blob/${sha1}/src/.hidden/...`)
    expect(fileURL(github, sha1, 'src/é.ts')).toBe(`https://github.com/example/project/blob/${sha1}/src/%C3%A9.ts`)
    expect(fileURL(github, sha1, `a${String.fromCharCode(0x202E)}b`)).toBe(`https://github.com/example/project/blob/${sha1}/a%E2%80%AEb`)
  })

  it('names a line only when it is a positive whole number', () => {
    const at = (line?: number) => fileURL(github, sha1, 'src/a.ts', line)
    expect(at(1)).toBe(`https://github.com/example/project/blob/${sha1}/src/a.ts#L1`)
    for (const line of [undefined, 0, -3, 1.5, Number.NaN, Number.POSITIVE_INFINITY, 2 ** 60]) {
      expect(at(line)).toBe(`https://github.com/example/project/blob/${sha1}/src/a.ts`)
    }
  })

  it('gives a pull request\'s address only for a number, and a run\'s only for two', () => {
    for (const pullRequest of [undefined, 0, -1, 1.5, Number.NaN, 2 ** 60]) {
      expect(pullRequestURL(claimsOf({ pullRequest }))).toBeUndefined()
    }
    for (const edit of [{ runId: 0 }, { runId: -1 }, { runId: 1.5 }, { runAttempt: 0 }, { runAttempt: -1 }, { runAttempt: 2 ** 60 }]) {
      expect(runURL(claimsOf(edit))).toBeUndefined()
    }
    expect(runURL(claimsOf({ runId: 9_007_199_254_740_991, runAttempt: 12 }))).toBe('https://github.com/example/project/actions/runs/9007199254740991/attempts/12')
  })

  it('knows the addresses of GitHub alone, and is told no other forge', () => {
    expect(repositoryURL(claimsOf({ forge: 'gitlab' }))).toBeUndefined()
    expect(fileURL(claimsOf({ forge: 'gitlab' }), sha1, 'src/a.ts', 1)).toBeUndefined()
    expect(repositoryURL({ host: 'github.com', repository: 'example/project' })).toBe('https://github.com/example/project')
  })
})
