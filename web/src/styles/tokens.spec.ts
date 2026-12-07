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
  '--background': ['#ffffff', '#09090c', '#ffffff', '#030305'],
  '--card': ['#ffffff', '#18181b', '#ffffff', '#0d0d10'],
  '--popover': ['#ffffff', '#18181b', '#ffffff', '#0d0d10'],
  '--sidebar': ['#fafafb', '#101013', '#fafafb', '#070709'],
  '--muted': ['#f4f4f8', '#27272a', '#f0f0f4', '#1f1f22'],
  '--secondary': ['#f4f4f8', '#27272a', '#f0f0f4', '#1f1f22'],
  '--accent': ['#f4f4f8', '#27272a', '#f0f0f4', '#1f1f22'],
  '--border': ['#e4e4e8', '#323236', '#b7b7bb', '#68686c'],
  '--input': ['#929296', '#717175', '#68686c', '#929296'],
  '--muted-foreground': ['#636367', '#aaaaae', '#47474b', '#d0d0d5'],
  '--foreground': ['#18181b', '#f5f5f6', '#070709', '#fdfdfd'],
  '--card-foreground': ['#18181b', '#f5f5f6', '#070709', '#fdfdfd'],
  '--popover-foreground': ['#18181b', '#f5f5f6', '#070709', '#fdfdfd'],
  '--secondary-foreground': ['#18181b', '#f5f5f6', '#070709', '#fdfdfd'],
  '--accent-foreground': ['#18181b', '#f5f5f6', '#070709', '#fdfdfd'],
  '--primary': ['#18181b', '#f5f5f6', '#070709', '#fdfdfd'],
  '--primary-foreground': ['#fafafa', '#18181b', '#ffffff', '#0d0d10'],
  '--qp-link': ['#0061be', '#79b4ff', '#004b97', '#a8ceff'],
  '--ring': ['#1570d1', '#65a7fa', '#004b97', '#9dc7fe'],
  '--qp-selected': ['#e7f1fe', '#1c2f46', '#dbe9fc', '#182e4b'],
  '--destructive': ['#cd171e', '#f96f70', '#a70511', '#fda19e'],
}

// The design's 3.2, in light then dark; more contrast changes none of them.
const data: Record<string, [string, string]> = {
  '--qp-undecided': ['#929296', '#717175'],
  '--qp-true': ['#f47230', '#e76624'],
  '--qp-not-exploitable': ['#6a4ce2', '#9887ef'],
  '--qp-false': ['#00b894', '#00a888'],
  '--qp-count': ['#257de0', '#338ced'],
  '--qp-ramp-1': ['#84b9f3', '#1757ac'],
  '--qp-ramp-2': ['#338ced', '#338ced'],
  '--qp-ramp-3': ['#1b64be', '#84b9f3'],
  '--qp-status-good': ['#0aac23', '#0aac23'],
  '--qp-status-warning': ['#fbb315', '#fbb315'],
  '--qp-status-serious': ['#f18a59', '#f18a59'],
  '--qp-status-critical': ['#dc3c3d', '#dc3c3d'],
  '--qp-on-undecided': ['#09090c', '#ffffff'],
  '--qp-on-true': ['#09090c', '#09090c'],
  '--qp-on-not-exploitable': ['#ffffff', '#09090c'],
  '--qp-on-false': ['#09090c', '#09090c'],
}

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
    ...Object.entries(data).map(([name, values]) => [name, values[dark ? 1 : 0]] as [string, string]),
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

// WCAG 2's relative luminance and contrast ratio.
function luminance(hex: string): number {
  const [red, green, blue] = [1, 3, 5].map((start) => {
    const channel = Number.parseInt(hex.slice(start, start + 2), 16) / 255
    return channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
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
    ['text on the page', '--foreground', '--background', [17.72, 18.25, 20.13, 20.26], 'text'],
    ['text on a quiet fill', '--foreground', '--muted', [16.15, 13.67, 17.71, 16.16], 'text'],
    ['text on a selected row', '--foreground', '--qp-selected', [15.53, 12.48, 16.36, 13.48], 'text'],
    ['secondary text on the page', '--muted-foreground', '--background', [5.98, 8.59, 9.25, 13.41], 'text'],
    ['secondary text on a card', '--muted-foreground', '--card', [5.98, 7.65, 9.25, 12.63], 'text'],
    ['secondary text on the sidebar', '--muted-foreground', '--sidebar', [5.73, 8.20, 8.87, 13.10], 'text'],
    ['secondary text on a quiet fill', '--muted-foreground', '--muted', [5.45, 6.43, 8.14, 10.70], 'text'],
    ['secondary text on a selected row', '--muted-foreground', '--qp-selected', [5.24, 5.87, 7.52, 8.92], 'text'],
    ['a link on a card', '--qp-link', '--card', [6.08, 8.26, 8.56, 11.96], 'text'],
    ['a link on a quiet fill', '--qp-link', '--muted', [5.54, 6.94, 7.53, 10.13], 'text'],
    ['the focus ring on a card', '--ring', '--card', [4.92, 7.14, 8.56, 11.12], 'control'],
    ['a control\'s edge on a card', '--input', '--card', [3.10, 3.65, 5.55, 6.26], 'control'],
    ['a primary button\'s text', '--primary-foreground', '--primary', [16.97, 16.26, 20.13, 19.08], 'text'],
    ['an error\'s text on a card', '--destructive', '--card', [5.62, 6.36, 7.86, 9.95], 'text'],
  ]

  it.each(pairs)('%s is the table\'s figure in each palette, and clears its threshold', (_pair, foreground, background, figures, kind) => {
    palettes.forEach((name, palette) => {
      const found = ratio(role(foreground, palette), role(background, palette))
      const threshold = kind === 'control' ? 3 : name.endsWith('more') ? 7 : 4.5

      expect(found.toFixed(2), `${name}: ${foreground} on ${background}`).toBe(figures[palette]!.toFixed(2))
      expect(found, `${name}: ${foreground} on ${background}`).toBeGreaterThanOrEqual(threshold)
    })
  })

  it('gives the judgements the table\'s ratios on a light and a dark card (the design\'s 3.2)', () => {
    const judgements = ['--qp-undecided', '--qp-true', '--qp-not-exploitable', '--qp-false']
    const light = judgements.map(name => ratio(data[name]![0], role('--card', 0)).toFixed(2))
    const dark = judgements.map(name => ratio(data[name]![1], role('--card', 1)).toFixed(2))

    expect(light).toEqual(['3.10', '2.88', '5.61', '2.54'])
    expect(dark).toEqual(['3.65', '5.34', '5.95', '5.87'])
  })
})

// 0.1.0's utility classes, the ones removed and the ones whose meaning changed: under the new tokens
// `--muted` is a fill, so `text-muted` would draw near-white text. Each has a new name by its role.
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

describe('the classes of 0.1.0', () => {
  it('are used by no file of the app', () => {
    const retired = new RegExp(`(?<![\\w-])(?:${retiredClasses.join('|')})(?![\\w-])`, 'g')
    const used = sourcesUnder(srcDir).flatMap(path => [...readFileSync(path, 'utf8').matchAll(retired)].map(found => `${relative(srcDir, path)}: ${found[0]}`))

    expect(used).toEqual([])
  })
})
