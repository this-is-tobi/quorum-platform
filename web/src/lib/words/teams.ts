import type { RoleOption } from './settings'
import type { components } from '~/types/api'
import { noValue } from './dashboard'
import { settingsWords } from './projects'
import { pageNames } from './shell'
import { count, counted, listed, plural } from './values'

type Member = components['schemas']['ProjectMember']
type Source = components['schemas']['RoleSource']
type Role = Member['own']

const peopleOf = (n: number) => `${count(n)} ${n === 1 ? 'person' : 'people'}`

/** The teams page's title, its item's words in the bar, and the teams of a project. */
export const teamsTitle = pageNames.teams

/** What the teams page says under its title. */
export const teamsLead = 'A team gives its people a role on each project you name.'

/** How many teams there are, which starts the teams page's lead. */
export function teamsLine(n: number): string {
  return counted(n, 'team')
}

/** The teams' columns, and the word that an organization with no team is told what one is for with. */
export const teamColumns = { team: 'Team', people: 'People', projects: 'Projects' } as const
export const noTeam = 'No team yet. Make one to give several people a role on a project at once.'

/** What the loads are of, and what a person who cannot open or change a team is told they cannot do. */
export const teamsWhat = 'the teams'
export const teamWhat = 'the team'
export const teamsAction = 'open the teams page'
export const changeTeamAction = 'change a team'

/** The page's button and the dialog that makes a team, or renames one: its fields, its helps and its buttons. */
export const newTeam = 'New team'
export const teamForm = {
  name: 'Name',
  slug: 'Slug',
  slugHelp: 'Lower-case letters, digits, dots, underscores and hyphens. It never changes.',
  create: 'Create the team',
  rename: (name: string) => `Rename ${name}`,
  save: 'Rename',
  cancel: 'Cancel',
} as const

/** What a change of a team that did not reach the platform says first. */
export const teamNotSent = 'The team did not reach the platform'

/** The toasts of a team made, renamed and deleted. */
export const teamCreated = (name: string) => `Created ${name}.`
export const teamRenamed = (name: string) => `Renamed to ${name}.`
export const teamDeleted = (name: string) => `Deleted ${name}.`

/** The first of a team's two headings, which read as one sentence: how many people it has. */
export function teamPeopleHeading(people: number): string {
  return people === 0 ? 'Nobody' : peopleOf(people)
}

/** The second heading: on how many projects they hold a role, said of that many people. */
export function teamProjectsHeading(people: number, projects: number): string {
  return projects === 0 ? 'no project yet' : `${people > 1 ? 'hold' : 'holds'} a role on ${counted(projects, 'project')}`
}

/** A team's page. */
export const teamWords = {
  rename: 'Rename',
  delete: 'Delete the team',
  people: 'People',
  nobody: 'Nobody is in this team yet.',
  addPerson: 'Add a person',
  choosePerson: 'Choose a person',
  add: 'Add',
  everyone: 'Everyone who signed in is in this team.',
  remove: 'Remove',
  projects: 'Projects',
  noProject: 'This team has no role on a project yet.',
  giveRoleOn: 'Give it a role on',
  chooseProject: 'Choose a project',
  role: 'Role',
  give: 'Give',
  everyProject: 'It has a role on every active project.',
  all: 'All teams',
} as const

/** What the page says of a team that does not exist. */
export function noSuchTeam(slug: string): string {
  return `No such team: ${slug}.`
}

/** The name of the button that takes a person out of a team, which starts with the word it shows (WCAG 2.5.3). */
export function removeFrom(person: string, team: string): string {
  return `${teamWords.remove} ${person} from ${team}`
}

/** The toasts of a person put in a team, and taken out of it. */
export function personAdded(person: string, team: string): string {
  return `${person} is in ${team} now.`
}
export function personRemoved(person: string, team: string): string {
  return `${person} is no longer in ${team}.`
}

/** The name of the select of a team's role on a project, on the team's page. */
export function roleOnOf(project: string, role: Role): string {
  return `Role on ${project}: ${role}`
}

