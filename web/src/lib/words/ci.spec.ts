import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import {
  addBinding,
  bindingEvents,
  bindingForm,
  bindingLine,
  ciAnchor,
  ciLead,
  ciOff,
  ciTitle,
  defaultEvents,
  defaultWorkflow,
  editName,
  firstFreeName,
  forgeOption,
  hasNameShape,
  idsCommand,
  inactiveIssuer,
  inactiveNoIssuer,
  issuerMoves,
  lastSubmission,
  lastSubmissionParts,
  manageAction,
  nameInvalid,
  noBinding,
  removeBody,
  removedBinding,
  removeDialog,
  removeName,
  removeTitle,
  savedBinding,
  stepLead,
  stepTitle,
  stepYaml,
  submissionRun,
  waitingFirst,
} from './ci'

type Binding = components['schemas']['Binding']

const binding: Binding = {
  name: 'ci',
  issuer: 'https://token.actions.githubusercontent.com',
  repository: 'example/project',
  repositoryId: 74,
  ownerId: 65,
  workflow: '.github/workflows/quorum.yml',
  events: ['push', 'pull_request'],
  createdAt: '2026-12-10T09:00:00Z',
  updatedAt: '2026-12-10T09:00:00Z',
}

describe('the card\'s words', () => {
  it('titles the card, anchors it, and says what a CI job does and what the platform checks', () => {
    expect(ciTitle).toBe('Results from CI')
    expect(ciAnchor).toBe('results-from-ci')
    expect(ciLead).toBe('A CI job sends each result here with quorum-runner, with no upload. The platform checks the job\'s token against a trust binding: the repository, the workflow and the events it accepts.')
  })

  it('says that no issuer is trusted, who sets one, and that results arrive by upload alone', () => {
    expect(ciOff).toBe('This platform trusts no CI issuer, so results arrive by upload alone. An operator sets QUORUM_PLATFORM_CI_ISSUERS.')
  })

  it('says a project holds no binding, and the button that adds one', () => {
    expect(noBinding).toBe('No trust binding yet.')
    expect(addBinding).toBe('Add a trust binding')
  })

  it('names what a role that cannot read the trust cannot do', () => {
    expect(manageAction).toBe('manage CI\'s trust')
  })

  it('names the row\'s buttons by the binding they act on, each name beginning with the visible word', () => {
    expect(editName('ci')).toBe('Edit the trust binding ci')
    expect(removeName('ci')).toBe('Remove the trust binding ci')
  })

  it('says why a binding cannot match a token', () => {
    expect(inactiveNoIssuer).toBe('Inactive: this platform trusts no CI issuer.')
    expect(inactiveIssuer).toBe('Inactive: its issuer is not trusted here any more.')
  })
})

describe('bindingLine', () => {
  it('says the name, the repository, both ids, the workflow and the events, joined by a middle dot and a comma', () => {
    expect(bindingLine(binding)).toBe('ci: example/project (repository id 74, owner id 65) · .github/workflows/quorum.yml · push, pull_request')
  })

  it('joins the events in the order of the binding, whatever it is', () => {
    expect(bindingLine({ ...binding, events: ['schedule', 'push', 'workflow_dispatch'] })).toContain(' · schedule, push, workflow_dispatch')
  })

  it('writes an id whole, with no group separator', () => {
    expect(bindingLine({ ...binding, repositoryId: 1234567890, ownerId: 98765 })).toContain('(repository id 1234567890, owner id 98765)')
  })
})

describe('the status', () => {
  it('waits for a first submission, and says the last one with its run and its time', () => {
    expect(waitingFirst).toBe('Waiting for a first submission')
    expect(submissionRun(17)).toBe('run #17')
    expect(lastSubmission(17, '2h ago')).toBe('Last submission: run #17, 2h ago')
  })

  it('says the last submission from the parts the card draws, so that the two cannot drift', () => {
    expect(lastSubmissionParts(17)).toEqual({ before: 'Last submission: ', run: 'run #17', between: ', ' })
    const { before, run, between } = lastSubmissionParts(3)
    expect(lastSubmission(3, '1m ago')).toBe(`${before}${run}${between}1m ago`)
  })
})

describe('stepYaml', () => {
  it('is the job to copy, with the platform\'s address and the project\'s slug in its last line', () => {
    /* eslint-disable no-template-curly-in-string -- GitHub Actions' expressions, as the job holds them */
    expect(stepYaml('https://platform.example.com', 'example-project')).toBe([
      '  submit:',
      '    needs: review',
      '    if: ${{ !cancelled() && needs.review.result != \'skipped\' }}',
      '    runs-on: self-hosted',
      '    permissions:',
      '      actions: read',
      '      id-token: write',
      '    steps:',
      '    - uses: actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333 # v8.0.2',
      '      if: ${{ needs.review.outputs.result-id != \'\' }}',
      '      with:',
      '        artifact-ids: ${{ needs.review.outputs.result-id }}',
      '        path: ${{ runner.temp }}',
      '    - run: quorum-runner submit --url https://platform.example.com --project example-project "$RUNNER_TEMP/quorum-result.json"',
    ].join('\n'))
    /* eslint-enable no-template-curly-in-string */
  })

  it('names where the job goes, and which address the runner must reach', () => {
    expect(stepTitle).toBe('The job to copy')
    expect(stepLead('https://platform.example.com')).toBe('Add this job to the workflow, after the job that saves quorum\'s result as an artifact. The runner must reach https://platform.example.com.')
  })
})

