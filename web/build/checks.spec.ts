import type { Rolldown } from 'vite'
import type { Weights } from './checks'
import { existsSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { gzipSync } from 'node:zlib'
import { describe, expect, it } from 'vitest'
import { budgetLine, buildChecks, limits, measure } from './checks'

type Bundle = Rolldown.OutputBundle

interface ChunkOptions {
  name?: string
  isEntry?: boolean
  isDynamicEntry?: boolean
  facadeModuleId?: string | null
  imports?: string[]
}

const cleanIndex = '<script type="module" crossorigin nonce="QP_CSP_NONCE" src="/assets/index.js"></script>'

// Text that gzip cannot shrink much, the same on every run, `length` characters long.
function noise(length: number, seed = 1): string {
  let state = seed
  let text = ''
  while (text.length < length) {
    state = (state * 1103515245 + 12345) % 2147483648
    text += state.toString(36)
  }
  return text.slice(0, length)
}

function gzipped(code: string): number {
  return gzipSync(code, { level: 9 }).length
}

function chunk(fileName: string, code: string, options: ChunkOptions = {}): [string, Rolldown.OutputChunk] {
  return [fileName, {
    type: 'chunk',
    fileName,
    name: options.name ?? fileName,
    isEntry: options.isEntry ?? false,
    isDynamicEntry: options.isDynamicEntry ?? false,
    facadeModuleId: options.facadeModuleId ?? null,
    imports: options.imports ?? [],
    dynamicImports: [],
    code,
  } as unknown as Rolldown.OutputChunk]
}

function asset(fileName: string, source: string | Uint8Array): [string, Rolldown.OutputAsset] {
  return [fileName, { type: 'asset', fileName, source } as unknown as Rolldown.OutputAsset]
}

const fontNames = ['a', 'b'].map(name => `assets/${name}.woff2`)

const signInPageNames = ['SignInPage', 'LocalSignInPage', 'NoRolePage']

// A bundle holds the budget's two font files and the pages a person signs in on, unless the test gives its own of either.
function bundleOf(...entries: [string, Rolldown.OutputChunk | Rolldown.OutputAsset][]): Bundle {
  const fonts = entries.some(([fileName]) => fileName.endsWith('.woff2'))
    ? []
    : fontNames.map(name => asset(name, new Uint8Array(10)))
  const facades = entries.flatMap(([, output]) => output.type === 'chunk' && output.facadeModuleId ? [output.facadeModuleId] : [])
  const doors = signInPageNames
    .filter(page => !facades.some(facade => facade.endsWith(`/pages/${page}.vue`)))
    .map(page => chunk(`assets/${page}.js`, page, { isDynamicEntry: true, facadeModuleId: `/app/web/src/pages/${page}.vue` }))
  return Object.fromEntries([...entries, ...fonts, ...doors]) as Bundle
}

describe('the build\'s budget', () => {
  it('weighs the shell as the entry and every chunk it imports statically', () => {
    const entry = noise(3000, 1)
    const a = noise(2000, 2)
    const b = noise(1500, 3)
    const c = noise(1000, 4)
    const bundle = bundleOf(
      chunk('assets/index.js', entry, { isEntry: true, imports: ['assets/a.js'] }),
      chunk('assets/a.js', a, { imports: ['assets/b.js'] }),
      chunk('assets/b.js', b),
      chunk('assets/c.js', c, { isDynamicEntry: true }),
    )

    const { weights, problems } = measure(bundle, cleanIndex)

    expect(weights.shell).toBe((gzipped(entry) + gzipped(a) + gzipped(b)) / 1024)
    expect(problems).toEqual([])
  })

  it('weighs a page as its dynamic entry and what it alone imports', () => {
    const entry = noise(2000, 1)
    const shared = noise(1800, 2)
    const page = noise(1600, 3)
    const own = noise(1200, 4)
    const bundle = bundleOf(
      chunk('assets/index.js', entry, { isEntry: true, imports: ['assets/shared.js'] }),
      chunk('assets/shared.js', shared),
      chunk('assets/QueuePage.js', page, {
        isDynamicEntry: true,
        facadeModuleId: '/work/web/src/pages/QueuePage.vue',
        imports: ['assets/shared.js', 'assets/own.js'],
      }),
      chunk('assets/own.js', own),
    )

    const { weights } = measure(bundle, cleanIndex)

    expect(Object.keys(weights.pages).toSorted()).toEqual(['LocalSignInPage', 'NoRolePage', 'QueuePage', 'SignInPage'])
    expect(weights.pages.QueuePage).toBe((gzipped(page) + gzipped(own)) / 1024)
    expect(weights.shell).toBe((gzipped(entry) + gzipped(shared)) / 1024)
  })

  it('weighs the charts group on its own', () => {
    const entry = noise(1000, 1)
    const charts = noise(1400, 2)
    const page = noise(900, 3)
    const bundle = bundleOf(
      chunk('assets/index.js', entry, { isEntry: true, imports: ['assets/charts.js'] }),
      chunk('assets/charts.js', charts, { name: 'charts' }),
      chunk('assets/DashboardPage.js', page, {
        isDynamicEntry: true,
        facadeModuleId: '/work/web/src/pages/DashboardPage.vue',
        imports: ['assets/charts.js'],
      }),
    )

    const { weights } = measure(bundle, cleanIndex)

    expect(weights.charts).toBe(gzipped(charts) / 1024)
    expect(weights.shell).toBe(gzipped(entry) / 1024)
    expect(weights.pages.DashboardPage).toBe(gzipped(page) / 1024)
  })

  it('weighs what the charts alone import with the charts', () => {
    const entry = noise(1000, 1)
    const shared = noise(1100, 2)
    const charts = noise(1400, 3)
    const own = noise(900, 4)
    const page = noise(800, 5)
    const pageOwn = noise(700, 6)
    const bundle = bundleOf(
      chunk('assets/index.js', entry, { isEntry: true, imports: ['assets/shared.js'] }),
      chunk('assets/shared.js', shared),
      chunk('assets/charts.js', charts, { name: 'charts', imports: ['assets/shared.js', 'assets/own.js', 'assets/pageOwn.js'] }),
      chunk('assets/own.js', own),
      chunk('assets/pageOwn.js', pageOwn),
      chunk('assets/DashboardPage.js', page, {
        isDynamicEntry: true,
        facadeModuleId: '/work/web/src/pages/DashboardPage.vue',
        imports: ['assets/charts.js', 'assets/pageOwn.js'],
      }),
    )

    const { weights } = measure(bundle, cleanIndex)

    expect(weights.charts).toBe((gzipped(charts) + gzipped(own)) / 1024)
    expect(weights.shell).toBe((gzipped(entry) + gzipped(shared)) / 1024)
    expect(weights.pages.DashboardPage).toBe((gzipped(page) + gzipped(pageOwn)) / 1024)
  })

  it('names a chunk that imports the chunk of a page, whichever chunk it is', () => {
    const bundle = bundleOf(
      chunk('assets/index.js', 'x', { isEntry: true }),
      chunk('assets/charts.js', 'y', { name: 'charts', imports: ['assets/DashboardPage.js'] }),
      chunk('assets/ProjectsPage.js', 'z', {
        isDynamicEntry: true,
        facadeModuleId: '/work/web/src/pages/ProjectsPage.vue',
        imports: ['assets/charts.js', 'assets/DashboardPage.js'],
      }),
      chunk('assets/DashboardPage.js', 'w', {
        isDynamicEntry: true,
        facadeModuleId: '/work/web/src/pages/DashboardPage.vue',
      }),
    )

    const { problems } = measure(bundle, cleanIndex)

    expect(problems).toEqual([
      'assets/charts.js imports the page DashboardPage, which no chunk may: a page\'s code is loaded alone, by its route.',
      'assets/ProjectsPage.js imports the page DashboardPage, which no chunk may: a page\'s code is loaded alone, by its route.',
    ])
  })

  it('accepts a page that imports the charts and what the pages share', () => {
    const bundle = bundleOf(
      chunk('assets/index.js', 'x', { isEntry: true }),
      chunk('assets/charts.js', 'y', { name: 'charts', imports: ['assets/shared.js'] }),
      chunk('assets/shared.js', 'v'),
      chunk('assets/DashboardPage.js', 'w', {
        isDynamicEntry: true,
        facadeModuleId: '/work/web/src/pages/DashboardPage.vue',
        imports: ['assets/charts.js', 'assets/shared.js'],
      }),
    )

    expect(measure(bundle, cleanIndex).problems).toEqual([])
  })

  it('names the shell reaching the charts chunk, which loads with the page that draws it', () => {
    const bundle = bundleOf(
      chunk('assets/index.js', 'x', { isEntry: true, imports: ['assets/a.js'] }),
      chunk('assets/a.js', 'y', { imports: ['assets/charts.js'] }),
      chunk('assets/charts.js', 'z', { name: 'charts' }),
    )

    const { problems } = measure(bundle, cleanIndex)

    expect(problems).toEqual(['assets/a.js is of the shell and imports assets/charts.js: the charts load with the page that draws them, not with the shell.'])
  })

  it.each(signInPageNames)('names the sign-in page %s when the build has none of its own, which nothing would check', (missing) => {
    const bundle = bundleOf(chunk('assets/index.js', 'entry', { isEntry: true }))
    delete bundle[`assets/${missing}.js`]

    expect(measure(bundle, cleanIndex).problems).toEqual([`build/checks.ts lists the sign-in page ${missing}, and the build has no page of that name: give the list the page's name as it is now, or take the name out.`])
  })

  it.each(signInPageNames)('names the page %s reaching the charts, whichever chunk leads there', (page) => {
    const bundle = bundleOf(
      chunk('assets/index.js', 'entry', { isEntry: true }),
      chunk('assets/door.js', 'page', { name: page, isDynamicEntry: true, facadeModuleId: `/app/web/src/pages/${page}.vue`, imports: ['assets/seats.js'] }),
      chunk('assets/seats.js', 'seats', { imports: ['assets/charts.js'] }),
      chunk('assets/charts.js', 'charts', { name: 'charts' }),
    )

    expect(measure(bundle, cleanIndex).problems).toEqual([`assets/seats.js is of the page ${page} and imports assets/charts.js: a sign-in page draws no chart.`])
  })

  it('lets every other page reach the charts it draws', () => {
    const bundle = bundleOf(
      chunk('assets/index.js', 'entry', { isEntry: true }),
      chunk('assets/dashboard.js', 'page', { name: 'DashboardPage', isDynamicEntry: true, facadeModuleId: '/app/web/src/pages/DashboardPage.vue', imports: ['assets/charts.js'] }),
      chunk('assets/charts.js', 'charts', { name: 'charts' }),
    )

    expect(measure(bundle, cleanIndex).problems).toEqual([])
  })

  it('weighs the css and the fonts', () => {
    const css = noise(1200, 5)
    const bundle = bundleOf(
      chunk('assets/index.js', 'x', { isEntry: true }),
      asset('assets/index.css', css),
      asset('assets/a.woff2', new Uint8Array(2048)),
      asset('assets/b.woff2', new Uint8Array(1024)),
    )

    const { weights } = measure(bundle, cleanIndex)

    expect(weights.css).toBe(gzipped(css) / 1024)
    expect(weights.fonts).toEqual({ files: 2, kb: 3 })
  })

  it('names every part over its budget', () => {
    const entry = noise(3000, 1)
    const page = noise(3000, 2)
    const charts = noise(3000, 3)
    const css = noise(3000, 4)
    const tight = { shellKb: 1, pageKb: 1, chartsKb: 1, cssKb: 1, fontsKb: 1, fontFiles: 2 }
    const bundle = bundleOf(
      chunk('assets/index.js', entry, { isEntry: true }),
      chunk('assets/QueuePage.js', page, { isDynamicEntry: true, facadeModuleId: '/w/src/pages/QueuePage.vue' }),
      chunk('assets/charts.js', charts, { name: 'charts' }),
      asset('assets/index.css', css),
      ...fontNames.map(name => asset(name, new Uint8Array(1024))),
    )
    const kb = (code: string) => (gzipped(code) / 1024).toFixed(1)

    const { problems } = measure(bundle, cleanIndex, tight)

    expect(problems).toEqual([
      `shell: ${kb(entry)} KB gzipped, over its 1 KB.`,
      `page QueuePage: ${kb(page)} KB gzipped, over its 1 KB.`,
      `charts: ${kb(charts)} KB gzipped, over its 1 KB.`,
      `css: ${kb(css)} KB gzipped, over its 1 KB.`,
      'fonts: 2.0 KB, over its 1 KB.',
    ])
    expect(problems[0]).toMatch(/^shell: \d\.\d KB gzipped, over its 1 KB\.$/)
  })

  it('says a part over its budget with one decimal', () => {
    const entry = noise(4000, 1)
    const { problems } = measure(
      bundleOf(chunk('assets/index.js', entry, { isEntry: true })),
      cleanIndex,
      { ...limits, shellKb: 1 },
    )

    expect(problems).toEqual([`shell: ${(gzipped(entry) / 1024).toFixed(1)} KB gzipped, over its 1 KB.`])
  })

  it('refuses a style attribute in emitted code', () => {
    const bundle = bundleOf(
      chunk('assets/index.js', 'a', { isEntry: true }),
      chunk('assets/x.js', 'h("div",null,"<p style=\\"color:red\\">")', { isDynamicEntry: true }),
      chunk('assets/y.js', 'const html = `<p style="color:red">`', { isDynamicEntry: true }),
    )

    const { problems } = measure(bundle, cleanIndex)

    expect(problems).toEqual([
      'assets/x.js holds a style attribute, which the policy refuses.',
      'assets/y.js holds a style attribute, which the policy refuses.',
    ])
  })

  it('refuses a style attribute in index.html', () => {
    const { problems } = measure(
      bundleOf(chunk('assets/index.js', 'a', { isEntry: true })),
      `${cleanIndex}<div style="color:red"></div>`,
    )

    expect(problems).toEqual(['index.html holds a style attribute, which the policy refuses.'])
  })

  it('accepts code that only names the style property', () => {
    const { problems } = measure(
      bundleOf(chunk('assets/index.js', 'el.style.color = "red"; const k = "style"; attrs = { style: x }', { isEntry: true })),
      cleanIndex,
    )

    expect(problems).toEqual([])
  })

  it('refuses a data: URL in emitted CSS', () => {
    for (const url of ['url(data:image/svg+xml;base64,AAAA)', 'url("data:image/svg+xml;base64,AAAA")', 'url(\'data:image/svg+xml;base64,AAAA\')']) {
      const bundle = bundleOf(
        chunk('assets/index.js', 'a', { isEntry: true }),
        asset('assets/x.css', `.a{background:${url}}`),
      )

      const { problems } = measure(bundle, cleanIndex)

      expect(problems, url).toEqual(['assets/x.css holds a data: URL, which the policy refuses.'])
    }
  })

  it('accepts a css url that is no data: URL', () => {
    const { problems } = measure(
      bundleOf(chunk('assets/index.js', 'a', { isEntry: true }), asset('assets/x.css', '@font-face{src:url(/assets/a.woff2)}')),
      cleanIndex,
    )

    expect(problems).toEqual([])
  })

  it('refuses a script of index.html without the nonce placeholder', () => {
    const bundle = bundleOf(chunk('assets/index.js', 'a', { isEntry: true }))

    const bare = measure(bundle, '<script type="module" src="/assets/i.js"></script>')
    const nonced = measure(bundle, '<script type="module" nonce="QP_CSP_NONCE" src="/assets/i.js"></script>')

    expect(bare.problems).toEqual(['index.html has a script without the nonce placeholder.'])
    expect(nonced.problems).toEqual([])
  })

  it('refuses one script without the nonce among several', () => {
    const { problems } = measure(
      bundleOf(chunk('assets/index.js', 'a', { isEntry: true })),
      `${cleanIndex}<script>run()</script>`,
    )

    expect(problems).toEqual(['index.html has a script without the nonce placeholder.'])
  })

  it('finds exactly two font files and preloads that name them', () => {
    const preload = (href: string) => `<link rel="preload" as="font" type="font/woff2" crossorigin nonce="QP_CSP_NONCE" href="${href}">`
    const two = fontNames.map(name => asset(name, new Uint8Array(10)))
    const entry = chunk('assets/index.js', 'a', { isEntry: true })

    const named = measure(bundleOf(entry, ...two), `${preload('/assets/a.woff2')}${preload('/assets/b.woff2')}${cleanIndex}`)
    const one = measure(bundleOf(entry, ...two.slice(0, 1)), cleanIndex)
    const three = measure(bundleOf(entry, ...two, asset('assets/c.woff2', new Uint8Array(10))), cleanIndex)
    const stray = measure(bundleOf(entry, ...two), `${preload('/assets/gone.woff2')}${cleanIndex}`)

    expect(named.problems).toEqual([])
    expect(one.problems).toEqual(['1 font files, where the budget counts exactly 2.'])
    expect(three.problems).toEqual(['3 font files, where the budget counts exactly 2.'])
    expect(stray.problems).toEqual(['index.html preloads /assets/gone.woff2, which the build did not emit.'])
  })

  it('leaves a link that is no font preload alone', () => {
    const { problems } = measure(
      bundleOf(chunk('assets/index.js', 'a', { isEntry: true })),
      `<link rel="stylesheet" crossorigin href="/assets/index.css"><link rel="modulepreload" href="/assets/x.js">${cleanIndex}`,
    )

    expect(problems).toEqual([])
  })

  it('prints one budget line', () => {
    const weights: Weights = {
      shell: 98.4,
      pages: { QueuePage: 21, RunPage: 9.5 },
      charts: 0,
      css: 18.2,
      fonts: { files: 0, kb: 0 },
    }

    expect(budgetLine(weights)).toBe(
      'budget: shell 98.4 of 140 KB · largest page QueuePage 21.0 of 40 KB · charts 0.0 of 30 KB · css 18.2 of 30 KB · fonts 0 files, 0.0 of 140 KB',
    )
  })

  it('prints no page when none is lazy', () => {
    const weights: Weights = { shell: 1, pages: {}, charts: 0, css: 2, fonts: { files: 2, kb: 100 } }

    expect(budgetLine(weights)).toBe(
      'budget: shell 1.0 of 140 KB · largest page none · charts 0.0 of 30 KB · css 2.0 of 30 KB · fonts 2 files, 100.0 of 140 KB',
    )
  })

  it('holds the design\'s budget', () => {
    expect(limits).toEqual({ shellKb: 140, pageKb: 40, chartsKb: 30, cssKb: 30, fontsKb: 140, fontFiles: 2 })
  })
})

describe('the build\'s check plugin', () => {
  type WriteBundle = (options: { dir?: string }, bundle: Bundle) => void

  function output(): string {
    const dir = mkdtempSync(join(tmpdir(), 'qp-checks-'))
    mkdirSync(join(dir, 'assets'))
    writeFileSync(join(dir, 'assets', 'index.js'), 'x')
    writeFileSync(join(dir, 'index.html'), cleanIndex)
    return dir
  }

  it('leaves the output of a build that passes', () => {
    const dir = output()
    const bundle = bundleOf(chunk('assets/index.js', 'x', { isEntry: true }), asset('index.html', cleanIndex))
    const writeBundle = buildChecks().writeBundle as WriteBundle

    writeBundle({ dir }, bundle)

    expect(readdirSync(dir).toSorted()).toEqual(['assets', 'index.html'])
    rmSync(dir, { recursive: true })
  })

  it('empties the output of a build that breaks the policy, and throws', () => {
    const dir = output()
    const bundle = bundleOf(chunk('assets/index.js', 'x', { isEntry: true }), asset('index.html', '<script type="module" src="/assets/index.js"></script>'))
    const writeBundle = buildChecks().writeBundle as WriteBundle

    expect(() => writeBundle({ dir }, bundle)).toThrow('without the nonce placeholder')
    expect(existsSync(dir)).toBe(true)
    expect(readdirSync(dir)).toEqual([])
    rmSync(dir, { recursive: true })
  })
})
