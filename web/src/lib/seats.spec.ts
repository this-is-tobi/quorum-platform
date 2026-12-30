import type { JudgedCounts, Room, Seating } from './seats'
import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { countedOf, countsOf, doorRoom, doorSeats, findingsPerSeat, freeSeats, judged, pageRoom, rowRoom, seatsOf } from './seats'

function counts(undecided: number, held = 0, notExploitable = 0, rejected = 0): JudgedCounts {
  return { undecided, true: held, 'not-exploitable': notExploitable, false: rejected }
}

const seated = (seating: Seating) => judged.map(judgement => seating.seats.filter(seat => seat.judgement === judgement).length)

/** The middle of the half circle's base, which the rows are drawn around. */
const centreOf = (seating: Seating, room: Room) => ({ x: seating.width / 2, y: seating.height - room.radius })

/** How many rows the seats sit in, told apart by their distance from the middle of the base. */
function rowsOf(seating: Seating, room: Room) {
  const centre = centreOf(seating, room)
  return new Set(seating.seats.map(seat => Math.round(Math.hypot(seat.x - centre.x, centre.y - seat.y)))).size
}

/** A seat's angle: a half turn at the far left of the half circle, none at the far right. */
function angleOf(seat: { x: number, y: number }, centre: { x: number, y: number }) {
  return Math.atan2(centre.y - seat.y, seat.x - centre.x)
}

describe('seatsOf', () => {
  it.each([
    // The findings, the room, the findings a seat, the seats of each judgement, the rows and a seat's radius.
    ['31 findings', counts(12, 7, 4, 8), pageRoom, 1, [12, 7, 4, 8], 3, 16],
    ['nothing', counts(0), pageRoom, 1, [0, 0, 0, 0], 0, 16],
    ['7, one row', counts(7), pageRoom, 1, [7, 0, 0, 0], 1, 16],
    ['8, two rows', counts(8), pageRoom, 1, [8, 0, 0, 0], 2, 16],
    ['16, still two rows', counts(16), pageRoom, 1, [16, 0, 0, 0], 2, 16],
    ['17, three rows', counts(17), pageRoom, 1, [17, 0, 0, 0], 3, 16],
    ['174, the whole room', counts(174), pageRoom, 1, [174, 0, 0, 0], 6, 8],
    ['175, one past the room', counts(175), pageRoom, 5, [35, 0, 0, 0], 3, 16],
    ['1,240 findings', counts(412, 186, 94, 548), pageRoom, 20, [21, 10, 5, 28], 4, 12.16],
    ['302, two judgements of one finding or none', counts(300, 1, 0, 1), pageRoom, 5, [60, 1, 0, 1], 4, 12.16],
    ['90,000 findings', counts(90000), pageRoom, 2000, [45, 0, 0, 0], 3, 16],
    ['1,240 findings in a row\'s room', counts(412, 186, 94, 548), rowRoom, 50, [9, 4, 2, 11], 3, 5.5],
  ])('seats %s as the drawing does', (_, findings, room, per, seats, rows, radius) => {
    const seating = seatsOf(findings, room)

    expect({ per: seating.per, seats: seated(seating), rows: rowsOf(seating, room) }).toEqual({ per, seats, rows })
    expect(seating.radius).toBeCloseTo(radius, 10)
  })

  it.each([
    ['page', pageRoom, 488, 260],
    ['row', rowRoom, 135, 73],
  ])('takes the size of the %s room, whatever it seats', (_, room, width, height) => {
    for (const findings of [counts(0), counts(3), counts(174), counts(1240)]) {
      expect(seatsOf(findings, room)).toMatchObject({ width, height })
    }
  })

  it.each([
    ['page', pageRoom],
    ['row', rowRoom],
  ])('seats every total up to 200 apart from one another and inside the %s room', (_, room) => {
    for (let total = 1; total <= 200; total++) {
      for (const findings of [counts(total), counts(Math.ceil(total / 2), Math.floor(total / 4), 1, total % 3)]) {
        const { seats, radius, width, height } = seatsOf(findings, room)
        const closest = Math.min(...seats.flatMap((seat, at) => seats.slice(at + 1).map(other => Math.hypot(seat.x - other.x, seat.y - other.y))))
        const inside = seats.every(seat => seat.x >= radius && seat.x <= width - radius && seat.y >= radius && seat.y <= height - radius)

        expect({ total, apart: closest >= 2 * radius, inside }).toEqual({ total, apart: true, inside: true })
      }
    }
  })

  it.each([
    ['page', pageRoom],
    ['row', rowRoom],
  ])('seats the judgements in their order from the left of the %s room', (_, room) => {
    for (const findings of [counts(12, 7, 4, 8), counts(3, 1, 1, 1), counts(412, 186, 94, 548), counts(0, 5, 0, 5)]) {
      const seating = seatsOf(findings, room)
      const centre = centreOf(seating, room)
      const angles = judged.map(judgement => seating.seats.filter(seat => seat.judgement === judgement).map(seat => angleOf(seat, centre))).filter(group => group.length > 0)

      for (const [at, group] of angles.slice(1).entries()) {
        // The seats of one column share an angle, up to the rounding of their places.
        expect(Math.min(...angles[at]!)).toBeGreaterThanOrEqual(Math.max(...group) - 0.001)
      }
    }
  })

  it('seats none of a judgement that has nothing, and gives one with a few a seat of its own past the room', () => {
    expect(seated(seatsOf(counts(9000, 1, 0, 1), pageRoom))).toEqual([45, 1, 0, 1])
  })

  it('leaves at most 80 seats past a room that holds more', () => {
    for (let total = 175; total <= 2000; total++) {
      expect(seatsOf(counts(total), pageRoom).seats.length, `${total} findings`).toBeLessThanOrEqual(80)
    }
  })
})

