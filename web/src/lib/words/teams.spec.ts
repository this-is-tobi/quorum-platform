import { describe, expect, it } from 'vitest'
import { deleteTeamDialog, givenOnProject, heldOtherwise, noSuchTeam, noTeam, personAdded, personRemoved, projectMembers, projectRoleOptions, roleOnProjectOf, roleSources, teamForm, teamLine, teamOnProject, teamRoleHereOf, teamsLead, teamsLine } from './teams'

const organization = { from: 'organization' as const, role: 'admin' as const }
const payments = { from: 'team' as const, team: { slug: 'payments', name: 'Payments' }, role: 'triager' as const }
const here = { from: 'project' as const, role: 'viewer' as const }

describe('the teams\' words', () => {
  it('counts the teams, and the people and the projects of one', () => {
    expect([teamsLine(0), teamsLine(1), teamsLine(3)]).toEqual(['0 teams', '1 team', '3 teams'])
    expect(teamLine(4, 2)).toBe('4 people · 2 projects')
    expect(teamLine(1, 1)).toBe('1 person · 1 project')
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
  it('says where each role comes from, in the order the platform lists them, and a dash for none', () => {
    expect(roleSources([organization, here, payments])).toBe('the organization, this project, the team Payments')
    expect(roleSources([])).toBe('—')
  })

  it('offers no role here in place of no role, which would say nothing is left', () => {
    expect(projectRoleOptions.map(option => option.word)).toEqual(['viewer', 'triager', 'admin', 'no role here'])
    expect(roleOnProjectOf('Ada', 'none')).toBe('Role of Ada here: no role here')
    expect(teamRoleHereOf('Payments', 'triager')).toBe('Role of the team Payments here: triager')
  })

  it('says what a person holds otherwise when it is above their own role on the project', () => {
    expect(heldOtherwise({ role: 'admin', own: 'viewer', sources: [organization, here] })).toBe('They are admin from the organization, so this changes nothing.')
    expect(heldOtherwise({ role: 'triager', own: 'none', sources: [payments] })).toBe('They are triager from the team Payments.')
    expect(heldOtherwise({ role: 'viewer', own: 'viewer', sources: [here] })).toBe('')
    expect(heldOtherwise({ role: 'none', own: 'none', sources: [] })).toBe('')
  })

  it('says what a person holds on the project now, and never that a lower role lowered them', () => {
    expect(givenOnProject('Ada', { own: 'triager', role: 'triager' }, 'acme')).toBe('Ada is now triager on acme.')
    expect(givenOnProject('Ada', { own: 'none', role: 'none' }, 'acme')).toBe('Ada has no role of their own on acme now.')
    expect(givenOnProject('Ada', { own: 'viewer', role: 'admin' }, 'acme')).toBe('Ada is given viewer on acme, and stays admin.')
  })

  it('says whose role a person cannot change', () => {
    expect(projectMembers.you).toBe('This is you: another admin changes your role.')
    expect(projectMembers.lead).toBe('Who can do what on this project. A person holds the highest of the roles below.')
  })
})
