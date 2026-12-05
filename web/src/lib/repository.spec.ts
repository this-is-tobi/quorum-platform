import { describe, expect, it } from 'vitest'
import { slugOf } from './repository'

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
