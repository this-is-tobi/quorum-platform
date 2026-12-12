import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { noRunsYet, runCells, runsColumns, runsLine, runsNone, runsTable, runsTitle, showMoreRuns, statusBadge } from './runs'

type Row = components['schemas']['RunRow']

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const row = (extra: Partial<Row> = {}): Row => ({ number: 16, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '0.18.0', receivedAt: '2026-12-06T10:00:00Z', status: 'read', kept: 4, new: 3, gaps: 0, source: range, view: 'full', durationMs: 468_000, tokensIn: 412_000, tokensOut: 61_000, ...extra })

describe('the words of the runs page (5.6)', () => {
  it('names the page and its columns as the design does', () => {
    expect(runsTitle).toBe('Runs')
    expect(runsColumns).toEqual({ run: 'Run', source: 'Source', quorum: 'quorum', provenance: 'Provenance', received: 'Received', kept: 'Kept', gaps: 'Gaps', took: 'Took', tokens: 'Tokens', status: 'Status' })
    expect(showMoreRuns).toBe('Show more runs')
    expect(noRunsYet.title).toBe('No run yet.')
    expect(runsTable('acme-payments')).toEqual({ label: 'Runs of acme-payments', caption: 'Runs of acme-payments, newest first' })
    expect(runsNone).toEqual({ none: 'none', withheld: 'withheld', dash: '—' })
  })

  it('words the line: the project and its runs, then those not read and those refused, only when there are any', () => {
    expect(runsLine('acme-payments', 16, 1, 0)).toBe('acme-payments · 16 runs · 1 stored, not read')
    expect(runsLine('acme-payments', 1, 0, 0)).toBe('acme-payments · 1 run')
    expect(runsLine('acme-payments', 1204, 3, 2)).toBe('acme-payments · 1,204 runs · 3 stored, not read · 2 refused when read')
    expect(runsLine('acme-payments', 5, 0, 1)).toBe('acme-payments · 5 runs · 1 refused when read')
    expect(runsLine('acme-payments', 0, 0, 0)).toBe('acme-payments · 0 runs')
  })

  it('badges only a run that was not read, each with its icon and tone', () => {
    expect(statusBadge('read')).toBeUndefined()
    expect(statusBadge('stored-unread')).toEqual({ label: 'stored, not read', icon: 'clock', tone: 'warning' })
    expect(statusBadge('refused')).toEqual({ label: 'refused when read', icon: 'octagon-x', tone: 'critical' })
  })

  it('words the cells of a run that was read', () => {
    expect(runCells(row())).toEqual({
      source: `range ${'a'.repeat(7)}...${'c'.repeat(7)}`,
      provenance: 'uploaded by Ada',
      kept: '4 · 3 new',
      gaps: { text: 'none', count: 0 },
      took: '7m48s',
      tokens: '412k in · 61k out',
      quiet: { kept: false, gaps: true, took: false, tokens: false },
    })
    expect(runCells(row({ gaps: 2 })).gaps).toEqual({ text: '2', count: 2 })
    expect(runCells(row({ kept: 1204, new: 0 })).kept).toBe('1,204 · 0 new')
  })

  it('says withheld for the tokens of a public view, and a dash for a full result that states none', () => {
    expect(runCells(row({ view: 'public', tokensIn: undefined, tokensOut: undefined })).tokens).toBe('withheld')
    expect(runCells(row({ view: 'full', tokensIn: undefined, tokensOut: undefined })).tokens).toBe('—')
    expect(runCells(row({ durationMs: undefined })).took).toBe('—')
  })

  it('has a dash in every cell of a run nothing was read of', () => {
    const unread = runCells(row({ status: 'stored-unread', source: undefined, kept: 0, new: 0, gaps: undefined, durationMs: undefined, tokensIn: undefined, tokensOut: undefined }))

    expect(unread).toEqual({ source: '', provenance: 'uploaded by Ada', kept: '—', gaps: { text: '—', count: 0 }, took: '—', tokens: '—', quiet: { kept: true, gaps: true, took: true, tokens: true } })
    expect(runCells(row({ status: 'refused' })).kept).toBe('—')
  })
})

describe('the provenance cell', () => {
  const ci = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: '.github/workflows/quorum.yml', ref: 'refs/heads/main', event: 'push', commit: 'd'.repeat(40), runId: 1234, runAttempt: 1 }

  it('says who uploaded a run, and that a run was uploaded when no name is known', () => {
    expect(runCells(row()).provenance).toBe('uploaded by Ada')
    expect(runCells(row({ uploadedBy: '' })).provenance).toBe('uploaded')
  })

  it('says a CI run by what started it, as the run page words the event', () => {
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: ci })).provenance).toBe('CI · push to main')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: { ...ci, ref: 'refs/tags/v1.2.0' } })).provenance).toBe('CI · push of tag v1.2.0')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: { ...ci, event: 'pull_request', ref: 'refs/pull/231/merge', pullRequest: 231 } })).provenance).toBe('CI · pull request 231')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: { ...ci, event: 'schedule' } })).provenance).toBe('CI · schedule on main')
    expect(runCells(row({ provenance: 'ci', uploadedBy: '', claims: { ...ci, event: 'workflow_dispatch' } })).provenance).toBe('CI · run by hand on main')
  })

  it('says the words of a run it has no claims of, as the run page does', () => {
    expect(runCells(row({ provenance: 'ci', uploadedBy: '' })).provenance).toBe('sent by CI')
    expect(runCells(row({ provenance: 'runner', uploadedBy: '' })).provenance).toBe('run by a runner')
  })

  it('says the provenance of a run nothing was read of', () => {
    expect(runCells(row({ status: 'stored-unread', provenance: 'ci', uploadedBy: '', claims: ci })).provenance).toBe('CI · push to main')
  })
})
