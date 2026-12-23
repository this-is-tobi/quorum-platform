/** How long the browser has to read a file it was given before its address is let go of. */
const readWithin = 60_000

/** Gives the browser a file to save under a name, as a link that downloads does, for one the page has already read. */
export function saveFile(content: Blob, name: string): void {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(content)
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), readWithin)
}
