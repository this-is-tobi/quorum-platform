export interface Point { x: number, y: number }

// How far a wire keeps level at each end before it turns.
const level = 34

/** The path from a line's end to a vote: across, a rounded turn, and across again. */
export function wirePath(from: Point, to: Point): string {
  const [x1, y1, x2, y2] = [from.x, from.y, to.x, to.y].map(value => Math.round(value * 10) / 10) as [number, number, number, number]
  return `M${x1} ${y1}C${Math.round((x1 + level) * 10) / 10} ${y1} ${Math.round((x2 - level) * 10) / 10} ${y2} ${x2} ${y2}`
}
