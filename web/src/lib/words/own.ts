// A word a result carries is looked up as its own key, never through the prototype: a
// result is an attacker's text, and `constructor` is no code.
export function own(table: Record<string, string>, key: string): string | undefined {
  return Object.hasOwn(table, key) ? table[key] : undefined
}
