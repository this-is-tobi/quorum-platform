import type { Plugin, Rolldown } from 'vite'
import { gzipSync } from 'node:zlib'

type OutputBundle = Rolldown.OutputBundle
type OutputChunk = Rolldown.OutputChunk
type OutputAsset = Rolldown.OutputAsset

/** What the build may weigh, gzipped at level 9, in KB of 1,024 bytes; fonts raw. */
export interface Limits { shellKb: number, pageKb: number, chartsKb: number, cssKb: number, fontsKb: number, fontFiles: number }

/** The design's 3.7 budget. fontFiles is exact: the four faces of fonts.css, no more and no fewer. */
export const limits: Limits = { shellKb: 140, pageKb: 40, chartsKb: 30, cssKb: 30, fontsKb: 140, fontFiles: 4 }

/** One build's weights, in KB. */
export interface Weights { shell: number, pages: Record<string, number>, charts: number, css: number, fonts: { files: number, kb: number } }

const chartsChunk = 'charts'
const noncePlaceholder = 'QP_CSP_NONCE'

// `style="` is what a stringified static style leaves in a template, and `style=\"` is the same inside a
// string literal: either would reach the page as markup and be refused by the policy.
const styleAttribute = /style=\\?"/
const dataUrl = /url\(\s*["']?data:/i
const scriptTag = /<script\b[^>]*>/gi
const linkTag = /<link\b[^>]*>/gi

function kilobytes(bytes: number): number {
  return bytes / 1024
}

function gzippedKb(text: string): number {
  return kilobytes(gzipSync(text, { level: 9 }).length)
}

function isChunk(output: OutputChunk | OutputAsset): output is OutputChunk {
  return output.type === 'chunk'
}

function sourceText(asset: OutputAsset): string {
  return typeof asset.source === 'string' ? asset.source : Buffer.from(asset.source).toString('utf8')
}

function sourceBytes(asset: OutputAsset): number {
  return typeof asset.source === 'string' ? Buffer.byteLength(asset.source) : asset.source.byteLength
}

function pageName(chunk: OutputChunk): string | undefined {
  const id = chunk.facadeModuleId?.split('?')[0]?.replaceAll('\\', '/')
  if (!chunk.isDynamicEntry || !id || !id.includes('/src/pages/')) {
    return undefined
  }
  return id.slice(id.lastIndexOf('/') + 1).replace(/\.[^.]+$/, '')
}

// The chunks `start` reaches through static imports, itself included, leaving out those `skip` holds.
function closure(start: OutputChunk, chunks: Map<string, OutputChunk>, skip: (chunk: OutputChunk) => boolean): OutputChunk[] {
  const seen = new Set<string>()
  const reached: OutputChunk[] = []
  const pending = [start]
  for (let chunk = pending.pop(); chunk; chunk = pending.pop()) {
    if (seen.has(chunk.fileName) || (chunk !== start && skip(chunk))) {
      continue
    }
    seen.add(chunk.fileName)
    reached.push(chunk)
    for (const name of chunk.imports) {
      const next = chunks.get(name)
      if (next) {
        pending.push(next)
      }
    }
  }
  return reached
}

function totalKb(chunks: OutputChunk[]): number {
  return chunks.reduce((sum, chunk) => sum + gzippedKb(chunk.code), 0)
}

function over(part: string, weight: number, limit: number, unit: string): string[] {
  return weight > limit ? [`${part}: ${weight.toFixed(1)} KB${unit}, over its ${limit} KB.`] : []
}

/** Weighs a bundle and lists what breaks the budget or the policy, each a sentence. */
export function measure(bundle: OutputBundle, indexHtml: string, given: Limits = limits): { weights: Weights, problems: string[] } {
  const outputs = Object.values(bundle)
  const chunks = new Map(outputs.filter(isChunk).map(chunk => [chunk.fileName, chunk]))
  const assets = outputs.filter((output): output is OutputAsset => !isChunk(output))
  const isCharts = (chunk: OutputChunk) => chunk.name === chartsChunk

  const entry = [...chunks.values()].find(chunk => chunk.isEntry)
  const shellChunks = entry ? closure(entry, chunks, isCharts) : []
  const inShell = new Set(shellChunks)

  const pages: Record<string, number> = {}
  const inPages = new Set<OutputChunk>()
  for (const chunk of chunks.values()) {
    const name = pageName(chunk)
    if (name) {
      const reached = closure(chunk, chunks, other => inShell.has(other) || isCharts(other))
      reached.forEach(page => inPages.add(page))
      pages[name] = totalKb(reached)
    }
  }

  // The charts weigh the chunk named `charts` and what only it imports: a chunk the shell or a page reaches is weighed there.
  const inCharts = new Set<OutputChunk>()
  for (const chunk of chunks.values()) {
    if (isCharts(chunk)) {
      closure(chunk, chunks, other => inShell.has(other) || inPages.has(other)).forEach(reached => inCharts.add(reached))
    }
  }

  const fontFiles = assets.filter(asset => asset.fileName.endsWith('.woff2'))
  const weights: Weights = {
    shell: totalKb(shellChunks),
    pages,
    charts: totalKb([...inCharts]),
    css: assets.filter(asset => asset.fileName.endsWith('.css')).reduce((sum, asset) => sum + gzippedKb(sourceText(asset)), 0),
    fonts: { files: fontFiles.length, kb: kilobytes(fontFiles.reduce((sum, asset) => sum + sourceBytes(asset), 0)) },
  }

  const problems = [
    ...over('shell', weights.shell, given.shellKb, ' gzipped'),
    ...Object.entries(pages).flatMap(([name, weight]) => over(`page ${name}`, weight, given.pageKb, ' gzipped')),
    ...over('charts', weights.charts, given.chartsKb, ' gzipped'),
    ...over('css', weights.css, given.cssKb, ' gzipped'),
    ...over('fonts', weights.fonts.kb, given.fontsKb, ''),
  ]
  if (weights.fonts.files !== given.fontFiles) {
    problems.push(`${weights.fonts.files} font files, where the budget counts exactly ${given.fontFiles}.`)
  }
  // A preload that names no emitted file fetches nothing and warns in every browser: the font's path changed.
  const emitted = new Set(fontFiles.map(asset => asset.fileName))
  for (const link of indexHtml.match(linkTag) ?? []) {
    const href = /\bhref="([^"]*)"/.exec(link)?.[1]
    if (href !== undefined && /\brel="preload"/.test(link) && /\bas="font"/.test(link) && !emitted.has(href.replace(/^\//, ''))) {
      problems.push(`index.html preloads ${href}, which the build did not emit.`)
    }
  }

  for (const chunk of chunks.values()) {
    if (styleAttribute.test(chunk.code)) {
      problems.push(`${chunk.fileName} holds a style attribute, which the policy refuses.`)
    }
  }
  for (const asset of assets) {
    if (asset.fileName.endsWith('.css') && dataUrl.test(sourceText(asset))) {
      problems.push(`${asset.fileName} holds a data: URL, which the policy refuses.`)
    }
  }
  if (styleAttribute.test(indexHtml)) {
    problems.push('index.html holds a style attribute, which the policy refuses.')
  }
  const scripts = indexHtml.match(scriptTag) ?? []
  if (scripts.some(script => !script.includes(`nonce="${noncePlaceholder}"`))) {
    problems.push('index.html has a script without the nonce placeholder.')
  }

  return { weights, problems }
}

/** The one line a build prints. */
export function budgetLine(weights: Weights, given: Limits = limits): string {
  const [largest] = Object.entries(weights.pages).sort(([, a], [, b]) => b - a)
  const page = largest ? `${largest[0]} ${largest[1].toFixed(1)} of ${given.pageKb} KB` : 'none'
  return `budget: shell ${weights.shell.toFixed(1)} of ${given.shellKb} KB · largest page ${page}`
    + ` · charts ${weights.charts.toFixed(1)} of ${given.chartsKb} KB · css ${weights.css.toFixed(1)} of ${given.cssKb} KB`
    + ` · fonts ${weights.fonts.files} files, ${weights.fonts.kb.toFixed(1)} of ${given.fontsKb} KB`
}

/** The Vite plugin: apply 'build', weighs in writeBundle, fails the build on any problem. */
export function buildChecks(given: Limits = limits): Plugin {
  return {
    name: 'quorum-platform:build-checks',
    apply: 'build',
    writeBundle(_options, bundle) {
      const index = bundle['index.html']
      if (index?.type !== 'asset') {
        throw new Error('The build holds no index.html to check.')
      }
      const { weights, problems } = measure(bundle, sourceText(index), given)
      console.log(budgetLine(weights, given))
      if (problems.length > 0) {
        throw new Error(`The build breaks its budget or the policy:\n${problems.map(problem => `- ${problem}`).join('\n')}`)
      }
    },
  }
}
