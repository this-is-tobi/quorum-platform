import type { Locator, Page } from '@playwright/test'
import { expect, freshSlug, newProject, resultFile, signedIn, signIn, test, upload } from './fixtures'
import { expectPalette, paletteNamed } from './palettes'
import { people } from './server'

// The page wears the palette a person's choices and the system's preferences give together (Decision 6): a
// choice of theme or contrast wins, and where there is none the system's preference leads. Each of the 3 theme
// choices by each of the 3 contrast choices (system, standard, more) is set as `index.html` reads it, the keys
// kept in this browser, with the system emulated both as dark with more contrast and as light with no
// preference, and the computed roles are the palette that state should get. Chromium is the browser that
// emulates both preferences, so it is the one that runs this.
const themes = ['system', 'light', 'dark'] as const
const contrasts = ['system', 'standard', 'more'] as const
const systems = [
  { name: 'dark with more contrast', colorScheme: 'dark', contrast: 'more', dark: true, more: true },
  { name: 'light with no preference', colorScheme: 'light', contrast: 'no-preference', dark: false, more: false },
] as const

test.beforeEach(({ browserName }) => {
  test.skip(browserName !== 'chromium', 'Chromium emulates both of the system\'s preferences.')
})

for (const system of systems) {
  for (const theme of themes) {
    for (const contrast of contrasts) {
      test(`wears the right palette with the theme ${theme} and the contrast ${contrast}, the system being ${system.name}`, async ({ page }) => {
        await page.emulateMedia({ colorScheme: system.colorScheme, contrast: system.contrast, reducedMotion: 'reduce' })
        await page.addInitScript(([chosenTheme, chosenContrast]) => {
          localStorage.removeItem('qp-theme')
          localStorage.removeItem('qp-contrast')
          if (chosenTheme !== 'system') {
            localStorage.setItem('qp-theme', chosenTheme!)
          }
          if (chosenContrast !== 'system') {
            localStorage.setItem('qp-contrast', chosenContrast!)
          }
        }, [theme, contrast])

        await page.goto('/')
        await expect(page.locator('html')).toHaveAttribute('lang', 'en')

        const dark = theme === 'dark' || (theme === 'system' && system.dark)
        const more = contrast === 'more' || (contrast === 'system' && system.more)
        await expectPalette(page, paletteNamed(dark, more))
        await expect(page.locator('html')).toHaveCSS('color-scheme', dark ? 'dark' : 'light')
      })
    }
  }
}

// The focus outline is the one cue every focusable element shares (Decision 5, design 3.1): the kit's classes
// (`outline-none`) must not cancel it, in each of the four palettes. The default button of the upload page is
// reached with the keyboard, as `:focus-visible` needs, and its computed outline is read, and so is the one of
// a chart card's `Chart`/`Table` toggle-group, the kit's one outlined toggle. No page draws a borderless `Toggle`
// today, so none is tested.
const choices = [
  { palette: 'light', theme: 'light', contrast: 'standard' },
  { palette: 'dark', theme: 'dark', contrast: 'standard' },
  { palette: 'light more', theme: 'light', contrast: 'more' },
  { palette: 'dark more', theme: 'dark', contrast: 'more' },
] as const

// The rgb() a computed colour is, from the `--ring` role as tokens.css writes it (#rgb or #rrggbb).
function rgbOf(hex: string): string {
  const digits = hex.length === 4 ? [...hex.slice(1)].map(digit => digit + digit).join('') : hex.slice(1)
  const [red, green, blue] = [0, 2, 4].map(at => Number.parseInt(digits.slice(at, at + 2), 16))
  return `rgb(${red}, ${green}, ${blue})`
}

// The upload page lists the projects there are: one is added, as the admin does, with a result, so that its dashboard draws a chart.
let slug: string
test.beforeAll(async ({ playwright }) => {
  const admin = await signedIn(playwright, people.admin.subject)
  slug = freshSlug('focus')
  await newProject(admin, slug)
  const stored = await upload(admin, slug, resultFile('minimal'))
  expect(stored.status(), await stored.text()).toBe(201)
  await admin.dispose()
})

async function choosePalette(page: Page, theme: string, contrast: string) {
  await page.emulateMedia({ colorScheme: 'light', contrast: 'no-preference', reducedMotion: 'reduce' })
  await page.addInitScript(([chosenTheme, chosenContrast]) => {
    localStorage.setItem('qp-theme', chosenTheme!)
    localStorage.setItem('qp-contrast', chosenContrast!)
  }, [theme, contrast])
}

// Tabs until the element has the focus (`.focus()` alone would not match `:focus-visible`), then reads its outline.
async function expectFocusRing(page: Page, element: Locator) {
  for (let presses = 0; presses < 60 && !(await element.evaluate(node => node === document.activeElement)); presses++) {
    await page.keyboard.press('Tab')
  }
  await expect(element).toBeFocused()

  const ring = await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--ring').trim())
  const outline = () => element.evaluate((node) => {
    const style = getComputedStyle(node)
    return { style: style.outlineStyle, width: Number.parseFloat(style.outlineWidth), color: style.outlineColor }
  })
  // The kit transitions its colours, the outline's too: the colour is polled until the frame has drawn it.
  await expect.poll(async () => (await outline()).color, 'the outline colour').toBe(rgbOf(ring))
  expect((await outline()).style).toBe('solid')
  expect((await outline()).width).toBeGreaterThanOrEqual(2)
}

for (const { palette, theme, contrast } of choices) {
  test(`draws a solid 2 px outline in the ring colour on a button the keyboard reaches, in the palette ${palette}`, async ({ page }) => {
    await choosePalette(page, theme, contrast)
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}/upload`)
    await expect(page.getByRole('heading', { name: 'Upload a result' })).toBeVisible()
    await expectPalette(page, palette)

    await expectFocusRing(page, page.getByRole('button', { name: 'Choose a file' }))
  })

  test(`draws the same outline on the toggle of a chart card, in the palette ${palette}`, async ({ page }) => {
    await choosePalette(page, theme, contrast)
    await signIn(page, people.admin.subject)
    await page.goto(`/projects/${slug}`)
    const toggle = page.locator('[data-slot="toggle-group-item"]').first()
    await expect(toggle).toBeVisible()
    await expectPalette(page, palette)

    await expectFocusRing(page, toggle)
  })
}
