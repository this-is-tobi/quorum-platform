# Themes and accessibility

The app wears the look a person chooses for it, and the choices are theirs alone: they are kept in the browser, not on the platform, and no one else sees them. This page is the three choices, where they are, what they do when none is made, what the bar at the top holds on a wide screen and on a narrow one, and the keys of the pages' grid and widgets.

## The three choices

Your name, at the right of the bar, opens a menu. Under your name and how you signed in it holds three groups of choices, then `Sign out`, and at its foot two quiet lines that say which releases of quorum the platform reads (`Reads quorum 0.18.0–0.22.x`) and the platform's own version (`quorum-platform 0.5.0`):

| Group | Choices | What it changes |
| --- | --- | --- |
| `Theme` | `System`, `Light`, `Dark` | The colours of every page |
| `Contrast` | `Standard`, `More` | How far the text, the borders and the marks of a chart stand out from their background; with `More`, a chart's marks get an outline of the text's colour |
| `Density` | `Comfortable`, `Compact` | The height of a row, where a table follows it: 44 pixels, or 32 |

A choice applies at once, and the menu closes. Nothing pops up to say so: a screen reader is told in words, `Theme is now Dark.`, without its focus moving.

## Where they are kept

Each choice is a key of this browser's storage: `qp-theme` (`light` or `dark`), `qp-contrast` (`standard` or `more`) and `qp-density` (`compact`). A page reads them before it first draws, so a dark theme never flashes light. Another browser, another profile or a private window starts with none, and a browser that refuses to keep them lets a choice last as long as the page.

## What the system chooses

While no theme is chosen, or `System` is, the page follows the system's: dark when the system asks for dark, light otherwise, and it changes with the system. While no contrast is chosen, the page asks for `More` when the system asks for more contrast (`prefers-contrast`), and the menu checks it. Choosing `Light`, `Dark` or `Standard` says what you want, and the system's preference no longer decides that one. Under reduced motion (`prefers-reduced-motion`) nothing moves: what changes does so in a blink. Under reduced transparency (`prefers-reduced-transparency`) a dialog's backdrop is not blurred.

Every pair of text and background the app draws is held to the contrast of WCAG 2.2 level AA in all four looks, light and dark each with standard and with more contrast, and the browser suite checks every page with an automated checker in all four.

A judgement and a lens's vote are each drawn as a shape of their own, beside their words, so that colour is not all that tells them apart.

## The size of the text

The app follows the browser's own font size: every size of text, the room beside it and the widths at which the layout changes grow with it, so a browser set to larger letters draws the narrow layouts sooner, as a zoom does. A width in pixels on these pages is the one at the usual 16 pixels of text. What a chart draws keeps its pixels.

Where the window holds fewer than 18 times the size of the text, as a phone's does with letters twice the size, buttons wrap their words, rows and forms stack, long names and addresses break, the figure of a half circle stands under its seats, a graph's seats and a folder's name take the whole width, an entry of the audit log ends with its number, and the bar of bulk triage stands at the end of the list instead of sticking at the foot of the window.

## The bar

A bar at the top of every page holds the platform's name, which leads to the projects page, then, on a project's pages, `/` and the project switcher, then the pages in words, and your name. Outside a project the pages are the organization's: `Projects`, `Findings`, and for an admin `Members`, `Teams`, `Platform` and `Audit log`. Inside one they are the project's: `Dashboard`, `Findings` with the count of what is still undecided, `Runs`, `Blind labels` for whoever may judge, `Upload` and `Settings`. The page you are on, or the one it was opened from, sits in a filled pill and is marked as the current page to a screen reader. A finding, a run and a team have a line above their title that leads back to their list. The bar scrolls away with the page, and never covers what has the focus.

A project's name that the bar has no room for is cut short; a tooltip then says it whole to the pointer and to the keyboard, and a screen reader reads it whole.

Under 940 pixels the pages are behind a button named `Menu`. A choice of a page closes it, and so do a press outside it and `escape`, which gives the focus back to the button. Under 640 pixels your name shrinks to your initials. Under 560, and from 940 to 1,160 where the pages need the room, the platform's name shows its mark alone, its words still read by a screen reader. The first link of every page, `Skip to the page`, is the first stop of the keyboard and takes it to the page's content.

## The keyboard

Every control of the app is reached and worked by keyboard, in the order it is read, and a control that has the focus is outlined. The app binds no single-letter key of its own: a letter typed in a field is the field's, and every decision of a finding is made with a button, on the queue's rows and on the finding's page, whose judgement is a choice of radio buttons and one button that records it, and where `Previous` and `Next` are links (disabled buttons at the ends of the list, where there is no finding to go to). Only the kit's widgets (menus, dialogs, selects, tabs, radio groups and the toasts), the grid and a chart's tooltip listen for keys. A button that waits for its own request is marked busy (`aria-disabled`, with `aria-busy`), not disabled, so that the focus stays on it until the answer comes, and a press on it does nothing.

### The queue's grid

