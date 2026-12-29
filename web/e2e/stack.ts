import type { ChildProcess } from 'node:child_process'
import type { Server } from 'node:net'
import type { ForgeClaims, Ports } from './server'
import { execFile, execFileSync, spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { connect, createServer } from 'node:net'
import { promisify } from 'node:util'
import { appURL, binaries, databasePasswordFile, databaseURL, environment, forgeArguments, forgeIssuer, origins, providerArguments, providerURL, root, sharedDatabase, shellWord } from './server'

/**
 * A platform a spec starts for itself, over a database no one has used yet: the first-run
 * page, the person with no role and the console's code each need a platform in a state the
 * shared server has left behind after its first spec. It is stopped, and its database
 * dropped, when the spec is done.
 */
export interface Stack {
  appURL: string
  /** The ports the operating system gave this platform, its internal one, its provider's and its CI forge's. */
  ports: Ports & { forge: number }
  /** The newest one-time code the platform printed on its console since it last started, in the local mode. */
  code: () => Promise<string>
  /** Makes the sign-in of every session as old as this, as if the people had signed in then and worked since. */
  ageSignIns: (minutes: number) => void
  /** Stops the platform and starts it again over the same database: the sessions hold, and in the local mode it prints another code. */
  restart: () => Promise<void>
  /** The CI forge the platform trusts, when the spec asked for one. */
  forge?: Forge
  /** Runs `quorum-runner submit` of the result file to the project at a terminal, with no CI token, as a person does. */
  terminal: (project: string, file: string) => Terminal
  stop: () => Promise<void>
}

/** A `quorum-runner` run at a pseudo-terminal, whose screen a spec reads and whose end it waits for. */
interface Terminal {
  /** What the runner has written to its terminal so far, stdout and stderr together, as a person's screen holds them. */
  screen: () => string
  /** The code the runner shows for a person to type on the project's page, once it has shown it. */
  code: () => Promise<string>
  /** The runner's exit code, once it has exited. */
  exit: () => Promise<number>
  /** Ends a runner that still waits, for a spec that is done with it. */
  kill: () => void
}

/** A CI forge beside the platform, and what a job of it does. */
interface Forge {
  /** The forge's issuer, which a trust binding names. */
  issuer: string
  /** Runs `quorum-runner submit` of the result file to the project, as a job of the forge does: with the two variables the forge gives. */
  submit: (project: string, file: string) => Promise<{ code: number, stdout: string, stderr: string }>
}

/** What a spec asks of the platform it starts. */
export interface StackOptions {
  mode: 'oidc' | 'local'
  bootstrapAdmin?: string
  /** The claims of the tokens of a CI forge, which the platform then trusts as its one CI issuer, in place of GitHub Actions'. */
  ci?: { claims: ForgeClaims }
  /** The strength the platform asks of a sign-in before a change of who can do what, and the one its provider signs everyone in at. */
  strength?: { asked: string, given: string }
}

const execute = promisify(execFile)

const compose = (database: string, role: string) => ['compose', '-f', `${root}compose.test.yaml`, 'exec', '-T', 'postgres', 'psql', '-U', role, '-d', database, '-v', 'ON_ERROR_STOP=1', '-c']

// The suite's database is the container's, as the owner `quorum_platform`, who may create one.
function sql(statement: string, database = 'postgres', role = 'quorum_platform') {
  execFileSync('docker', [...compose(database, role), statement], { cwd: root, stdio: 'pipe' })
}

// A text as a SQL literal: its quotes doubled.
const quoted = (text: string) => `'${text.replaceAll('\'', '\'\'')}'`

/**
 * Marks a run of the shared server's database as refused when it was read, with the problem's code and title.
 * No upload makes one: a run is refused when the platform reads, after an update, a result it had stored unread,
 * and the platform that reads it is not one the suite starts. The image's superuser makes it, since forced row-level
 * security binds the owner to an organization a statement cannot name.
 */
export function refuseRun(project: string, run: number, refusal: { code: string, title: string }) {
  sql(`update runs set status = 'refused', refusal = ${quoted(JSON.stringify(refusal))}::jsonb where number = ${Number(run)} and project_id = (select id from projects where slug = ${quoted(project)})`, sharedDatabase, 'postgres')
}

/**
 * Makes a run of the shared server's database a CI job's, with the claims its forge's token made of the job: the provenance
 * `ci`, no uploader, and the claims as the platform keeps them, as a submission with a submit token writes them. A forge the
 * platform trusts makes such a run through the exchange, and `ci.spec.ts` does; this one is for the views and the checks that
 * need the claims of GitHub's own host, which no forge of the suite has (its address carries a port, and a run's links are built
 * for a host that names a machine alone). The image's superuser makes it, as `refuseRun` does.
 */
export function markRunAsCI(project: string, run: number, claims: Record<string, unknown>) {
  sql(`update runs set provenance = 'ci', uploaded_by = null, claims = ${quoted(JSON.stringify(claims))}::jsonb where number = ${Number(run)} and project_id = (select id from projects where slug = ${quoted(project)})`, sharedDatabase, 'postgres')
}

/**
 * Makes a finding of the shared server's database one a rule resolved, with the facts the rule keeps: the decision of the lifecycle, of
 * the kind rule, with its evidence, as a read of a run of CI on the default branch writes it. A platform that trusts a forge makes such a
 * decision through the exchange, and `rules.spec.ts` has one do; this one is for the views, whose shared server trusts only GitHub's own
 * issuer, which no job of the suite holds a token of. The image's superuser makes it, as `refuseRun` does.
 */
export function markResolvedByRule(project: string, finding: number, evidence: { after: number, branch: string, absences: Array<{ run: number, file: string }> }) {
  sql(`insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id, evidence) select f.org_id, f.id, 'lifecycle', 'resolved', 'rule', gen_random_uuid(), ${quoted(JSON.stringify(evidence))}::jsonb from findings f where f.number = ${Number(finding)} and f.project_id = (select id from projects where slug = ${quoted(project)})`, sharedDatabase, 'postgres')
}

/**
 * Moves the first sighting of every finding of a project of the shared server's database back by so many days, as though the
 * platform had shown them that long. No upload makes one: a finding is first seen when its run is received. The image's
 * superuser makes it, as `refuseRun` does.
 */
export function ageFindings(project: string, days: number) {
  sql(`update findings set first_seen_at = first_seen_at - make_interval(days => ${Number(days)}) where project_id = (select id from projects where slug = ${quoted(project)})`, sharedDatabase, 'postgres')
}

/**
 * Drops a database once a killed platform's sessions have ended: they are the app role's, which the owner
 * may not end, and the server ends each a moment after its process died. The last error is thrown after
 * the bound.
 */
async function dropDatabase(name: string, within = 10_000) {
  const deadline = Date.now() + within
  for (;;) {
    try {
      sql(`drop database if exists "${name}" with (force)`)
      return
    } catch (error) {
      if (Date.now() > deadline) {
        throw error
      }
      await new Promise(resolve => setTimeout(resolve, 100))
    }
  }
}

function waitForPort(port: number, child: ChildProcess, what: string, log: () => string): Promise<void> {
  const deadline = Date.now() + 60_000
  return new Promise((resolve, reject) => {
    const attempt = () => {
      if (child.exitCode !== null) {
        reject(new Error(`${what} stopped before it served: ${log()}`))
        return
      }
      const socket = connect(port, '127.0.0.1')
      socket.once('connect', () => {
        socket.destroy()
        resolve()
      })
      socket.once('error', () => {
        socket.destroy()
        if (Date.now() > deadline) {
          reject(new Error(`${what} did not serve on ${port} in a minute: ${log()}`))
        } else {
          setTimeout(attempt, 100)
        }
      })
    }
    attempt()
  })
}

async function waitForReady(internal: number, child: ChildProcess, log: () => string) {
  const deadline = Date.now() + 60_000
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`the platform stopped before it served: ${log()}`)
    }
    try {
      if ((await fetch(`http://127.0.0.1:${internal}/readyz`)).ok) {
        return
      }
    } catch {
      // Not listening yet.
    }
    await new Promise(resolve => setTimeout(resolve, 100))
  }
  throw new Error(`the platform was not ready in a minute: ${log()}`)
}

