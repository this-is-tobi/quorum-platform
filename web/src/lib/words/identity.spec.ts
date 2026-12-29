import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { identityParts, matchesAnswered, mergedBanner, openCanonical, proposalCard, proposalLead } from './identity'

type Proposal = components['schemas']['Proposal']

const side = (number: number, lastRun: number): Proposal['finding'] => ({ number, file: 'src/upload.ts', line: 41, summary: 'The handler reads the whole body.', lastRun })
const proposal: Proposal = {
  id: '6f1a2b3c-0000-4000-8000-000000000001',
  finding: side(130, 20),
  candidate: side(123, 19),
  profile: 'security',
  category: 'resource-exhaustion',
  function: 'handleUpload',
  state: 'pending',
  run: 20,
}

describe('the identity of a finding, as its facts say it', () => {
  const said = (given: Parameters<typeof identityParts>[0]) => identityParts(given).map(part => 'finding' in part ? `#${part.finding}` : part.text).join('')

  it('says a finding with a proposal that waits is possibly the same as the other side, whichever side it is', () => {
    expect(said({ aliases: [], proposal: { id: proposal.id, other: 123, role: 'new' } })).toBe('possibly the same as #123')
    expect(said({ aliases: [], proposal: { id: proposal.id, other: 130, role: 'candidate' } })).toBe('possibly the same as #130')
  })

  it('says a finding no proposal waits for is exact', () => {
    expect(said({ aliases: [] })).toBe('exact')
  })

  it('says the findings merged into one, in the order the platform gave them', () => {
    expect(said({ aliases: [130] })).toBe('exact, with #130 merged')
    expect(said({ aliases: [130, 131] })).toBe('exact, with #130 and #131 merged')
    expect(said({ aliases: [130, 131, 140] })).toBe('exact, with #130, #131 and #140 merged')
  })

  it('says the proposal first when a finding has both', () => {
    expect(said({ aliases: [130], proposal: { id: proposal.id, other: 150, role: 'candidate' } })).toBe('possibly the same as #150')
  })

  it('gives each finding it names apart, which a page draws as a link', () => {
    expect(identityParts({ aliases: [130, 131] }).filter(part => 'finding' in part)).toEqual([{ finding: 130 }, { finding: 131 }])
    expect(identityParts({ aliases: [], proposal: { id: proposal.id, other: 123, role: 'new' } })).toEqual([{ text: 'possibly the same as ' }, { finding: 123 }])
  })
})

describe('the proposal card\'s words', () => {
  const leadOf = (side: 'new' | 'candidate') => Object.values(proposalLead(proposal, side)).join('')

  it('leads, on the new finding, with what it may be, after an edit, and what both findings share', () => {
    expect(leadOf('new')).toBe('This finding may be #123 after an edit: the same profile, file, category and function, handleUpload. Confirm to make them one finding, keeping #123\'s history and triage; split to keep them apart.')
  })

  it('gives the function both findings share apart from the sentence, for it to be drawn as code', () => {
    expect(proposalLead(proposal, 'new').code).toBe('handleUpload')
  })

  it('leads, on the older finding, with the new one that may be it, and the rest the same', () => {
    expect(leadOf('candidate')).toBe('#130 may be this finding after an edit: the same profile, file, category and function, handleUpload. Confirm to make them one finding, keeping #123\'s history and triage; split to keep them apart.')
  })

  it('names the card, the two blocks of evidence, the two buttons and the two things done', () => {
    expect(proposalCard.title).toBe('Possibly the same finding')
    expect(proposalCard.fresh(proposal)).toBe('#130, new in run #20')
    expect(proposalCard.older(proposal)).toBe('#123, last seen in run #19')
    expect(proposalCard.confirm).toBe('Confirm: one finding')
    expect(proposalCard.split).toBe('Split: two findings')
    expect(proposalCard.merged(proposal)).toBe('#130 merged into #123.')
    expect(proposalCard.kept(proposal)).toBe('#130 and #123 kept apart.')
  })

  it('names what it loads, and what a role that cannot answer attempted', () => {
    expect(proposalCard.loading).toBe('the proposal')
    expect(proposalCard.action).toBe('confirm or split')
  })

  it('asks before the merge, which a person cannot take back from the page, with the two numbers of the proposal', () => {
    expect(proposalCard.dialog.title(proposal)).toBe('Make #130 part of #123?')
    expect(proposalCard.dialog.description(proposal)).toBe('#130\'s runs join #123\'s history; #123\'s triage holds. This cannot be taken back from the page.')
    expect(proposalCard.dialog.confirm).toBe('Make them one')
    expect(proposalCard.dialog.cancel).toBe('Cancel')
  })
})

describe('an alias\'s banner', () => {
  const merge: components['schemas']['MergedRef'] = { number: 123, by: { name: 'Ada Lovelace' }, at: new Date(2026, 11, 12, 10, 30).toISOString() }

  it('says which finding answers for it, who made it so and on what day, in the browser\'s zone', () => {
    expect(mergedBanner(merge)).toBe('Merged into #123 by Ada Lovelace on 2026-12-12.')
  })

  it('leaves the person out when the platform names none', () => {
    expect(mergedBanner({ ...merge, by: { name: '' } })).toBe('Merged into #123 on 2026-12-12.')
  })

  it('names the link that opens the finding that answers for it', () => {
    expect(openCanonical(123)).toBe('Open #123')
  })
})

describe('how people answered the possible matches', () => {
  it('says how many of those decided were one finding and how many two, after the line of those that wait', () => {
    expect(matchesAnswered({ confirmed: 14, split: 5 })).toBe('Of the 19 people decided, 14 were one finding and 5 were two.')
    expect(matchesAnswered({ confirmed: 1, split: 1200 })).toBe('Of the 1,201 people decided, 1 was one finding and 1,200 were two.')
    expect(matchesAnswered({ confirmed: 3, split: 0 })).toBe('Of the 3 people decided, 3 were one finding and 0 were two.')
  })

  it('names what was decided where it stands alone, with no line of waiting matches before it', () => {
    expect(matchesAnswered({ confirmed: 14, split: 5 }, true)).toBe('Of the 19 possible matches people decided, 14 were one finding and 5 were two.')
  })

  it('says the one match people decided as one', () => {
    expect(matchesAnswered({ confirmed: 0, split: 1 }, true)).toBe('The one possible match people decided was two.')
  })

  // After a line of matches that wait, the one decided is said as another one: `1 possible match to confirm` is not it.
  it('says the one already decided after the line of those that wait', () => {
    expect(matchesAnswered({ confirmed: 1, split: 0 })).toBe('The one already decided was one finding.')
    expect(matchesAnswered({ confirmed: 0, split: 1 })).toBe('The one already decided was two.')
  })

  it('says nothing while none is decided, and never a percentage', () => {
    expect(matchesAnswered({ confirmed: 0, split: 0 })).toBeUndefined()
    expect(matchesAnswered({ confirmed: 3, split: 1 })).not.toContain('%')
  })
})
