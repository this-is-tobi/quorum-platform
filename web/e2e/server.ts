import { fileURLToPath } from 'node:url'

/**
 * The repository's root, with its trailing slash: the binaries and the tools the suite runs are found
 * from it, whoever starts the suite and from wherever.
 */
export const root = fileURLToPath(new URL('../../', import.meta.url))
const tools = `${root}.tools/`

// Several runs of the suite share a machine when each names its part (`make e2e-web-parts`), with ports of its own
// (`QP_E2E_PORT`): what a run writes, its database, its certificates and secrets, its helpers and its results, is the
// part's. A part's name ends up in a database's, so it holds nothing that a database's may not.
/** The part of the suite this run is, when others run beside it. */
export const part = process.env.QP_E2E_PART ?? ''
if (!/^[a-z0-9_]*$/.test(part)) {
  throw new Error(`QP_E2E_PART holds lower-case letters, digits and underscores alone, not ${part}`)
}
const ofPart = part === '' ? '' : `_${part}`

// The test database `make test-db-up` starts (compose.test.yaml), as the app's role,
// `quorum_platform_app`, which owns no table and which row-level security binds. Its
// password is the file that target writes, since a password is never a setting. The
// migration the configuration runs before the servers fills the database, as its
// owner, and the servers serve it. A server a spec starts for itself gets a database
// of its own, since a deployment holds one organization and a spec that needs a
// platform no one has used yet cannot share one.
/** The file `make test-db-up` writes the app role's password to, since a password is never a setting. */
export const databasePasswordFile = `${tools}test-db.password`
const databaseHost = '127.0.0.1:55432'
/** The database the two servers Playwright starts share. */
export const sharedDatabase = `quorum_platform_e2e${ofPart}`

/** The address of a database of the test server, as one of its two roles. */
export function databaseURL(role: 'quorum_platform' | 'quorum_platform_app', name: string) {
  return `postgres://${role}@${databaseHost}/${name}?sslmode=disable`
}

// The throwaway certificate authority, the TLS pair it signs for localhost, the OIDC
// client's secret and the key that seals the sessions, written at test time by the
// command that starts the test provider into a directory git ignores. None of it is
// committed, and none of it is worth anything outside this run.
const written = `${tools}e2e-tls${ofPart}/`
/** Where the throwaway authority, the pair it signs and the two secrets are written. */
export const tls = {
  dir: written,
  ca: `${written}ca.crt`,
  cert: `${written}tls.crt`,
  key: `${written}tls.key`,
  clientSecret: `${written}client-secret`,
  sessionKey: `${written}session-key`,
}

const helpers = `${tools}e2e${ofPart}/`
/** The platform and the CI runner the build wrote (`make build`), and the two helpers the suite builds for itself. */
export const binaries = {
  dir: helpers,
  platform: `${root}bin/quorum-platform`,
  runner: `${root}bin/quorum-runner`,
  testCA: `${helpers}test-ca`,
  provider: `${helpers}oidc-test-provider`,
}

/** The people the test provider signs in, by the subject its login_hint names. The first is the default. */
export const people = {
  admin: { subject: 'admin', name: 'Ada Admin', email: 'ada@example.com' },
  triager: { subject: 'triager', name: 'Tess Triager', email: 'tess@example.com' },
  viewer: { subject: 'viewer', name: 'Vic Viewer', email: 'vic@example.com' },
  newcomer: { subject: 'newcomer', name: 'Nora Newcomer', email: 'nora@example.com' },
  // Holds no role in the organization: a spec gives them one on the projects it names, and none elsewhere.
  outsider: { subject: 'outsider', name: 'Olga Outsider', email: 'olga@example.com' },
}

const first = Number(process.env.QP_E2E_PORT ?? '18080')

/** An app's port, its internal port and the provider's, for one of the suite's servers. */
export interface Ports {
  app: number
  internal: number
  provider: number
}

