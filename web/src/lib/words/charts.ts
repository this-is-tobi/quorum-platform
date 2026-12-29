/** The label of the chart view of a card, and of its table view. */
export const chartViews = { chart: 'Chart', table: 'Table' } as const

/** The label of a card's view switch: `<title>: view`. */
export function viewLabel(title: string): string {
  return `${title}: view`
}

/** What a card says while its chart loads, once the load is slow: `Loading <title in lower case>…`. */
export function loadingChart(title: string): string {
  return `Loading ${title.toLowerCase()}…`
}

/** The two ends of the range a share that held lies in, in words and never in percentages. */
export const heldAxis = ['never', 'always'] as const
