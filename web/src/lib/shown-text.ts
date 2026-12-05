// Quorum's own class of the characters a person cannot see, which its `showHidden`
// draws as labels: the control, format and surrogate characters, the default ignorable
// code points and the line and paragraph separators.
const hidden = /[\p{Cc}\p{Cf}\p{Cs}\p{Default_Ignorable_Code_Point}\p{Zl}\p{Zp}]/gu

/**
 * Text a model, a diff, a scanner or a person wrote, as a page shows it: each character
 * a person could not see written as `<U+XXXX>`, four hex digits at least, in upper case.
 * It is quorum's `showHidden` (Decision 29), held to the vectors of every release the
 * platform reads, so what the app shows is what quorum's own reports show.
 */
export function shownText(text: string): string {
  return text.replace(hidden, char => `<U+${(char.codePointAt(0) ?? 0).toString(16).toUpperCase().padStart(4, '0')}>`)
}
