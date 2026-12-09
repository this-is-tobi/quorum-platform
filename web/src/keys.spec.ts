// @vitest-environment node
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

// The app binds no key of its own (Decision 22: every action is a button, and every control answers the keys its role
// promises through the kit). The rule matches the words of listening for a key (`keydown`, `keyup`, `keypress`, VueUse's
// `onKeyStroke`, `onKeyDown`, `onKeyUp` and `useMagicKeys`) anywhere in a source file, in a comment too, not what a file
// does with them. Only these places say them:
//   - components/ui/**: the vendored kit, which Reka UI's keyboard model (menus, dialogs, selects, tabs) works through;
//   - components/DataTable.vue: the grid's own arrow keys and Home and End, the keyboard model of a grid (ARIA APG);
//   - components/charts/ChartTooltip.vue: Escape on `document` while a tooltip shows, so that content shown on hover or
//     focus can be dismissed without moving the pointer or the focus (WCAG 1.4.13).
// `visibilitychange` in useStats is a page event, not a key, and the rule does not match it. A new listener belongs in
// one of these files, or in this list with its reason.
const allowed = [
  /^components\/ui\//,
  /^components\/DataTable\.vue$/,
  /^components\/charts\/ChartTooltip\.vue$/,
]

const listens = /keydown|keyup|keypress|onKeyStroke|useMagicKeys/i

/** The paths (under src, with `/`) of the files that name a way to listen for a key and are not on the list. */
function offenders(files: Map<string, string>): string[] {
  return [...files]
    .filter(([path, text]) => listens.test(text) && !allowed.some(pattern => pattern.test(path)))
    .map(([path]) => path)
    .sort()
}

function sources(directory: string, root = directory): Map<string, string> {
  const found = new Map<string, string>()
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) {
      sources(path, root).forEach((text, name) => found.set(name, text))
    } else if (/\.(?:vue|ts)$/.test(entry.name) && !entry.name.endsWith('.spec.ts')) {
      found.set(relative(root, path).split(sep).join('/'), readFileSync(path, 'utf8'))
    }
  }
  return found
}

describe('the keys the app binds', () => {
  it('are bound in the kit, the grid and the chart tooltip alone', () => {
    const src = fileURLToPath(new URL('.', import.meta.url))

    expect(offenders(sources(src))).toEqual([])
  })

  it('fails a file outside the list that listens for a key, and names its path', () => {
    const files = new Map([
      ['components/DataTable.vue', '@keydown.capture="onKeydown"'],
      ['components/ui/dialog/DialogContent.vue', 'onKeydown'],
      ['pages/FindingPage.vue', '<section @keydown="next">'],
      ['composables/useShortcut.ts', 'document.addEventListener(\'keydown\', handler)'],
      ['composables/useRelease.ts', 'window.addEventListener(\'keyup\', handler)'],
      ['composables/useChar.ts', 'el.onkeypress = handler'],
      ['composables/useHotkey.ts', 'onKeyStroke(\'u\', undo)'],
      ['composables/useDown.ts', 'onKeyDown(\'u\', undo)'],
      ['composables/useUp.ts', 'onKeyUp(\'u\', undo)'],
      ['composables/useChord.ts', 'const keys = useMagicKeys()'],
      ['composables/useStats.ts', 'document.addEventListener(\'visibilitychange\', refresh)'],
    ])

    expect(offenders(files)).toEqual(['composables/useChar.ts', 'composables/useChord.ts', 'composables/useDown.ts', 'composables/useHotkey.ts', 'composables/useRelease.ts', 'composables/useShortcut.ts', 'composables/useUp.ts', 'pages/FindingPage.vue'])
  })
})