/** The toast of a team's role on a project, set or taken away. */
export function teamOnProject(team: string, role: Role, project: string): string {
  return role === 'none' ? `${team} has no role on ${project} now.` : `${team} is now ${role} on ${project}.`
}

/** The question that a team's deletion asks first: who loses what. */
export const deleteTeamDialog = {
  title: (name: string) => `Delete ${name}?`,
  body: (people: number, projects: number) => {
    if (people === 0) {
      return 'Nobody is in it, so nobody loses a role.'
    }
    return projects === 0
      ? 'It gives no role on a project, so nobody loses one.'
      : `${peopleOf(people)} ${people === 1 ? 'loses' : 'lose'} the role it gives them on ${plural(projects, 'project')}. The roles they hold otherwise stay.`
  },
  confirm: teamWords.delete,
  cancel: 'Keep it',
} as const

/**
 * A project's members: the page's words, its columns and what the person themselves is told in place of a select. The
 * teams' table takes its first two columns from a team's own (`teamColumns`).
 */
export const projectMembers = {
  lead: (project: string) => `Who can do what on ${project}. A person holds the highest of the roles they are given.`,
  people: 'People',
  columns: { name: 'Name', role: 'Role given here', holds: 'Holds', from: 'From', teamRole: 'Role here' },
  teams: pageNames.teams,
  teamsLead: 'A team\'s role goes to each of its people.',
  you: 'you: another admin changes it',
  noTeam: 'No team yet: an admin of the organization makes one on the Teams page.',
} as const

/** The pages of a project's settings: their details, and who holds what on the project. */
export const settingsPages = { label: settingsWords.title, project: 'Project', members: pageNames.members } as const

/** What a person who cannot read or change who holds what on a project is told they cannot do. */
export const projectMembersAction = 'see who can do what on this project'
export const giveRoleHereAction = 'give a role on this project'

/** The roles a person or a team can be given on a project: `none` takes away the one given there, and nothing they hold otherwise. */
export const projectRoleOptions: readonly RoleOption[] = [
  { word: 'viewer', role: 'viewer' },
  { word: 'triager', role: 'triager' },
  { word: 'admin', role: 'admin' },
  { word: 'no role here', role: 'none' },
]

/** A role on a project as the page says it. */
export function roleHereWord(role: Role): string {
  return projectRoleOptions.find(option => option.role === role)?.word ?? role
}

/** The name of the select of a person's own role on a project, and of a team's. */
export function roleOnProjectOf(person: string, role: Role): string {
  return `Role of ${person} here: ${roleHereWord(role)}`
}
export function teamRoleHereOf(team: string, role: Role): string {
  return roleOnProjectOf(`the team ${team}`, role)
}

function sourceOf(source: Source): string {
  switch (source.from) {
    case 'organization': return 'the organization'
    case 'project': return 'this project'
    default: return `the team ${source.team?.name ?? ''}`
  }
}

/**
 * Where a person's role on a project comes from: each source of the role they hold, then, `over` them, what else they
 * are given, with where each comes from. A dash for a person with no role.
 */
export function heldFrom({ role, sources }: Pick<Member, 'role' | 'sources'>): string {
  if (sources.length === 0) {
    return noValue
  }
  const held = listed(sources.filter(source => source.role === role).map(sourceOf))
  const under = sources.filter(source => source.role !== role).map(source => `${source.role} from ${sourceOf(source)}`)
  return under.length === 0 ? held : `${held}, over ${listed(under)}`
}

/** The toast of a person's own role on a project: a role under the one they hold otherwise is said to leave them there. */
export function givenOnProject(name: string, { role, own }: Pick<Member, 'role' | 'own'>, project: string): string {
  if (own === 'none') {
    return `${name} has no role of their own on ${project} now.`
  }
  return own === role ? `${name} is now ${own} on ${project}.` : `${name} is given ${own} on ${project}, and stays ${role}.`
}
