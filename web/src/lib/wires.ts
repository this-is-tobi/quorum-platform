export interface Point { x: number, y: number }

// How far a wire keeps level at each end before it turns.
const level = 34

/** The path from a line's end to a vote: across, a rounded turn, and across again. */
export function wirePath(from: Point, to: Point): string {
  const [x1, y1, x2, y2] = [from.x, from.y, to.x, to.y].map(value => Math.round(value * 10) / 10) as [number, number, number, number]
  return `M${x1} ${y1}C${Math.round((x1 + level) * 10) / 10} ${y1} ${Math.round((x2 - level) * 10) / 10} ${y2} ${x2} ${y2}`
}

/** The most people, and the most projects, a team's wires are drawn for: past that they are a tangle to rows out of sight. */
export const busLimit = 14

// A measure to a tenth of a pixel, which is all a path needs.
const tenth = (n: number) => Math.round(n * 10) / 10

/**
 * A team's wires, one line that leaves the people and parts for the projects: a stub from each person to a line 20px beside
 * them, then one curve from the middle of that line to each project. Nothing without a person or a project.
 */
export function busPath(from: Point[], to: Point[]): string[] {
  const [first, last] = [from[0], from.at(-1)]
  if (first === undefined || last === undefined || to.length === 0) {
    return []
  }
  const bus = tenth(first.x + 20)
  const middle = tenth((first.y + last.y) / 2)
  const stubs = from.map(point => `M${tenth(point.x)} ${tenth(point.y)}H${bus}`).join('')
  return [
    `${stubs}M${bus} ${tenth(first.y)}V${tenth(last.y)}`,
    ...to.map(point => `M${bus} ${middle}C${bus + 40} ${middle} ${tenth(point.x - 40)} ${tenth(point.y)} ${tenth(point.x)} ${tenth(point.y)}`),
  ]
}
