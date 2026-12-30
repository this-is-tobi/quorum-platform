// The app's sizes are in rem, which follows the reader's own font size: these say a size, and that size, in a script.

/** A size drawn at so many pixels at the usual 16px of text, as the rem that follows the reader's. */
export function inRem(pixels: number): string {
  return `${pixels / 16}rem`
}

/** How many times the usual size the reader's text is, from the page's root; 1 where it cannot be read. */
export function textScale(): number {
  const size = Number.parseFloat(getComputedStyle(document.documentElement).fontSize)
  return size > 0 ? size / 16 : 1
}
