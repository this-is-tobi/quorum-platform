import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { coveredAndCost, noRunsYet, runCells, runsColumns, runsLine, runsNone, runsTable, runsTitle, showMoreRuns } from './runs'

type Row = components['schemas']['RunRow']

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const row = (extra: Partial<Row> = {}): Row => ({ number: 16, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '0.18.0', receivedAt: '2026-12-06T10:00:00Z', status: 'read', kept: 4, new: 3, gaps: 0, source: range, view: 'full', durationMs: 468_000, tokensIn: 412_000, tokensOut: 61_000, ...extra })
const ci = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: '.github/workflows/quorum.yml', ref: 'refs/heads/main', event: 'push', commit: 'd'.repeat(40), runId: 1234, runAttempt: 1 }
const unread = (extra: Partial<Row> = {}) => row({ status: 'stored-unread', source: undefined, view: undefined, kept: 0, new: 0, gaps: undefined, durationMs: undefined, tokensIn: undefined, tokensOut: undefined, ...extra })

describe('the words of the runs page', () => {
  it('names the page, its columns and the heading of its graphs', () => {
    expect(runsTitle).toBe('Runs')
    expect(runsColumns).toEqual({ run: 'Run', read: 'What it read', quorum: 'quorum', when: 'When', took: 'Took', tokens: 'Tokens', kept: 'Kept', new: 'New', state: 'State' })
    expect(coveredAndCost).toBe('What they covered and cost')
    expect(showMoreRuns).toBe('Show more runs')
    expect(noRunsYet.title).toBe('No run yet.')
    expect(runsTable('acme-payments')).toEqual({ label: 'Runs of acme-payments', caption: 'Runs of acme-payments, newest first' })
    expect(runsNone).toEqual({ withheld: 'withheld', dash: '—' })
  })

  it('counts the runs, then those not read and those refused, only when there are any, and names no project', () => {
    expect(runsLine(24, 1, 1)).toBe('24 runs · 1 stored, not read · 1 refused when read')
    expect(runsLine(16, 1, 0)).toBe('16 runs · 1 stored, not read')
    expect(runsLine(1, 0, 0)).toBe('1 run')
    expect(runsLine(1204, 3, 2)).toBe('1,204 runs · 3 stored, not read · 2 refused when read')
    expect(runsLine(5, 0, 1)).toBe('5 runs · 1 refused when read')
    expect(runsLine(0, 0, 0)).toBe('0 runs')
  })

  it('writes a read run\'s cells: what it read, who sent it, its time, its tokens, what it kept and how much of that is new', () => {
    expect(runCells(row())).toEqual({
      source: 'range aaaaaaa...ccccccc',
      sender: 'uploaded by Ada',
      took: '7m48s',
      tokens: '412k in · 61k out',
      kept: '4',
      new: '3',
      state: 'read whole',
      quiet: { source: false, took: false, tokens: false, kept: false, new: false },
    })
    expect(runCells(row({ kept: 1204, new: 1003 }))).toMatchObject({ kept: '1,204', new: '1,003' })
  })

  it('draws a zero quietly, of what is kept as of what is new', () => {
    expect(runCells(row({ new: 0 }))).toMatchObject({ new: '0', quiet: { new: true, kept: false } })
    expect(runCells(row({ kept: 0, new: 0 }))).toMatchObject({ kept: '0', new: '0', quiet: { new: true, kept: true } })
  })

  it('says a run\'s state: read whole, its gaps, stored and not read, or refused when read', () => {
    expect(runCells(row()).state).toBe('read whole')
    expect(runCells(row({ gaps: 1 })).state).toBe('1 gap')
    expect(runCells(row({ gaps: 3 })).state).toBe('3 gaps')
    expect(runCells(row({ gaps: 1204 })).state).toBe('1,204 gaps')
    expect(runCells(unread()).state).toBe('stored, not read')
    expect(runCells(row({ status: 'refused', gaps: undefined })).state).toBe('refused when read')
  })

  it('says withheld where a public view holds no tokens, and a dash where a figure is missing', () => {
    expect(runCells(row({ view: 'public', tokensIn: undefined, tokensOut: undefined }))).toMatchObject({ tokens: 'withheld', quiet: { tokens: true } })
    expect(runCells(row({ view: 'full', tokensIn: undefined, tokensOut: undefined }))).toMatchObject({ tokens: '—', quiet: { tokens: true } })
    expect(runCells(row({ durationMs: undefined }))).toMatchObject({ took: '—', quiet: { took: true } })
  })

  it('writes a dash in every figure of a run that was not read', () => {
    for (const notRead of [unread(), row({ status: 'refused', source: undefined, view: undefined, tokensIn: undefined, tokensOut: undefined })]) {
      expect(runCells(notRead)).toMatchObject({ source: '—', took: '—', tokens: '—', kept: '—', new: '—', quiet: { source: true, took: true, tokens: true, kept: true, new: true } })
    }
  })

  it('says who sent a run: the person who uploaded it, the CI job that submitted it, or a runner', () => {
    expect(runCells(row({ uploadedBy: '' })).sender).toBe('uploaded')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: ci })).sender).toBe('CI · push to main')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: { ...ci, ref: 'refs/tags/v1.2.0' } })).sender).toBe('CI · push of tag v1.2.0')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: { ...ci, event: 'pull_request', ref: 'refs/pull/231/merge', pullRequest: 231 } })).sender).toBe('CI · pull request 231')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: { ...ci, event: 'schedule' } })).sender).toBe('CI · schedule on main')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: { ...ci, event: 'workflow_dispatch' } })).sender).toBe('CI · run by hand on main')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '' })).sender).toBe('sent by CI')
    expect(runCells(row({ provenance: 'runner', uploadedBy: '' })).sender).toBe('run by a runner')
    expect(runCells(unread({ provenance: 'ci', uploadedBy: '', claims: ci })).sender).toBe('CI · push to main')
  })
})
