import { statSync } from 'node:fs'
import { tls } from './server'

/**
 * The files the suite writes and the servers read as secrets: the client's secret and the session key. Where the suite
 * starts (the configuration's `globalSetup`, which runs once the provider that writes them is up), it fails when one is
 * readable or writable by anyone but its owner, whatever mode an earlier run or another tool left there.
 */
export const secretFiles = [tls.clientSecret, tls.sessionKey, tls.key]

export function looseSecrets(files: string[] = secretFiles): string[] {
  return files.flatMap((file) => {
    const mode = statSync(file).mode & 0o777
    return (mode & 0o077) === 0 ? [] : [`${file} is mode ${mode.toString(8)}, not 600`]
  })
}

export default function secretsAreTheirOwners() {
  const loose = looseSecrets()
  if (loose.length > 0) {
    throw new Error(`a test secret is open to more than its owner:\n${loose.join('\n')}`)
  }
}
