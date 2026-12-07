const firstLetter = /[\p{L}\p{N}]/u

function startOf(word: string): string {
  return Array.from(word).find(char => firstLetter.test(char))?.toUpperCase() ?? ''
}

/**
 * The letters an avatar draws for a name: the first letter or digit of its first word and of its last,
 * upper case, or of its only word. A character a person cannot see, or a mark that is no letter, is never
 * one, so what a name hides does not reach the avatar.
 */
export function initials(name: string): string {
  const words = name.split(/\s+/).map(startOf).filter(letter => letter !== '')
  return words.length < 2 ? (words[0] ?? '') : `${words[0]}${words.at(-1)}`
}
