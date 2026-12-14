import type { components } from '~/types/api'
import { api } from '~/lib/api'

/** How long the organization's decisions hold, as the platform holds it: the days of a not exploitable judgement and of a suppression. */
export type Expiries = components['schemas']['Settings']

/** Reads the organization's expiries, which every role that reads findings may; throws the problem of a refusal. */
export async function readExpiries(): Promise<Expiries> {
  const { data } = await api.GET('/v1/settings/triage')
  if (data === undefined) {
    throw new Error('the platform answered the expiries with nothing')
  }
  return data
}

/** The days a decision may hold, which the platform allows: from the first to the 3,650th. */
export const expiryDays = { min: 1, max: 3650 } as const
