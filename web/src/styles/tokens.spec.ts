// @vitest-environment node
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const srcDir = fileURLToPath(new URL('..', import.meta.url))
const css = readFileSync(join(srcDir, 'styles/tokens.css'), 'utf8')

interface Block { media: string | undefined, selector: string, declarations: Map<string, string> }

function declarationsOf(body: string): Map<string, string> {
  const declarations = new Map<string, string>()
  for (const declaration of body.split(';')) {
    const [name, ...value] = declaration.split(':')
    if (name?.trim()) {
      declarations.set(name.trim(), value.join(':').trim())
    }
  }
  return declarations
}

// The rules of tokens.css, each with the media condition it sits in; comments are dropped.
function blocksOf(text: string): Block[] {
  const blocks: Block[] = []
  const open: string[] = []
  let buffer = ''
  for (const char of text.replaceAll(/\/\*[\s\S]*?\*\//g, '')) {
    if (char === '{') {
      open.push(buffer.trim())
      buffer = ''
    } else if (char === '}') {
      const prelude = open.pop()!
      if (!prelude.startsWith('@')) {
        blocks.push({ media: open.at(-1)?.replace('@media ', ''), selector: prelude, declarations: declarationsOf(buffer) })
      }
      buffer = ''
    } else {
      buffer += char
    }
  }
  return blocks
}

const palettes = ['light', 'dark', 'light more', 'dark more'] as const
type Palette = typeof palettes[number]

// The design's 3.1: each role, with its value in the four palettes in the order above.
const roles: Record<string, [string, string, string, string]> = {
  '--background': ['#eff2f5', '#0d1117', '#ffffff', '#010409'],
  '--card': ['#ffffff', '#151b23', '#ffffff', '#010409'],
  '--popover': ['#ffffff', '#151b23', '#ffffff', '#010409'],
  '--muted': ['#f6f8fa', '#1c232c', '#eff2f5', '#151b23'],
  '--secondary': ['#f6f8fa', '#1c232c', '#eff2f5', '#151b23'],
  '--accent': ['#f6f8fa', '#1c232c', '#eff2f5', '#151b23'],
  '--border': ['#d1d9e0', '#30363d', '#59636e', '#9198a1'],
  '--input': ['#818b98', '#6b727c', '#454c54', '#b7bdc8'],
  '--muted-foreground': ['#59636e', '#9198a1', '#3b434b', '#c5cbd3'],
  '--foreground': ['#1f2328', '#f0f6fc', '#010409', '#ffffff'],
  '--card-foreground': ['#1f2328', '#f0f6fc', '#010409', '#ffffff'],
  '--popover-foreground': ['#1f2328', '#f0f6fc', '#010409', '#ffffff'],
  '--secondary-foreground': ['#1f2328', '#f0f6fc', '#010409', '#ffffff'],
  '--accent-foreground': ['#1f2328', '#f0f6fc', '#010409', '#ffffff'],
  '--primary': ['#1f2328', '#f0f6fc', '#010409', '#ffffff'],
  '--primary-foreground': ['#ffffff', '#151b23', '#ffffff', '#010409'],
  '--qp-link': ['#0969da', '#4493f8', '#023b95', '#91cbff'],
  '--ring': ['#0969da', '#4493f8', '#023b95', '#91cbff'],
  '--qp-selected': ['#eef4fd', '#1b2a3d', '#dbe9fc', '#182e4b'],
  '--qp-mark': ['#fff1b3', '#4a3a0c', '#ffe680', '#5c4700'],
  '--qp-mark-ink': ['#1f2328', '#f0f6fc', '#010409', '#ffffff'],
  // Only the palettes with more contrast draw a sheet's edge: in the others the page and the sheet differ already.
  '--qp-sheet-edge': ['transparent', 'transparent', '#59636e', '#9198a1'],
  '--destructive': ['#be1b2c', '#f85149', '#86061d', '#ff8a85'],
}

// The design's 3.2: the data colours, in the same order; more contrast changes them too.
const data: Record<string, [string, string, string, string]> = {
  '--qp-undecided': ['#b07a00', '#e3b341', '#8a5a00', '#ffd35c'],
  '--qp-true': ['#be1b2c', '#f85149', '#86061d', '#ff8a85'],
  '--qp-not-exploitable': ['#8250df', '#ab7df8', '#512598', '#cba6ff'],
  '--qp-false': ['#6a737d', '#8b949e', '#454c54', '#b7bdc8'],
  '--qp-count': ['#1f2328', '#f0f6fc', '#010409', '#ffffff'],
  '--qp-good': ['#1a7f37', '#3fb950', '#024c1a', '#4ae168'],
  '--qp-on': ['#ffffff', '#0d1117', '#ffffff', '#010409'],
}

const judgements = ['--qp-undecided', '--qp-true', '--qp-not-exploitable', '--qp-false']

// Every block that selects a palette: Decision 6's four, the system's three, and the two where a
// chosen theme or contrast meets the system's other preference (RD21).
const blockPalettes: [media: string | undefined, selector: string, palette: Palette][] = [
  [undefined, ':root', 'light'],
  [undefined, ':root[data-theme="dark"]', 'dark'],
  [undefined, ':root[data-contrast="more"]', 'light more'],
  [undefined, ':root[data-theme="dark"][data-contrast="more"]', 'dark more'],
  ['(prefers-color-scheme: dark)', ':root:not([data-theme])', 'dark'],
  ['(prefers-contrast: more)', ':root:not([data-contrast])', 'light more'],
  ['(prefers-color-scheme: dark) and (prefers-contrast: more)', ':root:not([data-theme]):not([data-contrast])', 'dark more'],
  ['(prefers-color-scheme: dark)', ':root:not([data-theme])[data-contrast="more"]', 'dark more'],
  ['(prefers-contrast: more)', ':root[data-theme="dark"]:not([data-contrast])', 'dark more'],
]

function expectedIn(palette: Palette): Map<string, string> {
  const index = palettes.indexOf(palette)
  const dark = palette.startsWith('dark')
  return new Map([
    ['color-scheme', dark ? 'dark' : 'light'],
    ...Object.entries(roles).map(([name, values]) => [name, values[index]!] as [string, string]),
    ...Object.entries(data).map(([name, values]) => [name, values[index]!] as [string, string]),
  ])
}

describe('tokens.css', () => {
  const blocks = blocksOf(css)

  it('holds exactly the blocks of the four palettes and the system\'s fallbacks', () => {
    expect(blocks.map(block => [block.media, block.selector])).toEqual(blockPalettes.map(([media, selector]) => [media, selector]))
  })

  it.each(blockPalettes)('gives every role and data colour of its palette in %s %s (%s)', (media, selector, palette) => {
    const block = blocks.find(candidate => candidate.media === media && candidate.selector === selector)!

    expect(Object.fromEntries(block.declarations)).toEqual(Object.fromEntries(expectedIn(palette)))
  })

  it.each(blockPalettes)('sets color-scheme to the palette\'s theme in %s %s (%s)', (media, selector, palette) => {
    const block = blocks.find(candidate => candidate.media === media && candidate.selector === selector)!

    expect(block.declarations.get('color-scheme')).toBe(palette.startsWith('dark') ? 'dark' : 'light')
  })
})

function channels(hex: string): [number, number, number] {
  return [1, 3, 5].map((start) => {
    const channel = Number.parseInt(hex.slice(start, start + 2), 16) / 255
    return channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
}

// WCAG 2's relative luminance and contrast ratio.
function luminance(hex: string): number {
  const [red, green, blue] = channels(hex)
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue
}

function ratio(first: string, second: string): number {
  const [light, dark] = [luminance(first), luminance(second)].sort((a, b) => b - a) as [number, number]
  return (light + 0.05) / (dark + 0.05)
}

function role(name: string, palette: number): string {
  return roles[name]![palette]!
}

describe('the contrast of the roles (the design\'s 3.1)', () => {
  // [pair, foreground, background, the table's figure in each palette, a control (3) or text (4.5, and 7 in more contrast)]
  const pairs: [string, string, string, [number, number, number, number], 'control' | 'text'][] = [
    ['text on the page', '--foreground', '--background', [14.06, 17.39, 20.54, 20.54], 'text'],
    ['text on a quiet fill', '--foreground', '--muted', [14.84, 14.55, 18.28, 17.31], 'text'],
    ['text on a selected row', '--foreground', '--qp-selected', [14.29, 13.35, 16.70, 13.71], 'text'],
    ['secondary text on the page', '--muted-foreground', '--background', [5.44, 6.50, 10.05, 12.57], 'text'],
    ['secondary text on a sheet', '--muted-foreground', '--card', [6.11, 5.94, 10.05, 12.57], 'text'],
    ['secondary text on a quiet fill', '--muted-foreground', '--muted', [5.74, 5.44, 8.94, 10.60], 'text'],
    ['secondary text on a selected row', '--muted-foreground', '--qp-selected', [5.53, 4.99, 8.17, 8.40], 'text'],
    ['a link on the page', '--qp-link', '--background', [4.62, 6.11, 10.18, 11.92], 'text'],
    ['a link on a sheet', '--qp-link', '--card', [5.19, 5.59, 10.18, 11.92], 'text'],
    ['a link on a quiet fill', '--qp-link', '--muted', [4.88, 5.11, 9.06, 10.05], 'text'],
    ['the cited line\'s text', '--qp-mark-ink', '--qp-mark', [13.91, 10.15, 16.51, 8.91], 'text'],
    ['an error\'s text on a sheet', '--destructive', '--card', [6.21, 5.16, 10.21, 9.02], 'text'],
    ['a destructive button\'s text under the pointer', '--destructive', '--muted', [5.83, 4.72, 9.08, 7.61], 'text'],
    ['the focus ring on the page', '--ring', '--background', [4.62, 6.11, 10.18, 11.92], 'control'],
    ['the focus ring on a sheet', '--ring', '--card', [5.19, 5.59, 10.18, 11.92], 'control'],
    ['the focus ring on a quiet fill', '--ring', '--muted', [4.88, 5.11, 9.06, 10.05], 'control'],
    ['the focus ring on a popup', '--ring', '--popover', [5.19, 5.59, 10.18, 11.92], 'control'],
    ['the focus ring on a selected row', '--ring', '--qp-selected', [4.70, 4.69, 8.28, 7.96], 'control'],
    ['a primary button\'s text', '--primary-foreground', '--primary', [15.80, 15.91, 20.54, 20.54], 'text'],
    ['a control\'s edge on a sheet', '--input', '--card', [3.45, 3.56, 8.70, 10.88], 'control'],
    ['a control\'s edge on a quiet fill', '--input', '--muted', [3.24, 3.26, 7.74, 9.17], 'control'],
  ]

  it.each(pairs)('%s is the table\'s figure in each palette, and clears its threshold', (_pair, foreground, background, figures, kind) => {
    palettes.forEach((name, palette) => {
      const found = ratio(role(foreground, palette), role(background, palette))
      const threshold = kind === 'control' ? 3 : name.endsWith('more') ? 7 : 4.5

      expect(found.toFixed(2), `${name}: ${foreground} on ${background}`).toBe(figures[palette]!.toFixed(2))
      expect(found, `${name}: ${foreground} on ${background}`).toBeGreaterThanOrEqual(threshold)
    })
  })

  it('gives the judgements the table\'s ratios on a sheet (the design\'s 3.2)', () => {
    const figures: [number, number, number, number][] = [
      [3.73, 6.21, 5.05, 4.82],
      [8.90, 5.16, 5.79, 5.63],
      [5.93, 10.21, 10.16, 8.70],
      [14.40, 9.02, 10.21, 10.88],
    ]

    palettes.forEach((name, palette) => {
      const found = judgements.map(judgement => ratio(data[judgement]![palette]!, role('--card', palette)))

      expect(found.map(value => value.toFixed(2)), name).toEqual(figures[palette]!.map(value => value.toFixed(2)))
      for (const value of found) {
        expect(value, name).toBeGreaterThanOrEqual(name.endsWith('more') ? 4.5 : 3)
      }
    })
  })

  it('writes on a control filled in the link\'s colour in a text that reads', () => {
    palettes.forEach((name, palette) => {
      expect(ratio(data['--qp-on']![palette]!, role('--qp-link', palette)), name).toBeGreaterThanOrEqual(name.endsWith('more') ? 7 : 4.5)
    })
  })

  it('draws the sign inside a run\'s filled mark so that it stands out from it', () => {
    palettes.forEach((name, palette) => {
      for (const fill of ['--qp-good', '--qp-undecided', '--qp-true']) {
        expect(ratio(data['--qp-on']![palette]!, data[fill]![palette]!), `${name}: ${fill}`).toBeGreaterThanOrEqual(3)
      }
    })
  })

  // The charts write a count inside a piece in `--qp-on` on a true one; the other counted pieces are the cited line's and the primary button's pairs.
  it('writes the count inside a true piece in a text that reads', () => {
    palettes.forEach((name, palette) => {
      expect(ratio(data['--qp-on']![palette]!, data['--qp-true']![palette]!), name).toBeGreaterThanOrEqual(name.endsWith('more') ? 7 : 4.5)
    })
  })
})

// Machado, Oliveira and Fernandes (2009) at full severity, on linear sRGB.
const sights = {
  protan: [[0.152286, 1.052583, -0.204868], [0.114503, 0.786281, 0.099216], [-0.003882, -0.048116, 1.051998]],
  deutan: [[0.367322, 0.860646, -0.227968], [0.280085, 0.672501, 0.047413], [-0.011820, 0.042940, 0.968881]],
} as const

// A colour as that sight sees it, in Ottosson's OKLab.
function seen(hex: string, sight: keyof typeof sights): [number, number, number] {
  const linear = channels(hex)
  const [red, green, blue] = sights[sight].map(row => Math.min(1, Math.max(0, row[0] * linear[0] + row[1] * linear[1] + row[2] * linear[2]))) as [number, number, number]
  const long = Math.cbrt(0.4122214708 * red + 0.5363325363 * green + 0.0514459929 * blue)
  const medium = Math.cbrt(0.2119034982 * red + 0.6806995451 * green + 0.1073969566 * blue)
  const short = Math.cbrt(0.0883024619 * red + 0.2817188376 * green + 0.6299787005 * blue)
  return [
    0.2104542553 * long + 0.7936177850 * medium - 0.0040720468 * short,
    1.9779984951 * long - 2.4285922050 * medium + 0.4505937099 * short,
    0.0259040371 * long + 0.7827717662 * medium - 0.8086757660 * short,
  ]
}

// How far apart two judgements look to that sight, OKLab's distance times 100.
function distance(first: string, second: string, palette: Palette, sight: keyof typeof sights): number {
  const index = palettes.indexOf(palette)
  const from = seen(data[first]![index]!, sight)
  const to = seen(data[second]![index]!, sight)
  return 100 * Math.hypot(from[0] - to[0], from[1] - to[1], from[2] - to[2])
}

function pairsOf<T>(items: readonly T[]): [T, T][] {
  return items.flatMap((first, index) => items.slice(index + 1).map(second => [first, second] as [T, T]))
}

describe('the judgements for a colour-blind reader', () => {
  it.each(palettes)('keeps every two judgements apart for a colour-blind reader in %s', (palette) => {
    for (const [first, second] of pairsOf(judgements)) {
      expect(Math.min(distance(first, second, palette, 'protan'), distance(first, second, palette, 'deutan')), `${first} and ${second}`).toBeGreaterThanOrEqual(8)
    }
  })
})

// The retired utility classes: 0.1.0's, the ones removed and the ones whose meaning changed (under the new tokens
// `--muted` is a fill, so `text-muted` would draw near-white text, each has a new name by its role), and the
// `shadow-xs` of the cards that are now `qp-sheet`. The kit under `components/ui` is left out of the scan.
const retiredClasses = [
  'bg-bg',
  'bg-surface',
  'text-text',
  'text-muted',
  'text-accent',
  'border-accent',
  'text-bg',
  'text-high',
  'text-medium',
  'text-low',
  'fill-border',
  'divide-border',
  'shadow-xs',
]

function sourcesUnder(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) {
      return relative(srcDir, path) === join('components', 'ui') ? [] : sourcesUnder(path)
    }
    return /\.(?:vue|ts)$/.test(entry.name) && entry.name !== 'tokens.spec.ts' ? [path] : []
  })
}

describe('the retired classes', () => {
  it('are used by no file of the app', () => {
    const retired = new RegExp(`(?<![\\w-])(?:${retiredClasses.join('|')})(?![\\w-])`, 'g')
    const used = sourcesUnder(srcDir).flatMap(path => [...readFileSync(path, 'utf8').matchAll(retired)].map(found => `${relative(srcDir, path)}: ${found[0]}`))

    expect(used).toEqual([])
  })
})

// A control is told by its edge, and focus by the one outline: the kit's shadows and halos are taken off each.
const controls = ['button', 'checkbox', 'input', 'native-select', 'radio-group', 'tabs', 'textarea', 'toggle', 'toggle-group']

describe('the kit\'s controls', () => {
  it.each(controls)('%s casts no shadow and draws no halo beside the focus outline', (control) => {
    const directory = join(srcDir, 'components', 'ui', control)
    const found = readdirSync(directory)
      .filter(name => /\.(?:vue|ts)$/.test(name) && !name.endsWith('.spec.ts'))
      .flatMap(name => readFileSync(join(directory, name), 'utf8').match(/\bshadow-(?!none\b)[\w[\]-]+|\bfocus(?:-visible)?:ring-[\w/-]+/g) ?? [])

    expect(found).toEqual([])
  })
})
