/** One thing a line of facts holds: a path that leads its words, the words, and a place under them. */
export interface FactItem {
  path?: string
  text?: string
  under?: string
}

/** A line of facts: what it is about, and what it holds. One with no name is drawn without one. */
export interface Fact {
  label: string
  items: FactItem[]
}