describe('idsCommand', () => {
  it('is the command that prints the repository\'s id and its owner\'s', () => {
    expect(idsCommand('example/project')).toBe('gh api repos/example/project --jq \'.id, .owner.id\'')
  })

  it('keeps a placeholder for a repository that is not typed, or not one, so that no text of a field reaches a shell', () => {
    for (const typed of ['', 'example', 'example/', '/project', 'example/project; rm -rf ~', 'a b/c', '$(id)/x', 'example/project/extra']) {
      expect(idsCommand(typed), typed).toBe('gh api repos/<owner>/<name> --jq \'.id, .owner.id\'')
    }
  })
})

describe('issuerMoves', () => {
  it('says the issuer a save leaves and the one it moves the binding to, by their hosts', () => {
    expect(issuerMoves('https://gone.example.com', 'https://token.actions.githubusercontent.com')).toBe('Its issuer, gone.example.com, is not trusted here any more: saving moves it to token.actions.githubusercontent.com, whose ids differ.')
    expect(issuerMoves('http://127.0.0.1:5556', 'https://ci.example.com/oidc')).toBe('Its issuer, 127.0.0.1:5556, is not trusted here any more: saving moves it to ci.example.com, whose ids differ.')
  })

  it('says an issuer that is no address as it is written', () => {
    expect(issuerMoves('not a url', 'https://ci.example.com')).toBe('Its issuer, not a url, is not trusted here any more: saving moves it to ci.example.com, whose ids differ.')
  })
})

describe('the form\'s words', () => {
  it('has the labels and helps of each field', () => {
    expect(bindingForm).toEqual({
      addTitle: 'Add a trust binding',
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
    })
  })

  it('starts on a workflow and on the two events a result usually comes from, of the four a binding may list', () => {
    expect(defaultWorkflow).toBe('.github/workflows/quorum.yml')
    expect(defaultEvents).toEqual(['push', 'pull_request'])
    expect(bindingEvents).toEqual(['push', 'pull_request', 'workflow_dispatch', 'schedule'])
  })

  it('names the forge by its issuer\'s host, with the port the issuer names', () => {
    expect(forgeOption('https://token.actions.githubusercontent.com')).toBe('GitHub Actions, token.actions.githubusercontent.com')
    expect(forgeOption('http://127.0.0.1:18090')).toBe('GitHub Actions, 127.0.0.1:18090')
    expect(forgeOption('not an address')).toBe('GitHub Actions, not an address')
  })
})

describe('firstFreeName', () => {
  it('is ci while the project holds none of that name, then ci-2, ci-3 and so on', () => {
    expect(firstFreeName([])).toBe('ci')
    expect(firstFreeName(['other'])).toBe('ci')
    expect(firstFreeName(['ci'])).toBe('ci-2')
    expect(firstFreeName(['ci', 'ci-2', 'ci-4'])).toBe('ci-3')
  })
})

describe('what a screen reader is told', () => {
  it('says a binding saved, and a binding removed, by its name', () => {
    expect(savedBinding('ci')).toBe('Saved the trust binding ci.')
    expect(removedBinding('ci')).toBe('Removed the trust binding ci.')
  })

  it('says where the job to copy is, once the save brings it', () => {
    expect(savedBinding('ci', true)).toBe('Saved the trust binding ci. The job to copy is below.')
  })
})

describe('a name that no request is sent for', () => {
  it('is the platform\'s own words for a name that is none', () => {
    expect(nameInvalid).toBe('The name is 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit.')
  })

  it.each(['', ' ', 'a b', 'a/b', '/', '..', 'ci?', 'ci#', 'ci%2F', 'ci_x', 'é', 'a'.repeat(41)])('holds %j to be no name a path can carry', (name) => {
    expect(hasNameShape(name)).toBe(false)
  })

  it.each(['ci', 'ci-2', '0', 'CI', '-', 'a'.repeat(40)])('leaves %j to the platform, which says in its own words whether it takes it', (name) => {
    expect(hasNameShape(name)).toBe(true)
  })
})

describe('the remove dialog\'s words', () => {
  it('asks by name, says what ends, and has Remove and Cancel', () => {
    expect(removeTitle('ci')).toBe('Remove the trust binding ci?')
    expect(removeBody('Example')).toBe('Jobs it accepted can no longer submit to Example, and the submit tokens it gave stop working now.')
    expect(removeDialog).toEqual({ confirm: 'Remove', cancel: 'Cancel' })
  })
})
