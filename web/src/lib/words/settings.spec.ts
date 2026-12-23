import { describe, expect, it } from 'vitest'
import { choiceCards, copied, copyIdentity, copyLabel, copyYourIdentity, expiriesWhat, identity, inviteColleagues, isNow, memberColumns, membersLead, noPersonMatches, notCopied, otherChoice, peopleLine, roleOf, roleOptions, roleWord, theIdentity, triageCard } from './settings'

describe('peopleLine', () => {
  it.each([
    [4, 1, '4 people · 1 admin'],
    [4, 2, '4 people · 2 admins'],
    [1, 1, '1 person · 1 admin'],
    [2, 0, '2 people · 0 admins'],
    [1204, 3, '1,204 people · 3 admins'],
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

describe('the platform page\'s cards', () => {
  it('titles each line the platform sends by the design\'s words', () => {
    expect(Object.values(choiceCards)).toEqual(['Sign-in', 'Step-up', 'Transport', 'Database', 'Storage', 'Runner', 'Keys', 'Audit', 'quorum releases', 'Content security policy', 'Uploads', 'CI\'s trust', 'First admin'])
    expect(otherChoice).toBe('Other')
  })
})

describe('the platform page\'s Triage card', () => {
  it('holds the design\'s words character for character', () => {
    expect(triageCard.title).toBe('Triage')
    expect(triageCard.notExploitable).toBe('Not exploitable holds for')
    expect(triageCard.suppression).toBe('A suppression holds for')
    expect(triageCard.days).toBe('days')
    expect(triageCard.save).toBe('Save')
    expect(triageCard.saved).toBe('Saved.')
    expect(triageCard.help).toBe('A decision takes the days set when it is recorded. An admin may decide that one never expires.')
  })

  it('tells a role that cannot set them the days each holds, in the setting\'s own days', () => {
    expect(triageCard.holds(180, 180)).toBe('A not exploitable judgement holds 180 days; a suppression 180 days.')
    expect(triageCard.holds(30, 3650)).toBe('A not exploitable judgement holds 30 days; a suppression 3650 days.')
    expect(triageCard.holds(1, 1)).toBe('A not exploitable judgement holds 1 day; a suppression 1 day.')
  })

  it('names the read of the expiries as the sentence of a load does', () => {
    expect(expiriesWhat).toBe('the expiries')
  })

  it('says the bounds as help under the fields', () => {
    expect(triageCard.range).toBe('Each is 1 to 3,650 days.')
  })
})
