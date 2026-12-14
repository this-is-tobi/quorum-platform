import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { identityWords, mergedBanner, openCanonical, proposalCard, proposalLead, proposalsLine } from './identity'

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

describe('the identity words of a finding\'s head', () => {
  it('says a finding with a proposal that waits is possibly the same as the other side, whichever side it is', () => {
    expect(identityWords({ aliases: [], proposal: { id: proposal.id, other: 123, role: 'new' } })).toBe('identity: possibly the same as #123')
    expect(identityWords({ aliases: [], proposal: { id: proposal.id, other: 130, role: 'candidate' } })).toBe('identity: possibly the same as #130')
  })

  it('says a finding no proposal waits for is exact', () => {
    expect(identityWords({ aliases: [] })).toBe('identity: exact')
  })

  it('says the findings merged into one, in the order the platform gave them', () => {
    expect(identityWords({ aliases: [130] })).toBe('identity: exact, with #130 merged')
    expect(identityWords({ aliases: [130, 131] })).toBe('identity: exact, with #130 and #131 merged')
    expect(identityWords({ aliases: [130, 131, 140] })).toBe('identity: exact, with #130, #131 and #140 merged')
  })

  it('says the proposal first when a finding has both', () => {
    expect(identityWords({ aliases: [130], proposal: { id: proposal.id, other: 150, role: 'candidate' } })).toBe('identity: possibly the same as #150')
  })
})

describe('the proposal card\'s words', () => {
  it('leads, on the new finding, with what it may be, after an edit, and what both findings share', () => {
    expect(proposalLead(proposal, 'new')).toBe('This finding may be #123 after an edit: the same profile, file, category and function, handleUpload. Confirm to make them one finding, keeping #123\'s history and triage; split to keep them apart.')
  })

  it('leads, on the older finding, with the new one that may be it, and the rest the same', () => {
    expect(proposalLead(proposal, 'candidate')).toBe('#130 may be this finding after an edit: the same profile, file, category and function, handleUpload. Confirm to make them one finding, keeping #123\'s history and triage; split to keep them apart.')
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

describe('the overview\'s line of the proposals', () => {
  it('says how many of those decided were confirmed, how many were split and how many wait', () => {
    expect(proposalsLine({ confirmed: 12, split: 3, pending: 2 })).toBe('Proposals: 12 of 15 decided were confirmed, 3 split, 2 waiting')
    expect(proposalsLine({ confirmed: 0, split: 4, pending: 0 })).toBe('Proposals: 0 of 4 decided were confirmed, 4 split, 0 waiting')
    expect(proposalsLine({ confirmed: 1200, split: 34, pending: 1 })).toBe('Proposals: 1,200 of 1,234 decided were confirmed, 34 split, 1 waiting')
  })

  it('says none is decided yet when some wait, and never a percentage', () => {
    expect(proposalsLine({ confirmed: 0, split: 0, pending: 2 })).toBe('Proposals: none decided yet, 2 waiting')
    expect(proposalsLine({ confirmed: 3, split: 1, pending: 0 })).not.toContain('%')
  })

  it('has no line when the platform made no proposal', () => {
    expect(proposalsLine({ confirmed: 0, split: 0, pending: 0 })).toBeUndefined()
  })
})
