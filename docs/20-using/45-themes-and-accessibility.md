# Themes and accessibility

The app wears the look a person chooses for it, and the choices are theirs alone: they are kept in the browser, not on the platform, and no one else sees them. This page is the three choices, where they are, what they do when none is made, how the sidebar behaves on a wide screen and on a narrow one, and the keys of the pages' grid and widgets.

## The three choices

Your name, at the right of the header, opens a menu. Under your name and how you signed in it holds three groups of choices, and `Sign out` last:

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

## The sidebar

On a screen of 1,024 pixels or more, the sidebar is on the left, with the project switcher, the organization's pages, the current project's, and for an admin the administration. The first button of the header hides it to a column of icons, each with its name in a tooltip, and shows it again; the choice is kept in this browser under `qp-sidebar`.

Under 1,024 pixels the sidebar is a sheet. The same button, named `Open the menu`, opens it from the left; a choice of a page closes it, and so does `Close the menu`, `escape` or a press outside it. Under 640 pixels, your name in the header shrinks to your initials, and the breadcrumbs keep the current page alone, with the pages before it behind a button named `Earlier pages`. The first link of every page, `Skip to the page`, is the first stop of the keyboard and takes it to the page's content.

## The keyboard

Every control of the app is reached and worked by keyboard, in the order it is read, and a control that has the focus is outlined. The app binds no single-letter key of its own: a letter typed in a field is the field's, and every decision of a finding is a button, on the queue's rows and on the finding's page, where `Previous` and `Next` are links (disabled buttons at the ends of the list, where there is no finding to go to). Only the kit's widgets (menus, dialogs, selects, tabs, radio groups and the toasts), the grid and a chart's tooltip listen for keys.

### The queue's grid

The queue is a data grid with one tab stop: `Tab` enters it at the last control the focus was on, or the first, and leaves it at the next `Tab`. Inside, the arrows move the focus:

| Key | Does |
| --- | --- |
| `Up`, `Down` | Move a row, keeping the column; `Up` from the first row reaches the header, whose `Level` and `Seen` buttons sort |
| `Left`, `Right` | Move among the row's checkbox, claim link and menu button |
| `Home`, `End` | Go to the first and the last control of the row |
| `Ctrl+Home`, `Ctrl+End` | Go to the first and the last row loaded |
| `Page Up`, `Page Down` | Move 10 rows; past the last row loaded, they read the next page and go on |
| `Space` | Ticks the checkbox in focus |
| `Shift+Space` | Selects the row from any of its controls |
| `Enter` | Follows the claim's link, or opens the row's menu from its button |

A click with `Shift` on a row's checkbox selects the rows from the last one ticked. While a menu or a dialog is open, the grid takes none of these keys. Whatever closes (the bulk bar after a decision, a toast's `Undo`, a dialog) leaves the focus on a control that is still there: the grid when what held it is gone, the button that opened a dialog when it is not. On a finding's page, a decision that replaces the button pressed (`Mark true` by `Set back to undecided`, `Resolve` by `Reopen`) leaves the focus on the button that takes its place. While the bulk bar shows, the page keeps room for it, so that a focused control is never under it.

### Menus, dialogs, selects and toasts

| Widget | Keys |
| --- | --- |
| A menu (a row's `Triage #<n>`, your name's) | `Enter`, `Space` or `Down` opens it; `Up` and `Down` move, a letter jumps to the item that begins with it, `Enter` chooses, `Escape` closes and gives the focus back to its button |
| A dialog | Holds the focus while it is open; `Tab` and `Shift+Tab` go round it, `Escape` closes it, and the focus goes back to what opened it |
| A choice of radio buttons (the reason of a dialog) | `Tab` enters the group, the arrows choose |
| A select (`Status`, `Judgement`, `Sort`) | The browser's own: `Up`, `Down`, a letter, `Enter` |
| A switch (`Show discarded findings`) | `Space` |
| The toasts | `Alt+T` moves the focus to them, where `Undo` is a button; a toast with an action stays 8 seconds, and waits while the pointer is over it or the focus is in it |

## Next

[What the platform bounds](../30-security/10-the-boundary.md)
