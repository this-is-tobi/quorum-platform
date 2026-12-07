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

/** The button that asks a card's chart again. */
export const reloadChart = 'Reload'

/** The x axis of the dot and interval chart, in words and never in percentages: from none to all of the judged findings. */
export const heldAxis = ['none', '1 in 4', 'half', '3 in 4', 'all'] as const
