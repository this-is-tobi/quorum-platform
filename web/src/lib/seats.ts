import type { components } from '~/types/api'

type OpenGroup = components['schemas']['OpenGroup']
type Counted = components['schemas']['Counted']

/** The judgements a seat can wear, in the order they are seated from the left and said. */
export const judged = ['undecided', 'true', 'not-exploitable', 'false'] as const

export type Judged = typeof judged[number]

export type JudgedCounts = Record<Judged, number>

/** The half ring seats are laid in: the radii of its first and last rows, the radius of a seat and the most rows. */
export interface Room { inner: number, outer: number, radius: number, rows: number }

/** The half circle at the head of a page. */
export const pageRoom: Room = { inner: 128, outer: 228, radius: 16, rows: 6 }

/** The small one in a row of a list. */
export const rowRoom: Room = { inner: 34, outer: 62, radius: 5.5, rows: 3 }

/** The one the sign-in pages open on: the page's, held to the three rows its thirty-one seats take. */
export const doorRoom: Room = { inner: 128, outer: 228, radius: 16, rows: 3 }

/** A seat's `judgement` is what it wears: a judgement, nothing, or the reader's own seat at the door. */
export interface Seating { per: number, radius: number, width: number, height: number, seats: { judgement: Judged | 'free' | 'yours', x: number, y: number }[] }

// What a seat's radius is multiplied by in one row, two and so on: past three the rows close in on one another.
const shrink = [1, 1, 1, 0.76, 0.6, 0.5]

// One row and two hold fewer than their length would take: more in so few rows reads as a rim, not as a half circle.
const mostInFirstRows = [7, 16]

// A seat and the gap to its neighbour, in seat radii.
const pitch = 2.45

// Seats that each stand for several findings show a proportion, not a count, so fewer and larger ones are drawn than
// the room would hold.
const mostGroupedSeats = 80

interface Layout { radii: number[], radius: number, holds: number }

/** The ways a room can be filled, from one row to its most, each with what it holds. */
function layoutsOf(room: Room): Layout[] {
  return shrink.slice(0, room.rows).map((factor, last) => {
    const radii = Array.from({ length: last + 1 }, (_, row) => last === 0 ? (room.inner + room.outer) / 2 : room.inner + (room.outer - room.inner) * row / last)
    const radius = room.radius * factor
    const along = radii.reduce((sum, rowRadius) => sum + Math.floor(Math.PI * rowRadius / (pitch * radius)) + 1, 0)
    return { radii, radius, holds: Math.min(along, mostInFirstRows[last] ?? along) }
  })
}

const capacityOf = (layouts: Layout[]) => layouts.at(-1)!.holds

/** The places of `n` seats in rows of these radii, shared out by each row's length, from the far left to the far right. */
function placesOf(n: number, radii: number[]) {
  const length = radii.reduce((sum, radius) => sum + radius, 0)
  let left = n
  return radii.flatMap((radius, row) => {
    const inRow = row === radii.length - 1 ? left : Math.round(n * radius / length)
    left -= inRow
    return Array.from({ length: inRow }, (_, seat) => ({ angle: Math.PI * (inRow === 1 ? 0.5 : 1 - seat / (inRow - 1)), radius }))
  }).sort((a, b) => b.angle - a.angle || b.radius - a.radius)
}

const hundredth = (n: number) => Math.round(n * 100) / 100

function seating(judgements: Seating['seats'][number]['judgement'][], per: number, room: Room, layouts: Layout[]): Seating {
  const layout = layouts.find(candidate => judgements.length <= candidate.holds) ?? layouts.at(-1)!
  const width = 2 * (room.outer + room.radius)
  const height = room.outer + 2 * room.radius
  const seats = placesOf(judgements.length, layout.radii).map(({ angle, radius }, at) => ({
    judgement: judgements[at]!,
    x: hundredth(width / 2 + Math.cos(angle) * radius),
    y: hundredth(height - room.radius - Math.sin(angle) * radius),
  }))
  return { per, radius: layout.radius, width, height, seats }
}

/**
 * What a seat stands for among groups of findings that each take their own seats: 1 while every finding has one, then
 * the first of 2, 5, 10, 20, 50 and so on that leaves few enough. The capacity is the page's half circle unless given.
 */
export function findingsPerSeat(groups: readonly number[], capacity = capacityOf(layoutsOf(pageRoom))): number {
  const seatsFor = (per: number) => groups.reduce((sum, findings) => sum + Math.ceil(findings / per), 0)
  if (seatsFor(1) <= capacity) {
    return 1
  }
  const most = Math.min(mostGroupedSeats, capacity)
  for (let decade = 1; ; decade *= 10) {
    for (const step of [2, 5, 10]) {
      if (seatsFor(step * decade) <= most) {
        return step * decade
      }
    }
  }
}

/** The judgement of each seat, a judgement's seats side by side in the order of `judged`; a seat stands for `per` findings. */
export function judgementsOf(counts: JudgedCounts, per = 1): Judged[] {
  return judged.flatMap(judgement => Array.from<Judged>({ length: Math.ceil(counts[judgement] / per) }).fill(judgement))
}

/** A half circle of seats for these counts: one a finding while they fit the room, then one for several. */
export function seatsOf(counts: JudgedCounts, room: Room): Seating {
  const layouts = layoutsOf(room)
  const per = findingsPerSeat(judged.map(judgement => counts[judgement]), capacityOf(layouts))
  return seating(judgementsOf(counts, per), per, room, layouts)
}

/** A room with nobody in it: `n` empty seats, and no more than it holds. */
export function freeSeats(n: number, room: Room): Seating {
  const layouts = layoutsOf(room)
  const empty = Array.from<'free'>({ length: Math.min(n, capacityOf(layouts)) }).fill('free')
  return seating(empty, 1, room, layouts)
}

/**
 * The door of the platform: thirty-one empty seats and, in the middle of the inner row, the reader's own. That row holds an
 * odd number, so one seat of it stands in the middle of the half circle.
 */
export function doorSeats(): Seating {
  const room = freeSeats(31, doorRoom)
  return { ...room, seats: room.seats.map(seat => seat.x === room.width / 2 ? { ...seat, judgement: 'yours' } : seat) }
}

/** A group's figure for each judgement, the count with the queue that lists it: where the API's names meet `judged`. */
export function countedOf(group: OpenGroup): Record<Judged, Counted> {
  return { undecided: group.undecided, true: group.true, 'not-exploitable': group.notExploitable, false: group.false }
}

/** A group's count of each judgement. */
export function countsOf(group: OpenGroup): JudgedCounts {
  const counted = countedOf(group)
  return {
    undecided: counted.undecided.count,
    true: counted.true.count,
    'not-exploitable': counted['not-exploitable'].count,
    false: counted.false.count,
  }
}
