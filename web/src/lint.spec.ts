// @vitest-environment node
import { readdirSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { ESLint } from 'eslint'
import { builtinRules } from 'eslint/use-at-your-own-risk'
import { describe, expect, it } from 'vitest'

// Each rule that holds the policy (Decision 8) is linted here on a snippet with the project's own
// configuration, so a rule dropped from it fails a test.
const root = fileURLToPath(new URL('..', import.meta.url))
const eslint = new ESLint({ cwd: root, overrideConfigFile: join(root, 'eslint.config.js') })

// The ids of the rules that fire on `code`, as if it were the file `name` under src/.
async function rulesOn(code: string, name: string): Promise<(string | null)[]> {
  const [result] = await eslint.lintText(code, { filePath: join(root, 'src', name) })
  return result!.messages.map(message => message.ruleId)
}

// The folders ESLint ignores that are not walked: what is installed, and what a browser run writes and removes, which
// would fail a walk that went in while one runs. `isPathIgnored` cannot choose them: it calls every folder ignored.
const notWalked = new Set(['node_modules', 'test-results', 'playwright-report'])

function filesUnder(folder: string): string[] {
  return readdirSync(folder, { withFileTypes: true }).flatMap((entry) => {
    const path = join(folder, entry.name)
    if (notWalked.has(entry.name)) {
      return []
    }
    return entry.isDirectory() ? filesUnder(path) : [path]
  })
}

function component(template: string): string {
  return `<script setup lang="ts">\nconst color = { color: 'red' }\n</script>\n\n<template>\n  ${template}\n</template>\n`
}

// Loading the configuration takes a few seconds the first time.
describe('the lint rules that hold the policy', { timeout: 60_000 }, () => {
  it('refuses a static style attribute', async () => {
    expect(await rulesOn(component('<div style="color: red" />'), 'A.vue')).toContain('vue/no-static-inline-styles')
  })

  it('allows an object style binding', async () => {
    expect(await rulesOn(component('<div :style="color" />'), 'A.vue')).toEqual([])
  })

  it('refuses v-html', async () => {
    expect(await rulesOn(component('<div v-html="color" />'), 'A.vue')).toContain('vue/no-v-html')
  })

  it('refuses a style element in a template', async () => {
    expect(await rulesOn(component('<style>a { color: red }</style>'), 'A.vue')).toContain('vue/no-restricted-html-elements')
  })

  it('refuses a primitive rendered as a style', async () => {
    expect(await rulesOn(component('<Primitive as="style" />'), 'A.vue')).toContain('vue/no-restricted-static-attribute')
  })

  it('refuses a primitive rendered as a script', async () => {
    expect(await rulesOn(component('<Primitive as="script" />'), 'A.vue')).toContain('vue/no-restricted-static-attribute')
  })

  it('refuses innerHTML, outerHTML, insertAdjacentHTML, srcdoc and createContextualFragment', async () => {
    const statements = [
      'element.innerHTML = text',
      'element.outerHTML = text',
      'element.insertAdjacentHTML(\'beforeend\', text)',
      'frame.srcdoc = text',
      'range.createContextualFragment(text)',
      'const { innerHTML } = element',
    ]
    for (const statement of statements) {
      const code = `export function write(element: HTMLElement, frame: HTMLIFrameElement, range: Range, text: string) {\n  ${statement}\n  return [frame, range]\n}\n`
      expect(await rulesOn(code, 'a.ts'), statement).toContain('no-restricted-properties')
    }
  })

  it('refuses DOMParser', async () => {
    expect(await rulesOn('export const parsed = new DOMParser().parseFromString(\'x\', \'text/html\')\n', 'a.ts')).toContain('no-restricted-globals')
  })

  it('refuses a Trusted Types policy of the app\'s own', async () => {
    const code = 'export const policy = globalThis.trustedTypes?.createPolicy(\'own\', { createHTML: (text: string) => text })\n'
    expect(await rulesOn(code, 'a.ts')).toContain('no-restricted-syntax')
  })

  it('refuses the cn package, lucide-vue-next, vue-sonner\'s UMD build and Reka\'s SelectRoot', async () => {
    const imports = {
      'the cn package': 'import { cn } from \'cn\'\nexport const joined = cn(\'a\')\n',
      'lucide-vue-next': 'import { Check } from \'lucide-vue-next\'\nexport const icon = Check\n',
      'vue-sonner\'s UMD build': 'import { toast } from \'vue-sonner/lib/umd/vue-sonner.umd.prod.js\'\nexport const shown = toast\n',
      'Reka\'s SelectRoot': 'import { SelectRoot } from \'reka-ui\'\nexport const root = SelectRoot\n',
    }
    for (const [name, code] of Object.entries(imports)) {
      expect(await rulesOn(code, 'a.ts'), name).toContain('no-restricted-imports')
    }
  })

  it('allows the imports it points to', async () => {
    const code = 'import { Check } from \'@lucide/vue\'\nimport { DialogRoot } from \'reka-ui\'\nimport { toast } from \'vue-sonner\'\nimport { cn } from \'~/lib/cn\'\n\nexport const used = [Check, DialogRoot, toast, cn]\n'
    expect(await rulesOn(code, 'a.ts')).toEqual([])
  })
})

describe('the lint rule that has a format name its locale', { timeout: 60_000 }, () => {
  const written = (expression: string) => `export function say(count: number, at: Date, names: string[]) {\n  return [count, at, names, ${expression}]\n}\n`

  it('refuses a toLocale method and an Intl formatter that are given no locale', async () => {
    const formats = [
      'count.toLocaleString()',
      'count.toLocaleString(undefined, { useGrouping: true })',
      'at.toLocaleDateString()',
      'at?.toLocaleTimeString(undefined)',
      'new Intl.DateTimeFormat()',
      'Intl.DateTimeFormat(undefined, { month: \'short\' })',
      'new Intl.NumberFormat()',
      'new Intl.RelativeTimeFormat(undefined, { numeric: \'auto\' })',
      'new Intl.ListFormat()',
      'new Intl.PluralRules()',
      'new Intl.DisplayNames(undefined, { type: \'region\' })',
      'new Intl.DurationFormat()',
      'at.toLocaleTimeString([], { hour: \'2-digit\' })',
      'new Intl.DateTimeFormat([])',
    ]
    for (const format of formats) {
      expect(await rulesOn(written(format), 'a.ts'), format).toContain('no-restricted-syntax')
    }
  })

  // The app sorts names by the reader's own locale.
  it('allows a format that names its locale, and a comparison that does not', async () => {
    const code = written('count.toLocaleString(\'en\'), at.toLocaleDateString(\'en\', { month: \'short\' }), at.toLocaleTimeString(\'en\'), new Intl.NumberFormat(\'en\'), new Intl.DateTimeFormat(\'en\'), names.toSorted((a, b) => a.localeCompare(b)), new Intl.Collator()')
    expect(await rulesOn(code, 'a.ts')).toEqual([])
  })

  // A template has a rule of its own, which antfu's configuration already gives entries: both hold.
  it('refuses one in a template as in a script, beside what antfu refuses there', async () => {
    for (const template of ['<p>{{ count.toLocaleString() }}</p>', '<p :title="at.toLocaleDateString()" />', '<button @click="spot: go()" />']) {
      expect(await rulesOn(component(template), 'A.vue'), template).toContain('vue/no-restricted-syntax')
    }
    expect(await rulesOn(component('<p :title="at.toLocaleDateString(\'en\')">{{ count.toLocaleString(\'en\') }}</p>'), 'A.vue')).not.toContain('vue/no-restricted-syntax')
  })
})

describe('the rules bun lint leaves out', { timeout: 60_000 }, () => {
  // `make web-lint` runs `bun lint` on this configuration, which leaves out ESLint's deprecated formatting rules and
  // says nothing of it: one turned on would be checked by CI's ESLint alone. ESLint's own mark of deprecation is what is
  // refused here, a little wider than what `bun lint` leaves out, so that no list of names has to follow either of them.
  it('turns on no core rule that ESLint has deprecated, for any file it reads', async () => {
    const deprecated = new Set([...builtinRules].filter(([, rule]) => rule.meta?.deprecated).map(([name]) => name))
    // A change of how ESLint marks them would leave nothing to look for.
    expect(deprecated).toContain('max-len')
    const read: string[] = []
    const turnedOn = new Map<string, string>()
    for (const path of filesUnder(root)) {
      // A file that the lint does not read has no configuration.
      const config = await eslint.calculateConfigForFile(path)
      if (!config) {
        continue
      }
      const file = relative(root, path)
      read.push(file)
      for (const [rule, entry] of Object.entries(config.rules ?? {})) {
        const [severity] = [entry].flat()
        if (deprecated.has(rule) && severity !== 0 && severity !== 'off') {
          turnedOn.set(rule, file)
        }
      }
    }
    expect(read).toEqual(expect.arrayContaining(['src/main.ts', 'src/App.vue', 'src/lint.spec.ts', 'build/checks.ts', 'e2e/fixtures.ts', 'eslint.config.js', 'package.json']))
    expect([...turnedOn].map(([rule, file]) => `${rule}, on for ${file}: deprecated by ESLint, so bun lint may not run it; turn on a plugin's rule instead`)).toEqual([])
  })
})