// A process killed by a signal has no exit code, only the signal: either says it is gone. The wait is
// bounded, so that a process that outlives its kill fails the spec's teardown rather than hanging it.
function exited(child: ChildProcess, within = 10_000): Promise<void> {
  return new Promise((resolve, reject) => {
    if (child.exitCode !== null || child.signalCode !== null) {
      resolve()
      return
    }
    const timer = setTimeout(() => reject(new Error(`a process of the stack did not exit within ${within / 1000} s of its kill`)), within)
    child.once('exit', () => {
      clearTimeout(timer)
      resolve()
    })
  })
}

function portOf(server: Server): number {
  const address = server.address()
  if (address === null || typeof address === 'string') {
    throw new Error('a server that listens on a port has no address of one')
  }
  return address.port
}

/**
 * Four ports the operating system has free, for the app, its internal listener, the provider and a CI forge: each is asked
 * for with port 0 and held until all four are known, so that they differ. A platform that took a fixed port could find
 * the last one's process still holding it, killed or not.
 */
async function freePorts(): Promise<Ports & { forge: number }> {
  const listening = () => new Promise<Server>((resolve, reject) => {
    const server = createServer()
    server.once('error', reject)
    server.listen(0, '127.0.0.1', () => resolve(server))
  })
  const held = await Promise.all([listening(), listening(), listening(), listening()])
  const ports = { app: portOf(held[0]), internal: portOf(held[1]), provider: portOf(held[2]), forge: portOf(held[3]) }
  await Promise.all(held.map(server => new Promise(resolve => server.close(resolve))))
  return ports
}

