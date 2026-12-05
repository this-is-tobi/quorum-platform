/** What the frame's footer says of the keys, for a view that has none of its own. */
const general = '? shows the keys'

const views: Record<string, string> = {
  queue: 'j k move · enter opens · / filters · d shows or hides the discarded · t f n u r decide · ? shows every key',
  finding: 'j k next and previous finding · escape goes back to the queue · t f n u r decide · ? shows every key',
}

/** The line of keys in the frame's footer (Decision 34) for the view a route names: its own, or the general one. */
export function viewKeys(name: unknown): string {
  return typeof name === 'string' && Object.hasOwn(views, name) ? views[name]! : general
}
