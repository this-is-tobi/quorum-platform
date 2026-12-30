import type { components } from '~/types/api'
import { commitURL, pullRequestURL, repositoryURL, runURL } from '~/lib/forge'
import { listed } from './values'

type CIClaims = components['schemas']['CIClaims']

/** The settings card's title. Its anchor is the shell's words, since the dashboard links to it. */
export const ciTitle = 'Results from CI'

/** What the card says first: what a CI job does here and what the platform checks. */
export const ciLead = 'A CI job sends each result here with quorum-runner, with no upload. The platform checks the job\'s token against a trust binding: the repository, the workflow and the events it accepts.'

/** What the card says while the platform trusts no CI issuer, which an operator sets. */
export const ciOff = 'This platform trusts no CI issuer, so results arrive by upload, or from a terminal with a person\'s sign-in. An operator sets QUORUM_PLATFORM_CI_ISSUERS.'

/** What a project with no binding says, and the button that opens the form that adds one. */
export const noBinding = 'No trust binding yet.'
export const addBinding = 'Add a trust binding'

/**
 * What a name that no request can be sent for says: the platform's own title for `trust-binding.name-invalid`. A name is the last
 * part of a route, so one that is empty, holds a `/`, a `?`, a `#`, a space or anything the help does not allow would break the
 * route, and is told here and never sent. Anything else is the platform's to judge (an upper case letter is refused in these words).
 */
export const nameInvalid = 'The name is 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit.'

export function hasNameShape(name: string): boolean {
  return /^[A-Z0-9-]{1,40}$/i.test(name)
}

/** What a role that cannot read the trust of a project is told it cannot do (the sentence is `deniedWords`'). */
export const manageAction = 'manage CI\'s trust'

/** A binding's buttons, which name it, so that the same word on two bindings is two names (each begins with the word, WCAG 2.5.3). */
export function editBinding(name: string): string {
  return `Edit ${name}`
}

export function removeBinding(name: string): string {
  return `Remove ${name}`
}

/** The title of the dialog that edits a binding. */
export function editName(name: string): string {
  return `Edit the trust binding ${name}`
}

/** What a binding says while it cannot match a token: no issuer is trusted, or its own is not any more. */
export const inactiveNoIssuer = 'Inactive: this platform trusts no CI issuer.'
export const inactiveIssuer = 'Inactive: its issuer is not trusted here any more.'

/** The name of the list a screen reader reads a binding as: what a token must claim, then the project it sends to. */
export function bindingList(name: string): string {
  return `Trust binding ${name}`
}

/** The two ids a token is matched on, whole: an id is a name, and a name is not grouped. */
export function repositoryIdWords(id: number): string {
  return `repository id ${id}`
}

export function ownerIdWords(id: number): string {
  return `owner id ${id}`
}

/** The events a token's job may have run on, in the order the platform keeps them. */
export function onEvents(events: readonly string[]): string {
  return `on ${listed(events)}`
}

/** What the card says of the project's CI submissions while none arrived. */
export const waitingFirst = 'Waiting for a first submission'

/** The run that the last submission made, which the card draws as a link. */
export function submissionRun(run: number): string {
  return `run #${run}`
}

/**
 * The last submission's line in the parts the card draws (a link for the run, a time after it): the one definition of the
 * line, which `lastSubmission` joins, so that the card and the plain words cannot drift.
 */
export function lastSubmissionParts(run: number): { before: string, run: string, between: string } {
  return { before: 'Last submission: ', run: submissionRun(run), between: ', ' }
}

/** What the third box of a project's one binding says of its last submission, in the parts it draws. */
export function lastSentParts(run: number): { before: string, run: string, between: string } {
  return { before: 'last sent ', run: submissionRun(run), between: ', ' }
}

/** The last submission's line as plain text; `time` is the words of its time. */
export function lastSubmission(run: number, time: string): string {
  const { before, run: link, between } = lastSubmissionParts(run)
  return `${before}${link}${between}${time}`
}

/** The card's heading of the job to copy, and the sentences before it: where the runner must reach, and what a self-hosted runner carries. */
export const stepTitle = 'The job to copy'

export function stepLead(submitURL: string): string {
  return `Add this job to the workflow, after the job that saves quorum's result as an artifact. The runner must reach ${submitURL}. A self-hosted runner runs a fork's pull request too: use one that takes a single job and is removed, or require approval of outside contributors' runs.`
}

/** The name of the YAML's block, which a keyboard reaches by Tab, and of the button that copies it. */
export const stepLabel = 'The job, as YAML'
export const copyStep = 'Copy the job'