// The two servers Playwright starts take fixed ports, which it finds free or refuses to start on: the app
// and the provider on loopback, opened at `localhost`, never `127.0.0.1`, since a browser treats the two as
// different sites and the sign-in depends on the name (PF7). The servers a spec starts for itself ask the
// operating system for theirs (`startStack`), so that none waits on a port an earlier one still held.
function ports(offset: number): Ports {
  return { app: first + offset, internal: first + 1000 + offset, provider: first + 10 + offset }
}

/** The ports of the server every spec but the sign-in's runs against, offset 0 and 10 for its provider. */
export const mainPorts = ports(0)
/** The ports of the server a spec that breaks the policy on purpose runs against. */
const breakingPorts = ports(1)

/** The address of a test provider that listens on the port, which its issuer is. */
export function providerURL(port: number) {
  return `https://localhost:${port}`
}

/** What decides the environment of a server: its ports, its mode, its database and the first admin. */
export interface Settings {
  /** The app's port and the internal one, as the suite's servers listen on them. */
  ports: Ports
  /** oidc serves https and signs in through the test provider; local serves http, with a code. */
  mode: 'oidc' | 'local'
  database: string
  bootstrapAdmin?: string
  /** The CI issuers the platform trusts, as `QUORUM_PLATFORM_CI_ISSUERS` writes them: GitHub Actions' alone when none. */
  ciIssuers?: string[]
  /** The strength the platform asks of a sign-in before a change of who can do what (`acr`): any when none is named. */
  stepUpACR?: string
}

/** A word the shell reads whole, whatever it holds: a path with a space in it is one word. */
export function shellWord(word: string): string {
  return `'${word.replaceAll('\'', '\'\\\'\'')}'`
}

/** The address people open the server at. */
export function appURL(settings: Pick<Settings, 'ports' | 'mode'>) {
  return `${settings.mode === 'oidc' ? 'https' : 'http'}://localhost:${settings.ports.app}`
}

/** The settings a server starts with, as the environment says them. */
export function environment(settings: Settings): Record<string, string> {
  const env: Record<string, string> = {
    QUORUM_PLATFORM_LISTEN: `127.0.0.1:${settings.ports.app}`,
    QUORUM_PLATFORM_INTERNAL_LISTEN: `127.0.0.1:${settings.ports.internal}`,
    QUORUM_PLATFORM_PUBLIC_URL: appURL(settings),
    // The policy is enforced here whatever the default is: this suite is what
    // proves the app runs under it.
    QUORUM_PLATFORM_CSP_REPORT_ONLY: 'false',
    QUORUM_PLATFORM_LOG_LEVEL: 'warn',
    QUORUM_PLATFORM_DATABASE_URL: databaseURL('quorum_platform_app', settings.database),
    QUORUM_PLATFORM_DATABASE_PASSWORD_FILE: databasePasswordFile,
  }
  if (settings.ciIssuers !== undefined) {
    env.QUORUM_PLATFORM_CI_ISSUERS = settings.ciIssuers.join(',')
  }
  if (settings.mode === 'oidc') {
    Object.assign(env, {
      QUORUM_PLATFORM_TLS_CERT_FILE: tls.cert,
      QUORUM_PLATFORM_TLS_KEY_FILE: tls.key,
      QUORUM_PLATFORM_OIDC_ISSUER: providerURL(settings.ports.provider),
      QUORUM_PLATFORM_OIDC_CA_FILE: tls.ca,
      QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE: tls.clientSecret,
      QUORUM_PLATFORM_SESSION_KEY_FILE: tls.sessionKey,
    })
    if (settings.bootstrapAdmin) {
      env.QUORUM_PLATFORM_BOOTSTRAP_ADMIN = settings.bootstrapAdmin
    }
    if (settings.stepUpACR) {
      env.QUORUM_PLATFORM_OIDC_STEP_UP_ACR = settings.stepUpACR
    }
  }
  return env
}

/**
 * The test provider's command line, for the platform that listens on the app port it is given. With an `acr` it signs everyone in at
 * that strength, whatever a platform asks for.
 */
