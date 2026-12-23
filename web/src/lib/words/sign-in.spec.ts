import { describe, expect, it } from 'vitest'
import { asksToConfirm, returnPath, signInNotice } from './sign-in'

describe('signInNotice', () => {
  it.each([
    [{ failed: 'expired' }, 'Sign-in failed: it took longer than 10 minutes, or the link was used already.'],
    [{ failed: 'refused', code: 'access_denied' }, 'Sign-in failed: the identity provider refused it (access_denied).'],
    [{ failed: 'refused', code: 'server_error' }, 'Sign-in failed: the identity provider refused it (server_error).'],
    [{ failed: 'refused', code: 'an error' }, 'Sign-in failed: the identity provider refused it (an error).'],
    [{ failed: 'issuer' }, 'Sign-in failed: the answer names another identity provider than this platform\'s.'],
    [{ failed: 'exchange' }, 'Sign-in failed: the identity provider did not exchange the code.'],
    [{ failed: 'token' }, 'Sign-in failed: the identity provider\'s token did not verify.'],
    [{ failed: 'unavailable' }, 'The identity provider did not answer: try again in a few seconds.'],
    [{ failed: 'step-up-time' }, 'Your identity provider did not say when you signed in, or did not ask you again, so this platform cannot tell that it is you. Nothing was changed, and you are still signed in.'],
    [{ failed: 'step-up-strength' }, 'That sign-in was not strong enough for this change: use the way your organization asks for, such as a passkey.'],
    [{ failed: 'step-up-person' }, 'Someone else signed in. Nothing was changed.'],
    [{ ended: '1' }, 'Your session ended: sign in again.'],
  ])('words %j', (query, words) => {
    expect(signInNotice(query)).toBe(words)
  })

  it('names no code word that is not one of RFC 6749\'s, since the address is anyone\'s to write', () => {
    expect(signInNotice({ failed: 'refused', code: 'visit https://evil.example.com' }))
      .toBe('Sign-in failed: the identity provider refused it (an error).')
    expect(signInNotice({ failed: 'refused' })).toBe('Sign-in failed: the identity provider refused it (an error).')
    expect(signInNotice({ failed: 'refused', code: 'constructor' })).toBe('Sign-in failed: the identity provider refused it (an error).')
  })

  it.each([
    [{}],
    [{ failed: 'something else' }],
    [{ failed: 'constructor' }],
  ])('says nothing for %j', (query) => {
    expect(signInNotice(query)).toBeUndefined()
  })
})

describe('asksToConfirm', () => {
  it('holds for an address that says step-up=true alone', () => {
    expect(asksToConfirm({ 'step-up': 'true' })).toBe(true)
    for (const query of [{}, { 'step-up': '' }, { 'step-up': 'false' }, { 'step-up': ['true', 'true'] }]) {
      expect(asksToConfirm(query), JSON.stringify(query)).toBe(false)
    }
  })
})

describe('returnPath', () => {
  it.each([
    ['/runs/3', '/runs/3'],
    ['/upload?x=1', '/upload?x=1'],
    ['/', '/'],
  ])('keeps the path %s of the platform\'s own', (path, kept) => {
    expect(returnPath(path)).toBe(kept)
  })

  it.each([
    [undefined],
    [''],
    ['https://evil.example.com/'],
    ['//evil.example.com/'],
    ['\\\\evil.example.com'],
    ['/\\evil.example.com'],
    ['runs/3'],
    ['/sign-in'],
    ['/sign-in/local?failed=expired'],
  ])('sends %s to the root', (path) => {
    expect(returnPath(path)).toBe('/')
  })
})