The queue's list is a data grid with one tab stop: `Tab` enters it at the last control the focus was on, or the first, and leaves it at the next `Tab`. Ordered by file, a file's heading is a row of the grid that no key stops on. Inside, the arrows move the focus:

| Key | Does |
| --- | --- |
| `Up`, `Down` | Move a finding, keeping the column; `Up` from the first reaches `Select all shown` |
| `Left`, `Right` | Move among the row's checkbox, claim link and menu button |
| `Home`, `End` | Go to the first and the last control of the row |
| `Ctrl+Home`, `Ctrl+End` | Go to the first and the last row loaded |
| `Page Up`, `Page Down` | Move 10 rows; past the last row loaded, they read the next page and go on |
| `Space` | Ticks the checkbox in focus |
| `Shift+Space` | Selects the row from any of its controls |
| `Enter` | Follows the claim's link, or opens the row's menu from its button |

A click with `Shift` on a row's checkbox selects the rows from the last one ticked. While a menu or a dialog is open, the grid takes none of these keys. Whatever closes (the bulk bar after a decision, a toast's `Undo`, a dialog) leaves the focus on a control that is still there: the grid when what held it is gone, the button that opened a dialog when it is not. On a finding's page, a decision that replaces what was pressed (the form by `Judge it again`, `Resolve` by `Reopen`, `Suppress` by `Lift the suppression`) leaves the focus on what takes its place. While the bulk bar sticks at the foot of the window, the page keeps room for it, so that a focused control is never under it.

### Menus, dialogs, selects and toasts

| Widget | Keys |
| --- | --- |
| A menu (a row's `Triage #<n>`, your name's) | `Enter`, `Space` or `Down` opens it; `Up` and `Down` move, a letter jumps to the item that begins with it, `Enter` chooses, `Escape` closes and gives the focus back to its button |
| A dialog | Holds the focus while it is open; `Tab` and `Shift+Tab` go round it, `Escape` closes it, and the focus goes back to what opened it |
| A choice of radio buttons (the judgement of a finding's page, the reason of a judgement) | `Tab` enters the group, the arrows choose |
| A select (`Judgement`, `Order`, `Status`) | The browser's own: `Up`, `Down`, a letter, `Enter` |
| A checkbox (`Show discarded findings`) | `Space` |
| The toasts | `Alt+T` moves the focus to them, where `Undo` is a button; a toast with an action stays 8 seconds, and waits while the pointer is over it or the focus is in it |

## How it is checked

The browser suite holds the accessibility of the app to what this page says, in Chromium, with the rest of it in Firefox and WebKit:

- **An automated checker on every view.** Axe, with the tags `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa` and `wcag22aa`, reads every page of the app, and each page's empty and error states, every dialog and menu open once, and each chart in its `Table` view as well. It reads them in the light and the dark theme, each at standard and at more contrast, at 1,280 and at 375 pixels wide (the bar's open menu at 375, which alone has it), and a single violation fails the suite, with the view and the combination in the test's title. In Firefox and WebKit it reads each view once, in the light theme at standard contrast at 1,280 pixels (the menu at 375), but Firefox skips the views that draw a finding, a claim to label, an empty export, a run, a project's upload form or settings, the platform page or the audit log, whose scan crashes it.
- **The keyboard paths.** A finding is judged from the queue and on its own page, a batch of ten is judged from the bulk bar, a finding is opened from the dashboard and a project is chosen in the switcher, each with `Tab`, `Enter`, `Space`, `Escape` and the arrows alone, and the focus stays on a decision's button while it is recorded, on the finding's page and on the bulk bar, in the three browsers.
- **Focus is never hidden.** Tabbing through the queue with ten rows selected, and through the dashboard, no control that has the focus lies outside the window, under the header or under the bulk bar (WCAG 2.4.11).
- **Targets.** Every button and link of every view is at least 24 by 24 pixels, or no other target or undersized target's circle of 24 pixels meets it (WCAG 2.5.8). A mark of a chart is the one kind left out, since the same link is in the `Table` view of its card.
- **Forced colours.** With `forced-colors: active`, each mark of a chart wears its pattern: a true judgement's, a false one's and a not exploitable one's, and an undecided one is the page's own background colour, since a colour no longer tells them apart. The words of a chart and the labels' meter take the system's colours. A box that is ticked says it with its mark, drawn in the text's colour, and of a row of choices, such as a graph's `Chart` and `Table` or the tabs of a page, the chosen one alone has an edge.
- **Larger text.** With the browser's own font size at 32 pixels, twice the usual, no view at 1,280 or 375 pixels wide scrolls sideways but in a block of code, no button's words are cut (a name shortened with an ellipsis aside), no menu reaches past the window, and no half circle's figure lies over a seat. Chromium alone lets a test set that size.
- **Reduced motion.** With `prefers-reduced-motion: reduce`, no animation is running once a view is drawn, and no element eases a transform for longer than a blink.

## Next

[What the platform bounds](../30-security/10-the-boundary.md)
