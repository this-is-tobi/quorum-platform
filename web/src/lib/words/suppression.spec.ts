import { describe, expect, it } from 'vitest'
import { suppressDialog } from './suppression'

describe('the suppress dialog\'s words', () => {
  it('titles the dialog with the finding and says what a suppression hides', () => {
    expect(suppressDialog.title(123)).toBe('Suppress #123')
    expect(suppressDialog.what).toBe('A suppressed finding leaves the queue until its suppression ends. It hides this finding alone.')
  })

  it('says the date the days end on, in the organization\'s setting', () => {
    expect(suppressDialog.until('2027-06-09', 180)).toBe('Until 2027-06-09 (180 days, the organization\'s setting)')
    expect(suppressDialog.until('2026-12-11', 1)).toBe('Until 2026-12-11 (1 day, the organization\'s setting)')
  })

  it('names the re-checks, the one an admin\'s suppression that never expires needs, and the buttons', () => {
    expect(suppressDialog.rechecks).toEqual({
      legend: 'Re-check',
      options: [
        { value: 'row', words: 'When its row changes: the line of code it cites' },
        { value: 'file', words: 'When its file changes: any line of it' },
        { value: 'date', words: 'On the date alone' },
      ],
    })
    expect(suppressDialog.never).toBe('Never expire (a re-check is then needed)')
    expect(suppressDialog.neverExpires).toBe('It never expires.')
    expect(suppressDialog.neverNeedsRecheck).toBe('A suppression that never expires needs a re-check: its row or its file.')
    expect([suppressDialog.note, suppressDialog.cancel, suppressDialog.record]).toEqual(['Note', 'Cancel', 'Suppress'])
  })
})