/**
 * Starts a CI forge: the test provider with a request token and the claims of its tokens, which it answers a job with. The
 * token is made here, for this forge alone, and is held by the closure that runs the runner with it: it is written to a file
 * only for the forge to read, in a directory the caller removes when the stack stops.
 */
async function startForge(claims: ForgeClaims, ports: Ports & { forge: number }, children: ChildProcess[], keep: (dir: string) => void): Promise<Forge> {
  const dir = mkdtempSync(`${root}.tools/e2e-forge-`)
  keep(dir)
  const requestToken = randomBytes(24).toString('base64url')
  const files = { requestToken: `${dir}/request-token`, claims: `${dir}/claims.json` }
  writeFileSync(files.requestToken, requestToken, { mode: 0o600 })
  writeFileSync(files.claims, JSON.stringify(claims), { mode: 0o600 })
  const forge = spawn(binaries.provider, forgeArguments(ports, files), { stdio: ['ignore', 'ignore', 'pipe'] })
  children.push(forge)
  let said = ''
  forge.stderr.on('data', (chunk: Buffer) => (said += chunk.toString()))
  await waitForPort(ports.forge, forge, 'the CI forge', () => said)
  const issuer = forgeIssuer(ports.forge)
  return {
    issuer,
    async submit(project, file) {
      // What a GitHub Actions job is given when its permissions hold id-token: write, and nothing else of this machine's environment.
      const env = { PATH: process.env.PATH ?? '', ACTIONS_ID_TOKEN_REQUEST_URL: `${issuer}/actions/token`, ACTIONS_ID_TOKEN_REQUEST_TOKEN: requestToken }
      const args = ['submit', '--url', appURL({ ports, mode: 'local' }), '--project', project, file]
      try {
        const { stdout, stderr } = await execute(binaries.runner, args, { env, timeout: 60_000 })
        return { code: 0, stdout, stderr }
      } catch (error) {
        const failed = error as { code?: number, stdout?: string, stderr?: string }
        return { code: typeof failed.code === 'number' ? failed.code : 1, stdout: failed.stdout ?? '', stderr: failed.stderr ?? '' }
      }
    },
  }
}

/**
 * The command and its arguments that give a program a pseudo-terminal, which `quorum-runner` asks for before it signs a person
 * in: `script`, whose syntax is util-linux's on Linux and BSD's on macOS. Output and input of both ends are the terminal's.
 */
function atATerminal(command: string, args: string[]): { file: string, args: string[] } {
  if (process.platform === 'darwin') {
    return { file: 'script', args: ['-q', '/dev/null', command, ...args] }
  }
  return { file: 'script', args: ['-qefc', [command, ...args].map(shellWord).join(' '), '/dev/null'] }
}

/**
 * Starts `quorum-runner submit` at a terminal, in the environment of a person's shell and not of a job: `CI` is not in it, as
 * GitHub's runners set it and the runner refuses a sign-in there, and neither is any CI token. The pseudo-terminal's stdin is the
 * null device, which BSD's `script` needs (it refuses a socket) and util-linux's takes.
 */
function startTerminal(origin: string, project: string, file: string, children: ChildProcess[]): Terminal {
  const { file: script, args } = atATerminal(binaries.runner, ['submit', '--url', origin, '--project', project, file])
  const child = spawn(script, args, { env: { PATH: process.env.PATH ?? '' }, stdio: ['ignore', 'pipe', 'pipe'] })
  // The stack's stop ends it too, so that a spec that failed with the runner still waiting leaves no process behind.
  children.push(child)
  let screen = ''
  child.stdout.on('data', (chunk: Buffer) => (screen += chunk.toString()))
  child.stderr.on('data', (chunk: Buffer) => (screen += chunk.toString()))
  const exit = new Promise<number>((resolve) => {
    child.once('exit', (code, signal) => resolve(code ?? (signal === null ? 1 : 128)))
  })
  return {
    screen: () => screen,
    async code() {
      const deadline = Date.now() + 30_000
      while (Date.now() < deadline) {
        // The platform's twenty consonants, BCDFGHJKLMNPQRSTVWXZ, in two groups of four.
        const found = /enter ([B-DF-HJ-NP-TV-XZ]{4}-[B-DF-HJ-NP-TV-XZ]{4})/.exec(screen)
        if (found) {
          return found[1]!
        }
        if (child.exitCode !== null) {
          break
        }
        await new Promise(resolve => setTimeout(resolve, 50))
      }
      throw new Error(`the runner showed no code: ${screen}`)
    },
    exit: () => exit,
    kill: () => {
      child.kill('SIGKILL')
    },
  }
}

