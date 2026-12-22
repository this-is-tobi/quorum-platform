import { numbered } from './values'

/**
 * What the dialog that suppresses a finding says (the design's 5.5): its title with the finding's number, what a suppression
 * hides, the date its days end on, the re-checks that lift it before, the admin's choice of one that never expires, and the note.
 */
export const suppressDialog = {
  title: (number: number) => `Suppress ${numbered(number)}`,
  what: 'A suppressed finding leaves the queue until its suppression ends. It hides this finding alone.',
  until: (date: string, days: number) => `Until ${date} (${days} ${days === 1 ? 'day' : 'days'}, the organization's setting)`,
  rechecks: {
    legend: 'Re-check',
    options: [
      { value: 'row', words: 'When its row changes: the line of code it cites' },
      { value: 'file', words: 'When its file changes: any line of it' },
      { value: 'date', words: 'On the date alone' },
    ],
  },
  never: 'Never expire (a re-check is then needed)',
  /** What the dialog's date line says while `never` is checked, in place of the date. */
  neverExpires: 'It never expires.',
  /** What the platform says of a suppression that never expires and has no re-check, said before it is asked. */
  neverNeedsRecheck: 'A suppression that never expires needs a re-check: its row or its file.',
  note: 'Note',
  cancel: 'Cancel',
  record: 'Suppress',
} as const