describe('freeSeats', () => {
  it.each([
    [31, pageRoom, 3, 16],
    [23, pageRoom, 3, 16],
    [11, rowRoom, 2, 5.5],
  ])('lays out %d empty seats as that many findings would sit', (n, room, rows, radius) => {
    const seating = freeSeats(n, room)

    expect(seating.seats.map(seat => seat.judgement)).toEqual(Array.from({ length: n }).fill('free'))
    expect({ per: seating.per, radius: seating.radius, rows: rowsOf(seating, room) }).toEqual({ per: 1, radius, rows })
    expect(seating.seats.map(({ x, y }) => [x, y])).toEqual(seatsOf(counts(n), room).seats.map(({ x, y }) => [x, y]))
  })

  it('has no more seats than the room holds', () => {
    expect(freeSeats(500, pageRoom).seats).toHaveLength(174)
    expect(freeSeats(500, rowRoom).seats).toHaveLength(35)
  })
})

describe('doorSeats', () => {
  it('seats thirty-one in three rows, every one free but the one in the middle of the inner row', () => {
    const seating = doorSeats()

    expect(seating.seats).toHaveLength(31)
    expect(rowsOf(seating, doorRoom)).toBe(3)
    expect(seating.seats.filter(seat => seat.judgement === 'free')).toHaveLength(30)
    const [yours] = seating.seats.filter(seat => seat.judgement === 'yours')
    const centre = centreOf(seating, doorRoom)
    expect(yours).toEqual({ judgement: 'yours', x: centre.x, y: centre.y - doorRoom.inner })
  })

  it('takes the place of the free seats, so that the room is drawn as it is', () => {
    expect(doorSeats().seats.map(({ x, y }) => [x, y])).toEqual(freeSeats(31, doorRoom).seats.map(({ x, y }) => [x, y]))
    expect(doorSeats()).toMatchObject({ width: 488, height: 260, radius: 16 })
  })
})

describe('countsOf', () => {
  const counted = (count: number) => ({ count })
  const group: components['schemas']['OpenGroup'] = {
    key: 'acme',
    label: 'acme',
    open: counted(34),
    suppressed: counted(3),
    undecided: counted(12),
    true: counted(7),
    notExploitable: counted(4),
    false: counted(8),
    unreviewed: counted(2),
  }

  it('gives each judgement its count, by the name the API gives it', () => {
    expect(countsOf(group)).toEqual({ undecided: 12, true: 7, 'not-exploitable': 4, false: 8 })
  })

  it('gives each judgement the figure of the group, the queue that lists it with it', () => {
    const filter = { project: 'acme', q: 'status:open judgement:not-exploitable' }

    expect(countedOf({ ...group, notExploitable: { count: 4, filter } })['not-exploitable']).toEqual({ count: 4, filter })
  })

  it('gives a seat to each finding of any groups while the page\'s 174 hold them, and then one to several', () => {
    expect(findingsPerSeat([96, 40, 34, 4])).toBe(1)
    expect(findingsPerSeat([96, 40, 36, 3])).toBe(5)
    expect(findingsPerSeat([0, 0])).toBe(1)
  })
})