/** Starts a platform of its own, in the mode and with the first admin the options say. */
export async function startStack(options: StackOptions): Promise<Stack> {
  // A runner trusts the platform's certificate as any client does, and the suite's authority is no root of this machine: a job
  // submits to a platform that serves http at the loopback, which is the local mode's.
  if (options.ci !== undefined && options.mode !== 'local') {
    throw new Error('a CI forge submits to a platform of the local mode, which serves http: the runner trusts no throwaway authority')
  }
  const ports = await freePorts()
  const database = `quorum_platform_e2e_${randomBytes(4).toString('hex')}`
  sql(`create database "${database}"`)
  const settings = { ports, mode: options.mode, database, bootstrapAdmin: options.bootstrapAdmin, ciIssuers: options.ci === undefined ? undefined : [forgeIssuer(ports.forge)], stepUpACR: options.strength?.asked }
  // The pages of the spec may ask its platform, and reach its provider by the sign-in's redirects, while it runs.
  const own = { app: new URL(appURL(settings)).origin, provider: new URL(providerURL(ports.provider)).origin }
  origins.apps.add(own.app)
  if (options.mode === 'oidc') {
    origins.providers.add(own.provider)
  }
  const children: ChildProcess[] = []
  // What a forge reads at its start: its request token and its claims, in a directory of its own, for their owner alone.
  let forgeFiles: string | undefined
  // Killed, not drained: its database is dropped straight after, and the Go tests hold the graceful stop.
  const stop = async () => {
    origins.apps.delete(own.app)
    origins.providers.delete(own.provider)
    for (const child of children) {
      child.kill('SIGKILL')
    }
    try {
      await Promise.all(children.map(child => exited(child)))
    } finally {
      if (forgeFiles !== undefined) {
        rmSync(forgeFiles, { recursive: true, force: true })
      }
      await dropDatabase(database)
    }
  }

  try {
    // Migrated as the owner, as a deployment's init container does.
    execFileSync(binaries.platform, ['migrate'], {
      env: {
        PATH: process.env.PATH ?? '',
        QUORUM_PLATFORM_DATABASE_URL: databaseURL('quorum_platform', database),
        QUORUM_PLATFORM_DATABASE_PASSWORD_FILE: databasePasswordFile,
      },
      stdio: 'pipe',
    })

    if (options.mode === 'oidc') {
      const provider = spawn(binaries.provider, providerArguments(ports, options.strength?.given), { stdio: ['ignore', 'ignore', 'pipe'] })
      children.push(provider)
      let said = ''
      provider.stderr.on('data', (chunk: Buffer) => (said += chunk.toString()))
      await waitForPort(ports.provider, provider, 'the test provider', () => said)
    }

    let forge: Forge | undefined
    if (options.ci !== undefined) {
      forge = await startForge(options.ci.claims, ports, children, (dir) => {
        forgeFiles = dir
      })
    }

    let printed = ''
    const startPlatform = async () => {
      const platform = spawn(binaries.platform, ['serve'], { env: { PATH: process.env.PATH ?? '', ...environment(settings) }, stdio: ['ignore', 'ignore', 'pipe'] })
      children.push(platform)
      printed = ''
      platform.stderr.on('data', (chunk: Buffer) => (printed += chunk.toString()))
      await waitForReady(ports.internal, platform, () => printed)
      return platform
    }
    let platform = await startPlatform()

    return {
      appURL: appURL(settings),
      ports,
      forge,
      terminal: (project, file) => startTerminal(appURL(settings), project, file, children),
      async code() {
        const deadline = Date.now() + 10_000
        while (Date.now() < deadline) {
          const newest = [...printed.matchAll(/with the code ([0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4})/g)].at(-1)
          if (newest) {
            return newest[1]!
          }
          await new Promise(resolve => setTimeout(resolve, 50))
        }
        throw new Error(`the platform printed no code: ${printed}`)
      },
      // The image's superuser ages them, as `refuseRun` says why.
      ageSignIns: minutes => sql(`update sessions set auth_at = now() - make_interval(mins => ${Number(minutes)})`, database, 'postgres'),
      async restart() {
        platform.kill('SIGKILL')
        await exited(platform)
        platform = await startPlatform()
      },
      stop,
    }
  } catch (error) {
    await stop()
    throw error
  }
}