/** What the job's copy button copies, as the words of a copy that did not work name it. */
export const theJob = 'the job'

/* eslint-disable no-template-curly-in-string -- these are GitHub Actions' expressions, which are meant to stay as written */
/**
 * The job a workflow adds to submit a result, with the platform's address and the project's slug in its last line.
 * Plain strings and no template: the expressions of GitHub Actions open with the characters a template reads as its own.
 */
export function stepYaml(submitURL: string, slug: string): string {
  return [
    '  submit:',
    '    needs: review',
    '    if: ${{ !cancelled() && needs.review.result != \'skipped\' }}',
    '    runs-on: self-hosted',
    '    permissions:',
    '      id-token: write',
    '    steps:',
    '    - name: Download the result the review job saved, by its artifact id',
    '      if: ${{ needs.review.outputs.result-id != \'\' }}',
    '      uses: actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333 # v8.0.2',
    '      with:',
    '        artifact-ids: ${{ needs.review.outputs.result-id }}',
    '        path: ${{ runner.temp }}',
    '        digest-mismatch: error',
    `    - run: quorum-runner submit --url ${submitURL} --project ${slug} "$RUNNER_TEMP/quorum-result.json"`,
  ].join('\n')
}
/* eslint-enable no-template-curly-in-string */

// What the platform accepts as a repository (`trust-binding.repository-invalid`): an owner and a name, each of letters,
// digits, dots, underscores and hyphens.
const repositoryShape = /^[\w.-]{1,100}\/[\w.-]{1,100}$/

const repositoryPlaceholder = '<owner>/<name>'

/**
 * The command that prints a repository's id and its owner's, which the form shows and copies. What is typed in the field
 * is put in it only when it has the shape of a repository: a command is pasted into a shell, and a text that is no
 * repository must never reach one.
 */
export function idsCommand(repository: string): string {
  return `gh api repos/${repositoryShape.test(repository) ? repository : repositoryPlaceholder} --jq '.id, .owner.id'`
}

/** The name of the button that copies the command. */
export const copyCommand = 'Copy the command'

/** What the command's copy button copies, as the words of a copy that did not work name it. */
export const theCommand = 'the command'

/** The words of the form that adds a binding or edits one. */
export const bindingForm = {
  addTitle: addBinding,
  editTitle: editName,
  name: 'Name',
  nameHelp: 'Lowercase letters, digits and hyphens, as this list shows it.',
  forge: 'Forge',
  repository: 'Repository',
  repositoryHelp: 'owner/name, as on github.com',
  repositoryId: 'Repository id',
  ownerId: 'Owner id',
  idsHelp: 'Numbers that never change, even when the repository is renamed or moved. Read them with:',
  workflow: 'Workflow file',
  workflowHelp: 'The workflow that submits, such as .github/workflows/quorum.yml. A workflow of another repository is refused.',
  events: 'Events',
  eventsHelp: 'pull_request_target never submits: it runs with the base repository\'s rights on a fork\'s code.',
  save: 'Save the trust binding',
  cancel: 'Cancel',
} as const

/** What the form starts with: the name's first free choice is `firstFreeName`'s, and the events a push or a pull request makes. */
export const defaultWorkflow = '.github/workflows/quorum.yml'
export const bindingEvents = ['push', 'pull_request', 'workflow_dispatch', 'schedule'] as const
export const defaultEvents: readonly string[] = ['push', 'pull_request']

/** The first of `ci`, `ci-2`, `ci-3` and so on that the project does not hold, so that adding a binding never offers a taken name. */
export function firstFreeName(taken: readonly string[]): string {
  let name = 'ci'
  for (let next = 2; taken.includes(name); next += 1) {
    name = `ci-${next}`
  }
  return name
}

// An issuer's host (its port too, when it has one), or the issuer as it is written when it is no address.
function issuerHost(issuer: string): string {
  try {
    return new URL(issuer).host
  } catch {
    return issuer
  }
}

/** A forge in the select and in the text that stands for it: the issuer's host (its port too, when it has one). */
export function forgeOption(issuer: string): string {
  return `GitHub Actions, ${issuerHost(issuer)}`
}

/**
 * What the form says under Forge when the binding's issuer is not trusted any more: a save moves it to the issuer the form
 * holds, whose repository and owner ids are another's numbers, so the binding is likely to match nothing.
 */
export function issuerMoves(was: string, now: string): string {
  return `Its issuer, ${issuerHost(was)}, is not trusted here any more: saving moves it to ${issuerHost(now)}, whose ids differ.`
}

