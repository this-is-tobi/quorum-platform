import { describe, expect, it } from 'vitest'
import { repositoryLink, slugOf } from './repository'

describe('slugOf', () => {
  it.each([
    ['https://github.com/example/project', 'example-project'],
    ['https://github.com/Example/Project', 'example-project'],
    ['https://git.example.com/some-org/my_repo.name', 'some-org-my_repo.name'],
    ['https://github.com/example/project/', 'example-project'],
    ['https://github.com/example/project.git', 'example-project'],
  ])('reads %s as %s', (repository, slug) => {
    expect(slugOf(repository)).toBe(slug)
  })

  it.each([
    [''],
    ['not a url'],
    ['https://github.com/example'],
    ['https://github.com/'],
    ['https://github.com/example/project/extra'],
    ['http://github.com/example/project'],
  ])('reads nothing from %s', (repository) => {
    expect(slugOf(repository)).toBe('')
  })

  it('keeps to the characters of a slug, and at most 64', () => {
    expect(slugOf('https://github.com/exa mple/pro$ject')).toBe('exa-mple-pro-ject')
    expect(slugOf(`https://github.com/${'a'.repeat(50)}/${'b'.repeat(50)}`)).toHaveLength(64)
  })
})

describe('repositoryLink', () => {
  it('links an https repository, named by its host and its path', () => {
    expect(repositoryLink('https://code.example.com/acme/payments')).toEqual({ href: 'https://code.example.com/acme/payments', label: 'code.example.com/acme/payments' })
    expect(repositoryLink('https://code.example.com/acme/payments/')).toEqual({ href: 'https://code.example.com/acme/payments/', label: 'code.example.com/acme/payments' })
    expect(repositoryLink('https://code.example.com:8443/acme/payments')?.label).toBe('code.example.com:8443/acme/payments')
  })

  it.each([
    ['http://code.example.com/acme/payments'],
    ['javascript:alert(1)'],
    ['data:text/html,x'],
    ['ssh://git@code.example.com/acme/payments'],
    ['https://user:secret@code.example.com/acme/payments'],
    ['not a url'],
    [''],
  ])('does not link %s, which is no https address of a repository', (repository) => {
    expect(repositoryLink(repository)).toBeUndefined()
  })
})
