// @vitest-environment node
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { ESLint } from 'eslint'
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
