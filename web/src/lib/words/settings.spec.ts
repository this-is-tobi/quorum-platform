import { describe, expect, it } from 'vitest'
import { copied, copyIdentity, copyLabel, copyYourIdentity, expiriesWhat, identity, inviteColleagues, isNow, memberColumns, membersLead, noPersonMatches, notCopied, peopleLine, roleOf, roleOptions, roleWord, theIdentity } from './settings'

describe('peopleLine', () => {
  it.each([
    [4, 1, '4 people, 1 admin'],
    [4, 2, '4 people, 2 admins'],
    [1, 1, '1 person, 1 admin'],
    [2, 0, '2 people, 0 admins'],
    [1204, 1001, '1,204 people, 1,001 admins'],
  ])('says %i people and %i admins as %s', (people, admins, words) => {
    expect(peopleLine(people, admins)).toBe(words)
  })
})

describe('the members page\'s words', () => {
  it('holds the design\'s words character for character', () => {
    expect(membersLead).toBe('People appear here after their first sign-in. A role here holds on every project. To give a role on one project, open its settings.')
    expect(Object.values(memberColumns)).toEqual(['Name', 'Identity', 'Role', 'Last seen'])
    expect(inviteColleagues).toBe('Invite colleagues: they appear here after their first sign-in.')
    expect(noPersonMatches).toBe('No person matches this search.')
  })

  it('writes an identity as the issuer\'s host and the subject, and this machine for no host', () => {
    expect(identity('sso.example.com', '6f1c9a')).toBe('sso.example.com · 6f1c9a')
    expect(identity('', 'local-admin')).toBe('this machine · local-admin')
  })

  it('gives the copy button a name that begins with its visible word', () => {
    expect(copyLabel).toBe('Copy')
    expect(copyIdentity('Ada')).toBe('Copy Ada\'s identity')
    expect(copyYourIdentity).toBe('Copy your identity')
    for (const name of [copyIdentity('Ada'), copyYourIdentity]) {
      expect(name.startsWith(copyLabel)).toBe(true)
    }
    expect(copied).toBe('Copied.')
    expect(notCopied(theIdentity)).toBe('Not copied: select the identity and copy it.')
    expect(notCopied('the job')).toBe('Not copied: select the job and copy it.')
  })

  it('says each role as a person does, the API\'s none as no role', () => {
    expect(roleOptions.map(option => option.word)).toEqual(['viewer', 'triager', 'admin', 'no role'])
    expect(roleWord('none')).toBe('no role')
    expect(roleOf('Ada', 'admin')).toBe('Role of Ada: admin')
    expect(isNow('Bob', 'none')).toBe('Bob has no role now.')
    expect(isNow('Bob', 'triager')).toBe('Bob is now triager.')
  })
})

describe('expiriesWhat', () => {
  it('names the read of the expiries as the sentence of a load does', () => {
    expect(expiriesWhat).toBe('the expiries')
  })
})
