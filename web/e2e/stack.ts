import type { ChildProcess } from 'node:child_process'
import type { Server } from 'node:net'
import type { Ports } from './server'
import { execFileSync, spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { connect, createServer } from 'node:net'
import { appURL, binaries, databasePasswordFile, databaseURL, environment, origins, providerArguments, providerURL, root, sharedDatabase } from './server'

/**
 * A platform a spec starts for itself, over a database no one has used yet: the first-run
 * page, the person with no role and the console's code each need a platform in a state the
 * shared server has left behind after its first spec. It is stopped, and its database
 * dropped, when the spec is done.
 */
export interface Stack {
  appURL: string
  /** The ports the operating system gave this platform, its internal one and its provider's. */
  ports: Ports
  /** The one-time code the platform printed on its console, in the local mode. */
  code: () => Promise<string>
  stop: () => Promise<void>
}

/** What a spec asks of the platform it starts. */
export interface StackOptions {
  mode: 'oidc' | 'local'
  bootstrapAdmin?: string
}

const compose = (database: string, role: string) => ['compose', '-f', `${root}compose.test.yaml`, 'exec', '-T', 'postgres', 'psql', '-U', role, '-d', database, '-v', 'ON_ERROR_STOP=1', '-c']

// The suite's database is the container's, as the owner `quorum_platform`, who may create one.
function sql(statement: string, database = 'postgres', role = 'quorum_platform') {
  execFileSync('docker', [...compose(database, role), statement], { cwd: root, stdio: 'pipe' })
}

/**
 * Marks a run of the shared server's database as refused when it was read, with the problem's code and title.
 * No upload makes one: a run is refused when the platform reads, after an update, a result it had stored unread,
 * and the platform that reads it is not one the suite starts. The image's superuser makes it, since forced row-level
 * security binds the owner to an organization a statement cannot name.
 */
export function refuseRun(project: string, run: number, refusal: { code: string, title: string }) {
  const quoted = (text: string) => `'${text.replaceAll('\'', '\'\'')}'`
  sql(`update runs set status = 'refused', refusal = ${quoted(JSON.stringify(refusal))}::jsonb where number = ${Number(run)} and project_id = (select id from projects where slug = ${quoted(project)})`, sharedDatabase, 'postgres')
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
 * Three ports the operating system has free, for the app, its internal listener and the provider: each is asked for
 * with port 0 and held until all three are known, so that they differ. A platform that took a fixed port could find
 * the last one's process still holding it, killed or not.
 */
async function freePorts(): Promise<Ports> {
  const listening = () => new Promise<Server>((resolve, reject) => {
    const server = createServer()
    server.once('error', reject)
    server.listen(0, '127.0.0.1', () => resolve(server))
  })
  const held = await Promise.all([listening(), listening(), listening()])
  const ports = { app: portOf(held[0]), internal: portOf(held[1]), provider: portOf(held[2]) }
  await Promise.all(held.map(server => new Promise(resolve => server.close(resolve))))
  return ports
}

/** Starts a platform of its own, in the mode and with the first admin the options say. */
export async function startStack(options: StackOptions): Promise<Stack> {
  const ports = await freePorts()
  const database = `quorum_platform_e2e_${randomBytes(4).toString('hex')}`
  sql(`create database "${database}"`)
  const settings = { ports, mode: options.mode, database, bootstrapAdmin: options.bootstrapAdmin }
  // The pages of the spec may ask its platform, and reach its provider by the sign-in's redirects, while it runs.
  const own = { app: new URL(appURL(settings)).origin, provider: new URL(providerURL(ports.provider)).origin }
  origins.apps.add(own.app)
  if (options.mode === 'oidc') {
    origins.providers.add(own.provider)
  }
  const children: ChildProcess[] = []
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
      const provider = spawn(binaries.provider, providerArguments(ports), { stdio: ['ignore', 'ignore', 'pipe'] })
      children.push(provider)
      let said = ''
      provider.stderr.on('data', (chunk: Buffer) => (said += chunk.toString()))
      await waitForPort(ports.provider, provider, 'the test provider', () => said)
    }

    const platform = spawn(binaries.platform, ['serve'], { env: { PATH: process.env.PATH ?? '', ...environment(settings) }, stdio: ['ignore', 'ignore', 'pipe'] })
    children.push(platform)
    let printed = ''
    platform.stderr.on('data', (chunk: Buffer) => (printed += chunk.toString()))
    await waitForReady(ports.internal, platform, () => printed)

    return {
      appURL: appURL(settings),
      ports,
      async code() {
        const deadline = Date.now() + 10_000
        while (Date.now() < deadline) {
          const found = /with the code ([0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4})/.exec(printed)
          if (found) {
            return found[1]!
          }
          await new Promise(resolve => setTimeout(resolve, 50))
        }
        throw new Error(`the platform printed no code: ${printed}`)
      },
      stop,
    }
  } catch (error) {
    await stop()
    throw error
  }
}
