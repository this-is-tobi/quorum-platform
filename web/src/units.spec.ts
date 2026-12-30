// @vitest-environment node
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

// A size in pixels stays as it is whatever font size the reader chose: the text, the room and the heights beside it and
// the breakpoints are in rem, the same at the usual 16px (WCAG 1.4.4 and 1.4.10). What keeps pixels is what is drawn:
// an edge, an outline, a corner, a shadow, a blur, a texture, and the few sizes of the list below.

const srcDir = fileURLToPath(new URL('.', import.meta.url))

interface Exception { file: string, line: string, count: number, why: string }

/** Each line of the sources that keeps a size in pixels, whole, and how many times its file holds it. */
const exceptions: Exception[] = [
  { file: 'styles/charts.css', line: 'font-size: 12px;', count: 1, why: 'the figures inside a chart\'s svg, whose places are counted in pixels (`scale.ts`)' },
  { file: 'styles/charts.css', line: 'grid-template-columns: 40px minmax(0, 1fr);', count: 1, why: 'the column of the y axis, an svg 40 wide' },
  { file: 'styles/charts.css', line: 'margin: 0 0 0.375rem 40px;', count: 1, why: 'a chart\'s title starts where its plot does, past the y axis' },
  { file: 'styles/charts.css', line: '.qp-state-bar { display: flex; gap: 2px; height: 14px; min-width: min-content; forced-color-adjust: none; }', count: 1, why: 'a bar chart that holds no text' },
  { file: 'styles/charts.css', line: '.qp-state-bar > .qp-sw { flex: 1 1 0; width: auto; height: auto; min-width: 6px; }', count: 1, why: 'the narrowest piece of a bar that still shows one tile of its texture' },
  { file: 'styles/charts.css', line: '.qp-pill-true { border: 3px double CanvasText; line-height: calc(1.375rem - 4px); }', count: 1, why: 'the pixels its 3px edges take back, so that the pill keeps its neighbours\' height' },
  { file: 'styles/stack.css', line: 'width: 1px;', count: 1, why: 'a table\'s head, hidden from the eye as a box of one pixel' },
  { file: 'styles/stack.css', line: 'height: 1px;', count: 1, why: 'the same box' },
  { file: 'styles/stack.css', line: 'margin: -1px;', count: 1, why: 'the same box' },
  { file: 'components/ui/table/Table.vue', line: '<div data-slot="table-container" class="relative -m-[5px] w-[calc(100%+10px)] overflow-auto p-[5px]">', count: 1, why: 'the room of the focus ring, which is drawn 3px wide and 2px away whatever the size of the text' },
  { file: 'pages/UploadPage.vue', line: '<HalfCircle aria-hidden="true" label="" :seating="seating" class="w-[min(330px,80%)]" />', count: 1, why: 'a half circle that draws no text' },
]