/** What a save adds when it brings the job to copy into the page for the first time. */
const jobIsBelow = 'The job to copy is below.'

/** What a screen reader is told once a binding is saved or removed, since the focus moves and nothing else says it. */
export function savedBinding(name: string, jobBelow = false): string {
  return `Saved the trust binding ${name}.${jobBelow ? ` ${jobIsBelow}` : ''}`
}

export function removedBinding(name: string): string {
  return `Removed the trust binding ${name}.`
}

/** The dialog that asks before a binding is removed. */
export function removeTitle(name: string): string {
  return `Remove the trust binding ${name}?`
}

export function removeBody(project: string): string {
  return `Jobs it accepted can no longer submit to ${project}, and the submit tokens it gave stop working now.`
}

export const removeDialog = { confirm: 'Remove', cancel: 'Cancel' } as const

/** A piece of one of a CI run's lines: plain words, or words that are a link to the forge when the claims make one. */
export interface Part { text: string, href?: string }

/** What a run page says of a CI run's claims: the platform checks who submitted, and the result is the job's word. */
export const provenanceNote = 'What CI says it ran: the platform checked which job submitted, not what it ran.'

// A ref's own name: the branch or the tag a person knows it by, and any other ref as the claims wrote it.
function refName(ref: string): string {
  return ref.replace(/^refs\/(?:heads|tags)\//, '')
}

/**
 * What started a CI job, in a few words: `push to <branch>`, `push of tag <tag>`, `pull request <n>`, `schedule on <branch>`
 * and `run by hand on <branch>`. An event the platform has no words for is written as the claims name it.
 */
export function eventWords(c: Pick<CIClaims, 'event' | 'ref' | 'pullRequest'>): string {
  const on = (words: string, preposition: string) => c.ref === '' ? words : `${words} ${preposition} ${refName(c.ref)}`
  switch (c.event) {
    case 'push':
      return c.ref.startsWith('refs/tags/') ? `push of tag ${refName(c.ref)}` : on('push', 'to')
    case 'pull_request':
      return c.pullRequest === undefined || c.pullRequest === 0 ? 'pull request' : `pull request ${c.pullRequest}`
    case 'schedule':
      return on('schedule', 'on')
    case 'workflow_dispatch':
      return on('run by hand', 'on')
    default:
      return c.event
  }
}

// A workflow is named by its file, whichever directory the claims put it in.
const fileNameOf = (workflow: string) => workflow.slice(workflow.lastIndexOf('/') + 1)

// Pieces whose neighbours are plain words read as one piece of words, so that a line is its links and what is between them.
function merged(parts: Part[]): Part[] {
  return parts.reduce<Part[]>((line, part) => {
    const last = line.at(-1)
    if (last !== undefined && last.href === undefined && part.href === undefined) {
      line[line.length - 1] = { text: last.text + part.text }
    } else {
      line.push(part)
    }
    return line
  }, [])
}

// The pieces of a line that say something, with what separates them: a claim that is empty leaves no separator behind.
function joined(between: string, parts: Part[]): Part[] {
  return merged(parts.filter(part => part.text !== '').flatMap((part, index) => index === 0 ? [part] : [{ text: between }, part]))
}

/**
 * The lines a CI run says of itself, as the pieces the page draws: `<repository>, <workflow file>`, `<event>, commit <first 7>` and
 * `run <id> attempt <n> on <host>`. The repository, the pull request of a pull request's event, the commit and the run are links to
 * the forge, each only where the claims make an address (`forge.ts`), and every piece is the text a CI wrote, which the page draws
 * through `ShownText`. A claim that is no host makes no link of the rest, and what a claim does not say is not drawn.
 */
export function provenanceLines(c: CIClaims): Part[][] {
  const link = (text: string, href: string | undefined): Part => href === undefined ? { text } : { text, href }
  return [
    joined(', ', [link(c.repository, repositoryURL(c)), { text: fileNameOf(c.workflow) }]),
    joined(', ', [
      link(eventWords(c), c.event === 'pull_request' ? pullRequestURL(c) : undefined),
      link(c.commit === '' ? '' : `commit ${c.commit.slice(0, 7)}`, commitURL(c, c.commit)),
    ]),
    joined(' ', [link(`run ${c.runId} attempt ${c.runAttempt}`, runURL(c)), { text: c.host === '' ? '' : `on ${c.host}` }]),
  ].filter(line => line.length > 0)
}

/** What the runs' list says of a CI run: `CI · <event>`. */
export function provenanceShort(c: CIClaims): string {
  return `CI · ${eventWords(c)}`
}
