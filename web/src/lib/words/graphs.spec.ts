import { describe, expect, it } from 'vitest'
import {
  ageBinWords,
  ageColumns,
  ageDescription,
  ageLead,
  ageTip,
  agreementWords,
  coverageColumns,
  coverageDescription,
  coverageLegend,
  coverageTip,
  graphCaptions,
  graphEmpty,
  graphEmptyAcross,
  graphTitles,
  graphWhat,
  groupByLabel,
  heldCaption,
  heldColumns,
  heldDescription,
  heldGroupings,
  heldLead,
  heldRange,
  heldText,
  heldTip,
  judgementColumns,
  judgementDescription,
  judgementDotNote,
  judgementLead,
  judgementNames,
  judgementTimeTip,
  keptColumns,
  keptDescription,
  keptNotes,
  keptTip,
  keptWords,
  noDueDates,
  noRunInAnyProject,
  openColumns,
  openDescription,
  openEnd,
  openEndTip,
  openSegmentTip,
  shortDate,
  thisWeek,
  timeLines,
  tokensTip,
  tooFewJudged,
  tookTip,
  usageColumns,
  usageDescription,
  usageWords,
  weekRow,
} from './graphs'

describe('the graphs\' titles, captions and table headers', () => {
  it('gives each graph the title of the design', () => {
    expect(graphTitles).toEqual({
      openByProject: 'Open findings by judgement, per project',
      openByProfile: 'Open findings by judgement, per profile',
      kept: 'What each run kept',
      age: 'How long they have waited',
      judgement: 'How soon a first judgement comes',
      held: 'How often the panel was right',
      coverage: 'Coverage of each run',
      usage: 'Time and tokens per run',
    })
  })

  it('gives each graph the caption of the design, as the amendments word the two that count from the first run', () => {
    expect(graphCaptions).toEqual({
      open: 'Open findings whose last occurrence was kept or unreviewed. Discarded findings are not counted; a public view\'s are unknown.',
      kept: 'A finding a run did not keep is not fixed: the table says whether the run read its file whole.',
      age: 'Age counts from the run that first found the finding, not from when its code was written.',
      judgement: 'From the run that first found a finding to its first judgement by a person. Batch decisions count here; their time on the page does not count in the median time to decide.',
      coverage: 'A file not reviewed whole gives no evidence that a finding left it.',
      usage: 'Tokens as quorum counted them; a public view withholds them.',
    })
  })

  it('fills the held caption with the kept findings nobody judged', () => {
    expect(heldCaption(11)).toBe('Counts findings a person judged. 11 kept findings are undecided and not counted, so this says nothing yet about them. Each finding\'s votes, lens by lens, are on its page.')
    expect(heldCaption(1)).toBe('Counts findings a person judged. 1 kept finding is undecided and not counted, so this says nothing yet about it. Each finding\'s votes, lens by lens, are on its page.')
    expect(heldCaption(1204)).toContain('1,204 kept findings are undecided')
  })

  it('gives each table its headers', () => {
    expect(openColumns('profile')).toEqual({ group: 'Profile', open: 'Open', undecided: 'Undecided', true: 'True', notExploitable: 'Not exploitable', false: 'False', unreviewed: 'Unreviewed' })
    expect(openColumns('project').group).toBe('Project')
    expect(keptColumns).toEqual({ run: 'Run', received: 'Received', kept: 'Kept', new: 'New', seen: 'Seen before', wholeAbsent: 'Not seen, reviewed whole', noEvidence: 'Not seen, no evidence', gaps: 'Gaps' })
    expect(ageColumns).toEqual({ age: 'Age', undecided: 'Undecided' })
    expect(judgementColumns).toEqual({ week: 'Week of', judged: 'Judged', median: 'Median', p90: '90th percentile' })
    expect(heldColumns).toEqual({ group: 'Group', judged: 'Judged', held: 'Held', didNotHold: 'Did not hold', range: 'Likely range' })
    expect(coverageColumns).toEqual({ run: 'Run', files: 'Files', whole: 'Reviewed whole', part: 'In part', excluded: 'Excluded', unreviewed: 'Left unreviewed', gap: 'Had a gap' })
    expect(usageColumns).toEqual({ run: 'Run', took: 'Took', tokensIn: 'Tokens in', tokensOut: 'Tokens out', cost: 'Cost' })
  })

  it('gives the judgements and the kept findings their words', () => {
    expect(judgementNames).toEqual({ undecided: 'undecided', true: 'true', 'not-exploitable': 'not exploitable', false: 'false' })
    expect(keptWords).toEqual({ publicView: 'public', noGaps: 'none' })
    expect(keptNotes).toEqual({ seats: 'Filled seats are findings seen for the first time.', bars: 'The solid part is findings seen for the first time.' })
  })

  it('says under each title of how the judging goes what its graph draws', () => {
    expect(ageLead(1)).toBe('Undecided findings, since a run first found them.')
    expect(ageLead(20)).toBe('Undecided findings. One seat stands for 20.')
    expect(judgementLead).toBe('The dot is the median, the line reaches the slowest tenth.')
    expect(judgementDotNote(5)).toBe('A hollow dot is a week with fewer than 5 judged.')
    expect(heldLead).toBe('The band is the likely range. Of the findings it kept that a person judged, by')
    expect(thisWeek).toBe('this week')
    expect(timeLines).toEqual({ hour: '1 hour', day: '1 day', week: '1 week' })
  })

  it('words the held graph\'s select and its three groupings', () => {
    expect(groupByLabel).toBe('Group by')
    expect(heldGroupings).toEqual([
      { value: 'agreement', label: 'agreement' },
      { value: 'level', label: 'level' },
      { value: 'profile', label: 'profile' },
    ])
  })

  it('names what each graph loads, for the words of its failure', () => {
    expect(graphWhat).toEqual({
      open: 'the open findings',
      kept: 'the kept findings of each run',
      age: 'the age of undecided findings',
      judgement: 'the time to a first judgement',
      held: 'the findings a person judged',
      coverage: 'the coverage of each run',
      usage: 'the time and tokens of each run',
    })
  })

  it('says what an empty graph of every project says, never of "this project"', () => {
    expect(graphEmptyAcross).toEqual({
      open: { title: 'No project has an open finding.' },
      judgement: { title: 'No finding has been judged by a person yet.' },
    })
    expect(JSON.stringify(graphEmptyAcross)).not.toContain('this project')
  })

  it('says there is no run when none came to any project', () => {
    expect(noRunInAnyProject).toBe('No run yet in any project.')
    expect(noDueDates).toBe('no due dates set')
  })
})

