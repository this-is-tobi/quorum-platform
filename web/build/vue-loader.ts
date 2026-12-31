// What `bun test` loads a .vue file with, as Vite's plugin does for the app: the same compiler on the same
// descriptor. Styles are not compiled: no component has a <style> block. A stack trace names the .vue file with the
// line of the compiled code, not of the source: Bun reads no source map that a plugin hands it with TypeScript.
import { readFileSync } from 'node:fs'
import { plugin } from 'bun'
// Vue's own entry to the compiler, which also hands it TypeScript: it reads the types a component's props import.
import { compileScript, compileTemplate, parse } from 'vue/compiler-sfc'

type CompilerError = string | { message: string, loc?: { start: { line: number, column: number } } }

// Where an editor looks for it: the file, then the line and the column.
function failure(path: string, error: CompilerError): Error {
  if (typeof error === 'string') {
    return new Error(`${path} ${error}`)
  }
  const at = error.loc ? `:${error.loc.start.line}:${error.loc.start.column}` : ''
  return new Error(`${path}${at} ${error.message}`)
}

function compile(path: string): string {
  const { descriptor, errors } = parse(readFileSync(path, 'utf8'), { filename: path })
  if (errors[0]) {
    throw failure(path, errors[0])
  }
  const script = descriptor.script || descriptor.scriptSetup
    ? compileScript(descriptor, { id: path, genDefaultAs: '_sfc_main' })
    : undefined
  let code = script?.content ?? 'const _sfc_main = {}'
  if (descriptor.template) {
    const template = compileTemplate({
      id: path,
      filename: path,
      source: descriptor.template.content,
      // The descriptor's tree, so that an error's line is the file's and not the template's.
      ast: descriptor.template.ast,
      compilerOptions: { bindingMetadata: script?.bindings, expressionPlugins: ['typescript'] },
    })
    if (template.errors[0]) {
      throw failure(path, template.errors[0])
    }
    code += `\n${template.code.replace('export function render', 'function _sfc_render')}\n_sfc_main.render = _sfc_render`
  }
  return `${code}\n_sfc_main.__file = ${JSON.stringify(path)}\nexport default _sfc_main`
}

plugin({
  name: 'vue',
  setup(build) {
    build.onLoad({ filter: /\.vue$/ }, ({ path }) => ({ loader: 'ts', contents: compile(path) }))
  },
})
