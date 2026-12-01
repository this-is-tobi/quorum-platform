import { fileURLToPath } from 'node:url'

// The test database `make test-db-up` starts (compose.test.yaml), as the app's role,
// `quorum_platform_app`, which owns no table and which row-level security binds. Its
// password is the file that target writes, since a password is never a setting. The
// migration the configuration runs before the servers fills the database, as its
// owner, and both servers serve it.
const database = {
  QUORUM_PLATFORM_DATABASE_URL: 'postgres://quorum_platform_app@127.0.0.1:55432/quorum_platform_e2e?sslmode=disable',
  QUORUM_PLATFORM_DATABASE_PASSWORD_FILE: fileURLToPath(new URL('../../.tools/test-db.password', import.meta.url)),
}

// Where the platform runs under the suite: the binary `make build` wrote, on
// loopback ports the suite owns. The app is opened at `localhost`, never
// `127.0.0.1`, since a browser treats the two as different sites and the sign-in
// specs of later tasks depend on the name.
//
// There are two servers, alike but for their ports. The specs run against the first,
// whose count of policy reports must stay zero: it is what proves the app breaks
// no rule of its policy. A spec that breaks the policy on purpose runs against the
// second, so that its reports, which a browser may deliver long after the spec
// ends, never reach that count.
function server(port: number, internalPort: number) {
  const app = `http://localhost:${port}`
  return {
    appURL: app,
    internalURL: `http://127.0.0.1:${internalPort}`,
    env: {
      QUORUM_PLATFORM_LISTEN: `127.0.0.1:${port}`,
      QUORUM_PLATFORM_INTERNAL_LISTEN: `127.0.0.1:${internalPort}`,
      QUORUM_PLATFORM_PUBLIC_URL: app,
      // The policy is enforced here whatever the default is: this suite is what
      // proves the app runs under it.
      QUORUM_PLATFORM_CSP_REPORT_ONLY: 'false',
      QUORUM_PLATFORM_LOG_LEVEL: 'warn',
      ...database,
    },
  }
}

const first = Number(process.env.QP_E2E_PORT ?? '18080')

/** The server the specs run against, whose count of policy reports must stay zero. */
export const main = server(first, first + 1000)
/** The server a spec that breaks the policy on purpose runs against. */
export const breaking = server(first + 1, first + 1001)