describe('the words of the open findings (G1)', () => {
  it('describes the group with the most undecided findings, or that none is undecided', () => {
    expect(openDescription('security', 7, 13)).toBe('security has the most undecided findings: 7 of 13 open.')
    expect(openDescription(undefined, 0, 0)).toBe('No open finding is undecided.')
  })

  it('says a segment and the end of a bar', () => {
    expect(openSegmentTip(7, 'undecided', 'security', 13)).toEqual(['7 undecided', 'security · of 13 open'])
    expect(openSegmentTip(3, 'not-exploitable', 'security', 13)).toEqual(['3 not exploitable', 'security · of 13 open'])
    expect(openEnd(13, 7)).toBe('13 open · 7 undecided')
    expect(openEndTip(13, 7, 0)).toEqual(['13 open', '7 undecided · no unreviewed'])
    expect(openEndTip(5, 2, 1)).toEqual(['5 open', '2 undecided · 1 unreviewed, which the panel could not vote on'])
  })
})

describe('the words of the kept findings per run (G2)', () => {
  it('describes the last run', () => {
    expect(keptDescription(16, 4, 3)).toBe('Run #16 kept 4, 3 of them new.')
  })

  it('says a run\'s columns: what it kept, when it came, its gaps and its view', () => {
    expect(keptTip(4, 3, 1, 16, 'Dec 6', 0, false)).toEqual(['4 kept · 3 new · 1 seen before', 'run #16 · Dec 6'])
    expect(keptTip(1, 0, 1, 15, 'Dec 5', 2, true)).toEqual(['1 kept · 0 new · 1 seen before', 'run #15 · Dec 5 · 2 gaps · a public view'])
    expect(keptTip(1, 0, 1, 15, 'Dec 5', 1, false)[1]).toBe('run #15 · Dec 5 · 1 gap')
  })
})