export function providerArguments(ports: Pick<Ports, 'app' | 'provider'>, acr?: string): string[] {
  return [
    '--listen',
    `127.0.0.1:${ports.provider}`,
    '--issuer',
    providerURL(ports.provider),
    '--client-secret-file',
    tls.clientSecret,
    '--redirect-uri',
    `https://localhost:${ports.app}/auth/callback`,
    '--tls-cert-file',
    tls.cert,
    '--tls-key-file',
    tls.key,
    ...Object.values(people).flatMap(person => ['--user', `${person.subject}:${person.name}:${person.email}`]),
    ...(acr === undefined ? [] : ['--acr', acr]),
  ]
}

/**
 * The claims a CI forge's tokens carry, as the field names of `oidctest.CIClaims` write them: the job of the repository,
 * its workflow, the ref and the commit it ran on, and the ids a trust binding is matched on.
 */
export interface ForgeClaims {
  Repository: string
  Owner: string
  Workflow: string
  Ref: string
  SHA: string
  Event: string
  Actor: string
  RunnerEnvironment: string
  RepositoryID: number
  OwnerID: number
  RunID: number
  RunAttempt: number
}

/**
 * The command line of a CI forge: the test provider again, with its two CI flags. It listens on http at the loopback address
 * alone, which is what a runner may ask for a token at and a platform may trust as an issuer in the tests, and holds the
 * one client and the one person the provider's flags require, which nothing signs in with.
 */
export function forgeArguments(ports: Pick<Ports, 'app'> & { forge: number }, files: { requestToken: string, claims: string }): string[] {
  return [
    '--listen',
    `127.0.0.1:${ports.forge}`,
    '--issuer',
    forgeIssuer(ports.forge),
    '--client-secret-file',
    tls.clientSecret,
    '--redirect-uri',
    `http://localhost:${ports.app}/auth/callback`,
    '--user',
    'forge:Forge:forge@example.com',
    '--ci-request-token-file',
    files.requestToken,
    '--ci-claims-file',
    files.claims,
  ]
}

/** The issuer of a forge that listens on the port: its address, which is how the platform tells its tokens. */
export function forgeIssuer(port: number) {
  return `http://127.0.0.1:${port}`
}

function server(settings: Settings) {
  return {
    appURL: appURL(settings),
    internalURL: `http://127.0.0.1:${settings.ports.internal}`,
    env: environment(settings),
  }
}

/**
 * The server the specs run against, whose count of policy reports must stay zero: the OIDC
 * mode, over https at `localhost` with the pair of the throwaway authority (R4), signing
 * people in through the test provider. The first admin is named by the subject `admin`.
 */
export const main = server({ ports: mainPorts, mode: 'oidc', database: sharedDatabase, bootstrapAdmin: people.admin.subject })

/**
 * The origins the suite's servers answer at. A page may ask the apps' for anything, and the providers' only by
 * a redirect of a navigation (the sign-in's), so that a request the page makes of its own to either is no
 * request the spec's pages may make. A server a spec starts for itself adds its origins while it runs.
 */
export const origins = {
  apps: new Set<string>(),
  providers: new Set<string>(),
}

/**
 * The server a spec that breaks the policy on purpose runs against: the policy is the
 * same in both modes, and a report a browser delivers long after the spec ends must
 * never reach the first server's count.
 */
export const breaking = server({ ports: breakingPorts, mode: 'local', database: sharedDatabase })

for (const { appURL: address } of [main, breaking]) {
  origins.apps.add(new URL(address).origin)
}
origins.providers.add(new URL(providerURL(mainPorts.provider)).origin)

/**
 * How long the suite waits for a policy report to reach a server's count, in milliseconds: the control of
 * `policy.spec.ts` polls for one up to it, and the last spec of each browser waits it out before it reads the
 * count. A report is sent by the browser, so only the wait can say it is not on its way. Measured on the
 * control, over five runs each: Firefox delivered in 31 to 137 ms, WebKit in 9 to 22 ms, so the bound is
 * about forty times the slowest; headless Chromium delivers none.
 */
export const reportBound = 5_000
