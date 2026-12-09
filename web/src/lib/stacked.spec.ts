import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { stackedQuery } from './stacked'

describe('stackedQuery', () => {
  it('is the media query the stacked table\'s stylesheet is written under', () => {
    const css = readFileSync(join(import.meta.dirname, '../styles/stack.css'), 'utf8')

    expect(css).toContain(`@media ${stackedQuery} {`)
  })
})