describe('the words of the age of undecided findings (G3)', () => {
  it('words the four bins, and the end of the last', () => {
    expect(ageBinWords('0-7')).toBe('0 to 7 days')
    expect(ageBinWords('8-30')).toBe('8 to 30 days')
    expect(ageBinWords('31-90')).toBe('31 to 90 days')
    expect(ageBinWords('91-')).toBe('over 90 days')
    expect(ageBinWords('a-later-bin')).toBe('a-later-bin')
  })

  it('describes the findings over 90 days old, or that none is', () => {
    expect(ageDescription(3)).toBe('3 undecided findings are over 90 days old.')
    expect(ageDescription(1)).toBe('1 undecided finding is over 90 days old.')
    expect(ageDescription(0)).toBe('No undecided finding is over 90 days old.')
  })

  it('says a column\'s tooltip', () => {
    expect(ageTip(8, '31-90')).toEqual(['8 undecided', '31 to 90 days old'])
    expect(ageTip(0, '91-')).toEqual(['0 undecided', 'over 90 days old'])
  })
})

describe('the words of the time to a first judgement (G4)', () => {
  it('writes a week by its Monday, in the short form of a date', () => {
    expect(shortDate('2026-11-23')).toBe('Nov 23')
    expect(shortDate('2026-12-07')).toBe('Dec 7')
  })

  it('says a week\'s tooltip: its times and its count, or that none was judged', () => {
    expect(judgementTimeTip({ weekStart: '2026-11-30', judged: 9, medianMs: 100_800_000, p90Ms: 777_600_000, belowMinimum: false }, 5)).toEqual(['median 1d4h · 90th 9d0h', 'week of Nov 30 · 9 judged'])
    expect(judgementTimeTip({ weekStart: '2026-09-21', judged: 1, medianMs: 504_000_000, p90Ms: 504_000_000, belowMinimum: true }, 5)).toEqual(['median 5d20h · 90th 5d20h', 'week of Sep 21 · 1 judged, under 5'])
    expect(judgementTimeTip({ weekStart: '2026-09-14', judged: 0, belowMinimum: true }, 5)).toEqual(['none judged', 'week of Sep 14'])
  })

  it('says a week as a row of the table, with a dash where it has no time', () => {
    expect(weekRow({ weekStart: '2026-11-30', judged: 9, medianMs: 100_800_000, p90Ms: 777_600_000, belowMinimum: false }, 5)).toEqual({ week: 'Nov 30', judged: '9', median: '1d4h', p90: '9d0h' })
    expect(weekRow({ weekStart: '2026-10-12', judged: 1, medianMs: 345_600_000, p90Ms: 345_600_000, belowMinimum: true }, 5)).toEqual({ week: 'Oct 12', judged: '1, under 5', median: '4d0h', p90: '4d0h' })
    expect(weekRow({ weekStart: '2026-11-09', judged: 0, belowMinimum: true }, 5)).toEqual({ week: 'Nov 9', judged: '0', median: '—', p90: '—' })
  })

  it('describes the last week that had enough judgements, or that none has', () => {
    expect(judgementDescription(100_800_000, 5)).toBe('The last week with 5 first judgements or more took a median of 1d4h.')
    expect(judgementDescription(undefined, 5)).toBe('No week has 5 first judgements yet.')
  })
})

