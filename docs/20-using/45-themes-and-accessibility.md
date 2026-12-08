# Themes and accessibility

The app wears the look a person chooses for it, and the choices are theirs alone: they are kept in the browser, not on the platform, and no one else sees them. This page is the three choices, where they are, what they do when none is made, and how the sidebar behaves on a wide screen and on a narrow one.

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

While no theme is chosen, or `System` is, the page follows the system's: dark when the system asks for dark, light otherwise, and it changes with the system. While no contrast is chosen, the page asks for `More` when the system asks for more contrast (`prefers-contrast`), and the menu checks it. Choosing `Light`, `Dark` or `Standard` says what you want, and the system's preference no longer decides that one. Under reduced motion (`prefers-reduced-motion`) nothing moves: what changes does so in a blink.

Every pair of text and background the app draws is held to the contrast of WCAG 2.2 level AA in all four looks, light and dark each with standard and with more contrast, and the browser suite checks every page with an automated checker in all four.

## The sidebar

On a screen of 1,024 pixels or more, the sidebar is on the left, with the project switcher, the organization's pages, the current project's, and for an admin the administration. The first button of the header hides it to a column of icons, each with its name in a tooltip, and shows it again; the choice is kept in this browser under `qp-sidebar`.

Under 1,024 pixels the sidebar is a sheet. The same button, named `Open the menu`, opens it from the left; a choice of a page closes it, and so does `Close the menu`, `escape` or a press outside it. Under 640 pixels, your name in the header shrinks to your initials, and the breadcrumbs keep the current page alone, with the pages before it behind a button named `Earlier pages`. The first link of every page, `Skip to the page`, is the first stop of the keyboard and takes it to the page's content.

## Next

[What the platform bounds](../30-security/10-the-boundary.md)
