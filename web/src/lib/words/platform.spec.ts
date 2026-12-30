import { describe, expect, it } from 'vitest'
import { choiceGroups, choiceParts, decisionDays, otherChoice, platformAction, platformLead, platformTitle, platformWhat } from './platform'

const groupsOf = (lines: string[]) => choiceParts(lines).map(part => [part.title, part.facts.map(fact => [fact.label, fact.items.map(item => item.text)])])

describe('the platform page\'s headings', () => {
  it('names the page, its load and the act of opening it', () => {
    expect([platformTitle, platformWhat, platformAction]).toEqual(['What the platform chose', 'the platform\'s choices', 'open the platform page'])
  })

  it('holds one table: each kind of line, its name and the heading it stands under, in the order they are drawn', () => {
    expect(choiceGroups).toEqual([
      { title: 'Who gets in', lines: { 'sign-in': 'Sign-in', 'first admin': 'First admin', 'step-up': 'Step-up', transport: 'Transport', policy: 'Content security policy' } },
      { title: 'What comes in', lines: { quorum: 'quorum releases', uploads: 'Uploads', ci: 'CI\'s trust', runner: 'Runner' } },
      { title: 'What is kept', lines: { database: 'Database', storage: 'Storage', 'key custody': 'Keys', audit: 'Audit' } },
    ])
    expect(otherChoice).toBe('Other')
    expect(platformLead).toBe('How this deployment runs, read from the platform itself.')
  })

  it('puts each line under its heading, in the table\'s order whatever the order they come in, without its name', () => {
    expect(groupsOf(['audit: kept', 'ci: trusted', 'policy: enforced', 'sign-in: a provider', 'database: PostgreSQL', 'quorum: 0.18.0', 'first admin: none'])).toEqual([
      ['Who gets in', [['Sign-in', ['a provider']], ['First admin', ['none']], ['Content security policy', ['enforced']]]],
      ['What comes in', [['quorum releases', ['0.18.0']], ['CI\'s trust', ['trusted']]]],
      ['What is kept', [['Database', ['PostgreSQL']], ['Audit', ['kept']]]],
    ])
  })

  it('keeps every line of one kind under its name, as they come', () => {
    expect(groupsOf(['runner: a sandbox', 'runner: none'])).toEqual([['What comes in', [['Runner', ['a sandbox', 'none']]]]])
  })

  it('puts a line this release does not know under Other, with its own name when it has one, never dropped', () => {
    expect(groupsOf(['sandbox: none here', 'sign-in: a provider', 'a line with no name', ': another', 'constructor: built in'])).toEqual([
      ['Who gets in', [['Sign-in', ['a provider']]]],
      ['Other', [['sandbox', ['none here']], ['', ['a line with no name', 'another']], ['constructor', ['built in']]]],
    ])
  })

  it('draws no heading that no line stands under', () => {
    expect(groupsOf([])).toEqual([])
    expect(groupsOf(['storage: stated']).map(([title]) => title)).toEqual(['What is kept'])
  })

  it('takes what follows the first colon as what the line says', () => {
    expect(groupsOf(['audit: checked 03:04 UTC: the chain holds'])).toEqual([['What is kept', [['Audit', ['checked 03:04 UTC: the chain holds']]]]])
  })
})

describe('the days a decision holds', () => {
  it('holds the design\'s words character for character', () => {
    expect(decisionDays.title).toBe('How long a decision holds')
    expect(decisionDays.notExploitable).toBe('Not exploitable holds for')
    expect(decisionDays.suppression).toBe('A suppression holds for')
    expect([0, 1, 2, 180].map(decisionDays.days)).toEqual(['days.', 'day.', 'days.', 'days.'])
    expect(decisionDays.save).toBe('Save')
    expect(decisionDays.saved).toBe('Saved.')
    expect(decisionDays.help).toBe('A decision takes the days set when it is recorded. An admin may decide that one never expires.')
  })
  it('tells a role that cannot set them the days each holds, in the setting\'s own days', () => {
    expect(decisionDays.holds(180, 180)).toBe('A not exploitable judgement holds 180 days; a suppression 180 days.')
    expect(decisionDays.holds(30, 3650)).toBe('A not exploitable judgement holds 30 days; a suppression 3,650 days.')
    expect(decisionDays.holds(1, 1)).toBe('A not exploitable judgement holds 1 day; a suppression 1 day.')
  })

  it('says the bounds as help under the fields', () => {
    expect(decisionDays.range).toBe('Each is 1 to 3,650 days.')
  })
})
