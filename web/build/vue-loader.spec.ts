import type { Component } from 'vue'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { mount } from '@vue/test-utils'
import { afterAll, describe, expect, it } from 'vitest'

// Inside node_modules: the compiled component imports `vue`, which resolves from the folder that holds it.
const folder = mkdtempSync(join(import.meta.dirname, '../node_modules/.vue-loader-'))

afterAll(() => rmSync(folder, { recursive: true, force: true }))

function write(name: string, lines: string[]): string {
  const path = join(folder, name)
  writeFileSync(path, `${lines.join('\n')}\n`)
  return path
}

async function load(path: string): Promise<Component> {
  return (await import(path) as { default: Component }).default
}

describe('the loader of .vue files', () => {
  it('compiles a script in TypeScript, its template and the props an imported interface types', async () => {
    write('props.ts', ['export interface Props { name: string, loud?: boolean }'])
    const greeting = await load(write('Greeting.vue', [
      '<script setup lang="ts">',
      'import type { Props } from \'./props\'',
      'defineProps<Props>()',
      '</script>',
      '<template>',
      '  <p v-if="(name as string).length > 0">{{ loud ? name.toUpperCase() : name }}</p>',
      '</template>',
    ]))

    expect(mount(greeting, { props: { name: 'Ada' } }).text()).toBe('Ada')
    // An empty attribute is `true` only where the compiler read the prop's type from the interface's file.
    expect(mount(greeting, { props: { name: 'Ada' }, attrs: { loud: '' } }).text()).toBe('ADA')
    expect(mount(greeting, { props: { name: '' } }).find('p').exists()).toBe(false)
  })

  it('renders a component that has a template and no script', async () => {
    const still = await load(write('Still.vue', ['<template>', '  <p>still here</p>', '</template>']))

    expect(mount(still).text()).toBe('still here')
  })

  it('names the file and the line of a tag that is never closed', async () => {
    const path = write('Unclosed.vue', ['<script setup lang="ts">', '</script>', '<template>', '  <div>', '    <span>', '  </div>', '</template>'])

    await expect(load(path)).rejects.toThrow(`${path}:5:5 Element is missing end tag.`)
  })

  it('names the file and the line of an expression that does not parse', async () => {
    const path = write('Expression.vue', ['<script setup lang="ts">', '</script>', '<template>', '  <p>', '    {{ 1 + }}', '  </p>', '</template>'])

    await expect(load(path)).rejects.toThrow(/\/Expression\.vue:5:\d+ Error parsing JavaScript expression/)
  })
})