describe('the words of how often the claims held (G5)', () => {
  it('words the groups by agreement, and leaves a level and a profile as they are', () => {
    expect(agreementWords('all-kept')).toBe('all kept')
    expect(agreementWords('one-dissent')).toBe('one dissent')
    expect(agreementWords('two-or-more-dissent')).toBe('two or more dissent')
    expect(agreementWords('a-vote-failed')).toBe('a vote failed')
    expect(agreementWords('high')).toBe('high')
  })

  it('says a row: how many held, and where the share likely lies, in findings', () => {
    expect(heldText(9, 12)).toBe('9 of 12 held')
    expect(tooFewJudged(3)).toBe('too few judged (3)')
    expect(heldTip(8, 10, 'medium', { low: 0.5, high: 0.85 })).toEqual(['8 of 10 held', 'medium · likely 5 to 9 of 10'])
    expect(heldTip(2, 3, 'low', undefined)).toEqual(['2 of 3 held', 'low · too few judged (3)'])
  })

  it('writes the likely range as the interval times the judged, the low rounded down and the high up', () => {
    expect(heldRange({ low: 0.4677, high: 0.9111 }, 12)).toBe('5 to 11 of 12')
    expect(heldRange({ low: 0.5981, high: 0.8581 }, 40)).toBe('23 to 35 of 40')
    expect(heldRange({ low: 0, high: 0.3903 }, 6)).toBe('0 to 3 of 6')
    expect(heldRange({ low: 0.8389, high: 1 }, 20)).toBe('16 to 20 of 20')
    // 0.29 of 100 is 28.999999999999996 in floating point, and is 29 findings.
    expect(heldRange({ low: 0.29, high: 0.5 }, 100)).toBe('29 to 50 of 100')
    expect(heldRange(undefined, 3)).toBe('too few judged (3)')
  })

  it('describes the group with the most judged findings', () => {
    expect(heldDescription('all kept', 10, 11)).toBe('all kept: 10 of 11 held.')
  })
})

describe('the words of the coverage and the usage of runs (G6, G7)', () => {
  it('describes the last run', () => {
    expect(coverageDescription(16, 18, 21)).toBe('Run #16 reviewed 18 of 21 files whole.')
    expect(usageDescription(16, 468_000)).toBe('Run #16 took 7m48s.')
  })

  it('says why a graph has nothing to draw', () => {
    expect(graphEmpty.open).toEqual({ title: 'This project has no open finding.' })
    expect(graphEmpty.kept.title).toBe('No run read')
    expect(graphEmpty.judgement).toEqual({ title: 'No finding of this project has been judged by a person yet.' })
    expect(graphEmpty.held).toEqual({ title: 'No kept finding judged' })
    expect(graphEmpty.coverage).toEqual(graphEmpty.kept)
    expect(graphEmpty.usage).toEqual(graphEmpty.kept)
  })

  it('names the three pieces of the coverage, and the titles and word of the usage', () => {
    expect(coverageLegend).toEqual({ whole: 'reviewed whole', part: 'in part', left: 'not reviewed' })
    expect(usageWords).toEqual({ took: 'Took', tokens: 'Tokens', withheld: 'withheld', none: '—' })
  })

  it('words the tooltip of a coverage column as the mockup does', () => {
    expect(coverageTip(16, 38, 41, 2, 1, 0)).toEqual(['38 of 41 files reviewed whole', 'run #16 · 2 in part · 1 not reviewed'])
    expect(coverageTip(15, 5, 9, 1, 3, 2)).toEqual(['5 of 9 files reviewed whole', 'run #15 · 1 in part · 3 not reviewed, 2 had a gap'])
    expect(coverageTip(1, 1204, 1300, 0, 96, 0)[0]).toBe('1,204 of 1,300 files reviewed whole')
  })

  it('words the tooltips of the time and of the tokens', () => {
    expect(tookTip(468_000, 16, 'Dec 6')).toEqual(['7m48s', 'run #16 · Dec 6'])
    expect(tokensTip(412_000, 61_000, 16)).toEqual(['473k tokens', 'run #16 · 412k in · 61k out'])
    expect(tokensTip(900, 50, 2)).toEqual(['950 tokens', 'run #2 · 900 in · 50 out'])
  })
})
