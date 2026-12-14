import { describe, expect, it } from 'vitest'
import { rulesCard, rulesRuns } from './rules'

describe('the settings page\'s Rules card', () => {
  it('holds the design\'s words character for character', () => {
    expect(rulesCard.title).toBe('Rules')
    expect(rulesCard.lead).toBe('A rule resolves a finding once complete runs on the default branch no longer see it.')
    expect(rulesCard.complete('main')).toBe('A complete run is a CI run on main that reviewed the finding\'s file whole.')
    expect(rulesCard.resolveAfter).toBe('Resolve a finding after')
    expect(rulesCard.runsOn('main')).toBe('complete runs on main that do not see it')
    expect(rulesCard.save).toBe('Save')
    expect(rulesCard.saved).toBe('Saved.')
    expect(rulesCard.noBranch).toBe('Set the project\'s default branch in its details to use a rule.')
  })

  it('says the bounds as help under the field, which are the platform\'s', () => {
    expect(rulesCard.range).toBe('2 to 20 complete runs.')
    expect(rulesRuns).toEqual({ min: 2, max: 20, default: 3 })
  })

  it('says what a review needs for a push to count, and where quorum explains it', () => {
    expect(rulesCard.needs).toBe('A rule needs a review that runs on every push to the default branch: the workflow\'s push trigger names the project\'s default branch. A push counts for a finding only when it reviewed the finding\'s file whole.')
    expect(rulesCard.guide.text).toBe('Reviewing pushes to the default branch')
    expect(rulesCard.guide.href).toBe('https://github.com/this-is-tobi/quorum/blob/main/docs/20-using/80-reports.md#reviewing-pushes-to-the-default-branch')
  })

  it('tells a role that cannot set the rule what it is, as a sentence', () => {
    expect(rulesCard.holds(3, 'main')).toBe('Findings resolve after 3 complete runs on main that do not see them.')
    expect(rulesCard.holds(20, 'trunk')).toBe('Findings resolve after 20 complete runs on trunk that do not see them.')
    expect(rulesCard.holds(null, 'main')).toBe('No rule: findings resolve when a person resolves them.')
    expect(rulesCard.action).toBe('set a rule')
  })

  it('names the read of the rule as the sentence of a load does', () => {
    expect(rulesCard.what).toBe('the rule')
  })
})
