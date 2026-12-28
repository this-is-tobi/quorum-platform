import type { Page } from '@playwright/test'
import { expect } from './fixtures'

/**
 * The theme a person sees and the contrast: which of the design's four palettes the page wears. Each is told
 * apart by two of its roles, `--background` and `--border` (the design's 3.1; `src/styles/tokens.spec.ts` holds
 * every value of each), which the stylesheet gives by the choices kept on `<html>` or by the system's preferences.
 */
export const palettes = {
  light: { background: '#eff2f5', border: '#d1d9e0' },
  dark: { background: '#0d1117', border: '#30363d' },
  'light more': { background: '#ffffff', border: '#59636e' },
  'dark more': { background: '#010409', border: '#9198a1' },
} as const

/** The name of the palette a theme and a contrast ask for, as `palettes` keys it. */
export function paletteNamed(dark: boolean, more: boolean): keyof typeof palettes {
  return `${dark ? 'dark' : 'light'}${more ? ' more' : ''}`
}

/** Waits until the page wears the palette, as its computed roles say. */
export async function expectPalette(page: Page, palette: keyof typeof palettes, which?: string) {
  // The build's minifier writes `#ffffff` as `#fff`, which is the same colour: both are read in full.
  const full = (colour: string) => /^#[\da-f]{3}$/i.test(colour) ? `#${[...colour.slice(1)].map(digit => digit + digit).join('')}` : colour
  const worn = () => page.evaluate(() => {
    const style = getComputedStyle(document.documentElement)
    return { background: style.getPropertyValue('--background').trim(), border: style.getPropertyValue('--border').trim() }
  }).then(({ background, border }) => ({ background: full(background), border: full(border) }))
  await expect.poll(worn, which ?? palette).toEqual(palettes[palette])
}
