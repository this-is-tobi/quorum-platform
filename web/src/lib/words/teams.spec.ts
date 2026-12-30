import { describe, expect, it } from 'vitest'
import { deleteTeamDialog, givenOnProject, heldFrom, noSuchTeam, noTeam, personAdded, personRemoved, projectMembers, projectRoleOptions, roleOnProjectOf, settingsPages, teamForm, teamOnProject, teamPeopleHeading, teamProjectsHeading, teamRoleHereOf, teamsLead, teamsLine } from './teams'

const organization = { from: 'organization' as const, role: 'admin' as const }
const payments = { from: 'team' as const, team: { slug: 'payments', name: 'Payments' }, role: 'triager' as const }
const here = { from: 'project' as const, role: 'viewer' as const }

describe('the teams\' words', () => {
  it('counts the teams, grouped when there are thousands', () => {
    expect([teamsLine(0), teamsLine(1), teamsLine(3), teamsLine(1204)]).toEqual(['0 teams', '1 team', '3 teams', '1,204 teams'])
  })

  it('reads the two headings of a team as one sentence', () => {
    expect([teamPeopleHeading(3), teamProjectsHeading(3, 3)]).toEqual(['3 people', 'hold a role on 3 projects'])
    expect([teamPeopleHeading(1), teamProjectsHeading(1, 1)]).toEqual(['1 person', 'holds a role on 1 project'])
    expect([teamPeopleHeading(0), teamProjectsHeading(0, 0)]).toEqual(['Nobody', 'no project yet'])
    expect([teamPeopleHeading(0), teamProjectsHeading(0, 2)]).toEqual(['Nobody', 'holds a role on 2 projects'])
    expect([teamPeopleHeading(3), teamProjectsHeading(3, 0)]).toEqual(['3 people', 'no project yet'])
    expect([teamPeopleHeading(1204), teamProjectsHeading(1204, 1001)]).toEqual(['1,204 people', 'hold a role on 1,001 projects'])
  })

  it('says what a team is for, and what there is before the first', () => {
    expect(teamsLead).toBe('A team gives its people a role on each project you name.')
    expect(noTeam).toBe('No team yet. Make one to give several people a role on a project at once.')
    expect(teamForm.slugHelp).toBe('Lower-case letters, digits, dots, underscores and hyphens. It never changes.')
    expect(noSuchTeam('payments')).toBe('No such team: payments.')
  })

  it('says who is in a team now, and who is not', () => {
    expect(personAdded('Ada', 'Payments')).toBe('Ada is in Payments now.')
    expect(personRemoved('Ada', 'Payments')).toBe('Ada is no longer in Payments.')
  })

  it('says what a team gives on a project now', () => {
    expect(teamOnProject('Payments', 'viewer', 'acme')).toBe('Payments is now viewer on acme.')
    expect(teamOnProject('Payments', 'none', 'acme')).toBe('Payments has no role on acme now.')
  })

  it.each([
    [4, 2, '4 people lose the role it gives them on 2 projects. The roles they hold otherwise stay.'],
    [1, 1, '1 person loses the role it gives them on 1 project. The roles they hold otherwise stay.'],
    [0, 2, 'Nobody is in it, so nobody loses a role.'],
    [4, 0, 'It gives no role on a project, so nobody loses one.'],
  ])('says who loses what when a team of %i on %i projects is deleted', (people, projects, words) => {
    expect(deleteTeamDialog.body(people, projects)).toBe(words)
  })

  it('names the question and its two answers', () => {
    expect(deleteTeamDialog.title('Payments')).toBe('Delete Payments?')
    expect([deleteTeamDialog.confirm, deleteTeamDialog.cancel]).toEqual(['Delete the team', 'Keep it'])
  })
})

describe('the words of a project\'s members', () => {
  it('says where a role comes from, and nothing more for a person who holds one role from one place', () => {
    expect(heldFrom({ role: 'viewer', sources: [here] })).toBe('this project')
    expect(heldFrom({ role: 'triager', sources: [payments] })).toBe('the team Payments')
    expect(heldFrom({ role: 'admin', sources: [organization] })).toBe('the organization')
  })

  it('says a dash for a person with no role', () => {
    expect(heldFrom({ role: 'none', sources: [] })).toBe('—')
  })

  it('says where the role they hold comes from first, then what else they are given', () => {
    const team = { ...organization, from: 'team' as const, team: { slug: 'ops', name: 'Ops' } }
    const viewerFromOrganization = { from: 'organization' as const, role: 'viewer' as const }
    const triagerHere = { from: 'project' as const, role: 'triager' as const }
    expect(heldFrom({ role: 'triager', sources: [viewerFromOrganization, triagerHere] })).toBe('this project, over viewer from the organization')
    expect(heldFrom({ role: 'admin', sources: [here, team] })).toBe('the team Ops, over viewer from this project')
    expect(heldFrom({ role: 'admin', sources: [viewerFromOrganization, here, team, payments] })).toBe('the team Ops, over viewer from the organization, viewer from this project and triager from the team Payments')
  })

  it('names each source of the role they hold, in the order the platform lists them', () => {
    const ops = { from: 'team' as const, team: { slug: 'ops', name: 'Ops' }, role: 'triager' as const }
    expect(heldFrom({ role: 'triager', sources: [payments, ops] })).toBe('the team Payments and the team Ops')
    expect(heldFrom({ role: 'triager', sources: [{ from: 'organization', role: 'triager' }, payments, ops] })).toBe('the organization, the team Payments and the team Ops')
  })

  it('offers no role here in place of no role, which would say nothing is left', () => {
    expect(projectRoleOptions.map(option => option.word)).toEqual(['viewer', 'triager', 'admin', 'no role here'])
    expect(roleOnProjectOf('Ada', 'none')).toBe('Role of Ada here: no role here')
    expect(teamRoleHereOf('Payments', 'triager')).toBe('Role of the team Payments here: triager')
  })

  it('says what a person holds on the project now, and never that a lower role lowered them', () => {
    expect(givenOnProject('Ada', { own: 'triager', role: 'triager' }, 'acme')).toBe('Ada is now triager on acme.')
    expect(givenOnProject('Ada', { own: 'none', role: 'none' }, 'acme')).toBe('Ada has no role of their own on acme now.')
    expect(givenOnProject('Ada', { own: 'viewer', role: 'admin' }, 'acme')).toBe('Ada is given viewer on acme, and stays admin.')
  })

  it('says whose role a person cannot change', () => {
    expect(projectMembers.you).toBe('you: another admin changes it')
  })

  it('leads the people with the project, and the teams with what a team\'s role goes to', () => {
    expect(projectMembers.lead('payments')).toBe('Who can do what on payments. A person holds the highest of the roles they are given.')
    expect(projectMembers.teamsLead).toBe('A team\'s role goes to each of its people.')
  })

  it('names the two pages of a project\'s settings', () => {
    expect(settingsPages).toEqual({ label: 'Settings', project: 'Project', members: 'Members' })
  })

  it('names the columns of the people, and those of the teams', () => {
    expect(projectMembers.columns).toEqual({ name: 'Name', role: 'Role given here', holds: 'Holds', from: 'From', teamRole: 'Role here' })
  })
})