/** The classes whose pixels are drawn: edges, outlines, corners, shadows, blurs and strokes, and the arbitrary properties that are one of them. */
const drawnUtility = /^-?(?:border(?!-spacing)|outline|rounded|ring|shadow|drop-shadow|inset-shadow|blur|backdrop-blur|stroke|divide)(?:-|$)|^\[(?:column-rule|outline|border(?!-spacing))[a-z-]*:/

/** The CSS properties whose pixels are drawn, a corner's variable among them. */
const drawnProperty = /^(?:border(?!-spacing)[a-z-]*|outline[a-z-]*|column-rule[a-z-]*|box-shadow|stroke[a-z-]*|filter|backdrop-filter|-webkit-backdrop-filter|--radius[a-z-]*)$/

interface Found { line: number, text: string }

/**
 * The text with its comments blanked, its line breaks kept: a comment may name a size. A comment starts at the start of
 * the text or after a space, which the `/*` of a string (`image/*`) does not.
 */
function withoutComments(text: string): string {
  const blank = (comment: string) => comment.replaceAll(/[^\n]/g, ' ')
  return text.replaceAll(/(?<=^|\s)\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->/g, blank).replaceAll(/(?<=^|\s)\/\/.*$/gm, blank)
}

/** The part of a class after its variants: what follows the last colon outside a bracket. */
function utilityOf(token: string): { variants: string, utility: string } {
  let depth = 0
  let from = 0
  for (const [at, char] of Array.from(token).entries()) {
    depth += char === '[' || char === '(' ? 1 : char === ']' || char === ')' ? -1 : 0
    if (char === ':' && depth === 0) {
      from = at + 1
    }
  }
  return { variants: token.slice(0, from), utility: token.slice(from).replace(/^!|!$/g, '') }
}

const pixels = /(?:\d*\.)?\d+px(?![a-z0-9])/g

/** Whether the pixels at `at` of a style sheet are drawn: a property of a drawing, or a texture of gradients. */
function drawnInSheet(css: string, at: number): boolean {
  const before = css.slice(0, at)
  const start = Math.max(before.lastIndexOf(';'), before.lastIndexOf('{'), before.lastIndexOf('}')) + 1
  const end = css.slice(at).search(/[;{}]/)
  const declaration = css.slice(start, end === -1 ? css.length : at + end).trim()
  if (declaration.startsWith('@') || css[at + end] === '{') {
    return false
  }
  const colon = declaration.indexOf(':')
  const property = declaration.slice(0, colon).trim()
  return drawnProperty.test(property) || (property.startsWith('background') && declaration.includes('gradient('))
}

/** Whether the pixels at `at` of a script or a template are a drawn class's, and no variant's: a variant in pixels is a breakpoint. */
function drawnInClass(source: string, at: number): boolean {
  const start = source.slice(0, at).search(/[^\s'"`]*$/)
  const length = source.slice(start).search(/[\s'"`]|$/)
  const { variants, utility } = utilityOf(source.slice(start, start + length))
  return !new RegExp(pixels.source).test(variants) && drawnUtility.test(utility)
}

/** Each line of `file` that holds a size in pixels that is not drawn. */
function pixelSizes(file: string, text: string): Found[] {
  const code = withoutComments(text)
  const lines = text.split('\n')
  // A style block of a component is a sheet of its own.
  const sheets = file.endsWith('.css')
    ? [[0, code.length]]
    : [...code.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map(match => [match.index, match.index + match[0].length])
  const found = new Map<number, Found>()
  for (const match of code.matchAll(pixels)) {
    const at = match.index
    const inSheet = sheets.some(([from, to]) => at >= from! && at < to!)
    if (inSheet ? drawnInSheet(code, at) : drawnInClass(code, at)) {
      continue
    }
    const line = code.slice(0, at).split('\n').length
    found.set(line, { line, text: lines[line - 1]!.trim() })
  }
  return [...found.values()]
}

function sources(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) {
      return sources(path)
    }
    return /\.(?:vue|ts|css)$/.test(entry.name) && !/\.(?:spec|d)\.ts$/.test(entry.name) ? [path] : []
  })
}

interface Sources { file: string, found: Found[] }

/** The lines that keep a size in pixels and that no exception names, each with its file and number. */
function faultsOf(read: Sources[], excepted: Exception[]): string[] {
  return read.flatMap(({ file, found }) => {
    const held = new Map<string, number>()
    return found
      .filter(({ text }) => {
        const times = (held.get(text) ?? 0) + 1
        held.set(text, times)
        return times > (excepted.find(exception => exception.file === file && exception.line === text)?.count ?? 0)
      })
      .map(({ line, text }) => `${file}:${line}: ${text}`)
  })
}

/** The exceptions that excuse more lines than their files hold. */
function staleOf(read: Sources[], excepted: Exception[]): string[] {
  return excepted
    .filter(({ file, line, count }) => (read.find(source => source.file === file)?.found.filter(({ text }) => text === line).length ?? 0) < count)
    .map(({ file, line }) => `${file}: ${line}`)
}

const read = sources(srcDir).map((path) => {
  const file = relative(srcDir, path)
  return { file, found: pixelSizes(file, readFileSync(path, 'utf8')) }
})

describe('the sizes of the app', () => {
  it('are in rem, but for what is drawn and the few exceptions listed', () => {
    expect(faultsOf(read, exceptions)).toEqual([])
  })

  it('has no exception that nothing needs', () => {
    expect(staleOf(read, exceptions)).toEqual([])
  })

  const sheet = (text: string) => [{ file: 'a.css', found: pixelSizes('a.css', text) }]
  const excused = (line: string, count: number) => [{ file: 'a.css', line, count, why: 'a case' }]

  it('excuses a whole line, and no other that holds its words', () => {
    const read = sheet('.a {\n  height: 1px;\n  line-height: 1px;\n}')

    expect(faultsOf(read, excused('height: 1px;', 1))).toEqual(['a.css:3: line-height: 1px;'])
  })

  it('faults one excused line more than the list says', () => {
    const read = sheet('.a {\n  height: 1px;\n}\n.b {\n  height: 1px;\n}')

    expect(faultsOf(read, excused('height: 1px;', 1))).toEqual(['a.css:5: height: 1px;'])
    expect(faultsOf(read, excused('height: 1px;', 2))).toEqual([])
  })

  it('calls an exception stale when the file holds its line fewer times than the list says', () => {
    const read = sheet('.a {\n  height: 1px;\n}')

    expect(staleOf(read, excused('height: 1px;', 2))).toEqual(['a.css: height: 1px;'])
    expect(staleOf(read, excused('height: 1px;', 1))).toEqual([])
  })

  it.each([
    ['a class', 'a.vue', '<p class="text-[15px]" />'],
    ['a class under a variant', 'a.vue', '<p class="md:text-[15px]" />'],
    ['a line height beside a size', 'a.vue', '<p class="text-[0.9rem]/[22.5px]" />'],
    ['a breakpoint of a class', 'a.ts', 'const grid = \'min-[940px]:grid-cols-2\''],
    ['a breakpoint of a class that is drawn', 'a.vue', '<p class="max-[940px]:rounded-3xl" />'],
    ['a breakpoint of a script', 'a.ts', 'const wide = useMediaQuery(\'(min-width: 940px)\')'],
    ['a media query of a sheet', 'a.css', '@media (max-width: 639.98px) {\n  .a { display: block; }\n}'],
    ['a declaration of a sheet', 'a.css', '.a {\n  font: 400 13.5px/1.5 serif;\n}'],
    ['a style block', 'a.vue', '<style>\n.a { padding: 4px; }\n</style>'],
    ['a class after a string that looks like the start of a comment', 'a.vue', '<input accept="image/*">\n<p class="text-[15px]" />\n<style>\n.a { color: red; } /* done */\n</style>'],
    ['the room between a table\'s cells, which is no edge', 'a.vue', '<p class="[border-spacing:4px]" />'],
  ])('finds %s', (_, file, text) => {
    expect(pixelSizes(file, text)).toHaveLength(1)
  })

  it.each([
    ['an edge, a corner and a shadow', 'a.vue', '<p class="border-[1.5px] rounded-[12px] shadow-[0_8px_28px_#0003] sm:border-y-[1.5px] [column-rule:1px_solid_red]" />'],
    ['a comment', 'a.ts', '// 20px beside them\n/* 940px */\nexport const a = 1'],
    ['the drawings of a sheet', 'a.css', '.a {\n  border: 1px solid;\n  outline-offset: -3px;\n  box-shadow: inset 0 0 0 1.5px red;\n  background: radial-gradient(circle, red 1.4px, blue 1.8px) 0 0 / 6px 6px;\n  --radius-sm: 8px;\n}'],
  ])('leaves %s', (_, file, text) => {
    expect(pixelSizes(file, text)).toEqual([])
  })
})
