import { describe, expect, it } from 'vitest'
import { afterSlashes, nameOf, repositoryLink, slugFrom, slugOf } from './repository'

describe('nameOf', () => {
  it.each([
    ['https://code.example.com/acme/payments', 'payments'],
    ['https://code.example.com/Acme/Payments', 'Payments'],
    ['https://code.example.com/acme/payments.git', 'payments'],
    ['https://code.example.com/acme/payments/', 'payments'],
    ['https://code.example.com/some-org/my_repo.name', 'my_repo.name'],
  ])('reads %s as %s, as it is written', (repository, name) => {
    expect(nameOf(repository)).toBe(name)
  })

  it.each([
    [''],
    ['not a url'],
    ['https://code.example.com/acme'],
    ['https://code.example.com/acme/payments/extra'],
    ['http://code.example.com/acme/payments'],
  ])('reads nothing from %s', (repository) => {
    expect(nameOf(repository)).toBe('')
  })

  it('keeps to the 100 characters of a name', () => {
    expect(nameOf(`https://code.example.com/acme/${'a'.repeat(150)}`)).toHaveLength(100)
  })
})

describe('slugFrom', () => {
  it.each([
    ['Payments', 'payments'],
    ['Payments & refunds', 'payments-refunds'],
    ['Équipe Sécurité', 'equipe-securite'],
    [' -Core_v2.1- ', 'core_v2.1'],
    ['支付', ''],
  ])('makes a slug of %s: %s', (name, slug) => {
    expect(slugFrom(name)).toBe(slug)
  })

  it('keeps at most 64 characters, and ends with a letter or a digit', () => {
    expect(slugFrom(`${'a'.repeat(63)} b`)).toBe('a'.repeat(63))
  })
})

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
  it('builds the link from the validated parts: https, its host and its owner and name', () => {
    expect(repositoryLink('https://code.example.com/acme/payments')).toEqual({ href: 'https://code.example.com/acme/payments', host: 'code.example.com', path: 'acme/payments' })
    expect(repositoryLink('https://Code.Example.com/acme/pay_ments.v2')).toEqual({ href: 'https://code.example.com/acme/pay_ments.v2', host: 'code.example.com', path: 'acme/pay_ments.v2' })
  })

  it.each([
    ['http://code.example.com/acme/payments'],
    ['javascript:alert(1)'],
    ['data:text/html,x'],
    ['ssh://git@code.example.com/acme/payments'],
    ['https://user:secret@code.example.com/acme/payments'],
    ['https://user@code.example.com/acme/payments'],
    ['https://code.example.com:8443/acme/payments'],
    ['https://code.example.com/acme/payments?ref=main'],
    ['https://code.example.com/acme/payments#readme'],
    ['https://code.example.com/acme/payments/'],
    ['https://code.example.com/acme'],
    ['https://code.example.com/acme/payments/extra'],
    ['https://code.example.com/acme/..'],
    ['https://code.example.com/acme/pay ments'],
    ['https://code.example.com/acme/%70ayments'],
    ['not a url'],
    [''],
  ])('does not link %s, which the platform would refuse as a repository', (repository) => {
    expect(repositoryLink(repository)).toBeUndefined()
  })
})

describe('afterSlashes', () => {
  it('cuts an address after each slash, where a line may break, and loses nothing of it', () => {
    expect(afterSlashes('code.example.com/acme/payments')).toEqual(['code.example.com/', 'acme/', 'payments'])
    expect(afterSlashes('code.example.com')).toEqual(['code.example.com'])
  })
})
