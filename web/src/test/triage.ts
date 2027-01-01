import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { vi } from 'vitest'
import { computed, defineComponent, h, shallowRef } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import FindingActs from '~/components/FindingActs.vue'
import JudgeForm from '~/components/JudgeForm.vue'
import SuppressedBanner from '~/components/SuppressedBanner.vue'
import { useTriage } from '~/composables/useTriage'
import { rolesWith } from '~/lib/roles'
import { triageCard } from '~/lib/words/finding'
import { deniedWords } from '~/lib/words/problems'

type Finding = components['schemas']['FindingPage']
type Decision = components['schemas']['Decision']

export const post = 'POST /v1/projects/example-project/findings/7/decisions'
export const decision = (extra: Partial<Decision>): Decision => ({ id: 'made', axis: 'judgement', value: 'true', createdAt: '2026-12-05T12:00:00Z', decider: { name: 'Tess' }, deciderType: 'person', ...extra })

export const finding: Finding = {
  number: 7,
  profile: 'security',
  file: 'src/db/query.ts',
  category: 'injection',
  fingerprint: '1a2b3c4d5e6f7081:1',
  firstRun: 2,
  lastRun: 4,
  runs: 3,
  judgement: { value: 'undecided' },
  lifecycle: 'open',
  suppression: { value: 'none' },
  decisions: [],
  history: [],
  neighbours: { total: 1 },
  aliases: [],
  occurrence: { list: 'kept', summary: 'The claim.', line: 88, run: { number: 4, view: 'full' }, votes: [] },
}

/** A finding judged not exploitable, with a date, and resolved. */
export const judged: Finding = {
  ...finding,
  judgement: { value: 'not-exploitable', reason: 'mitigated' },
  lifecycle: 'resolved',
  decisions: [
    decision({ id: 'ne', value: 'not-exploitable', reason: 'mitigated', expiresAt: '2027-06-03T11:00:00Z' }),
    decision({ id: 'resolved', axis: 'lifecycle', value: 'resolved' }),
  ],
}

export const suppressed = (extra: Partial<Decision> = {}) => decision({ id: 's', axis: 'suppression', value: 'suppressed', recheck: 'row', expiresAt: '2027-06-09T11:00:00Z', ...extra })
/** A finding suppressed until a date. */
export const holding: Finding = { ...finding, suppression: { value: 'suppressed' }, decisions: [suppressed()] }
/** A finding whose suppression's days were over. */
export const expired: Finding = { ...finding, suppression: { value: 'none', expired: { on: '2026-12-01T11:00:00Z' } }, decisions: [suppressed({ expiresAt: '2026-12-01T11:00:00Z' })] }

export interface TriageProps {
  finding?: Finding
  project?: string
  stale?: boolean
  canDecide?: boolean
  role?: string
  archived?: boolean
  merged?: boolean
}

/** What a finding's page draws of its triage (`useTriage`, the banner, the form and the acts), alone and in the page's order. */
const Harness = defineComponent({
  props: {
    finding: { type: Object, required: true },
    project: { type: String, required: true },
    stale: Boolean,
    canDecide: Boolean,
    role: { type: String, required: true },
    archived: Boolean,
    merged: Boolean,
  },
  emits: ['decided', 'merged', 'abandoned', 'reread'],
  setup(props, { emit }) {
    const root = shallowRef<HTMLElement | null>(null)
    const may = computed(() => props.canDecide && !props.archived && !props.merged)
    const triage = useTriage(() => `${props.project}/${(props.finding as Finding).number}`, {
      finding: () => props.finding as Finding,
      project: () => props.project,
      stale: () => props.stale,
      may: () => may.value,
      root: () => root.value,
      decided: (made: Decision) => emit('decided', made),
      merged: () => emit('merged'),
      reread: () => emit('reread'),
      abandoned: () => emit('abandoned'),
    })
    return () => h('div', { ref: root }, triage.value === undefined
      ? []
      : [
          h('h1', { id: 'f-claim', tabindex: -1 }, 'The claim.'),
          h(SuppressedBanner, { triage: triage.value }),
          h(JudgeForm, {
            key: `${props.project}/${(props.finding as Finding).number}`,
            triage: triage.value,
            may: may.value,
            denied: props.canDecide || props.archived || props.merged ? undefined : deniedWords({ role: props.role, action: triageCard.action, can: rolesWith('decisions.write') }),
          }),
          h(FindingActs, { triage: triage.value }),
        ])
  },
})

export type Mounted = VueWrapper

export async function mountTriage(props: TriageProps = {}) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects/:project/findings/:finding', component: { render: () => null } }] })
  await router.push('/projects/example-project/findings/7')
  const wrapper = mount(Harness, { props: { finding, project: 'example-project', canDecide: true, role: 'triager', ...props }, global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

/** The buttons the person presses that stand for an action, by the text a person reads. */
export const buttons = (wrapper: Mounted) => wrapper.findAll('button[data-action]')
export const names = (wrapper: Mounted) => buttons(wrapper).map(button => button.text())
export const press = (wrapper: Mounted, action: string) => wrapper.get(`button[data-action="${action}"]`).trigger('click')
export const element = (wrapper: Mounted, action: string) => wrapper.get(`[data-action="${action}"]`).element as HTMLElement

/** Chooses one of the three judgements of the form. */
export async function choose(wrapper: Mounted, value: 'true' | 'not-exploitable' | 'false') {
  await wrapper.get(`input[type="radio"][value="${value}"]`).setValue()
  await flushPromises()
}

/** Chooses a judgement, its reason when it needs one (the first unless said), and presses what records it. */
export async function judge(wrapper: Mounted, value: 'true' | 'not-exploitable' | 'false', reason = 0) {
  await choose(wrapper, value)
  if (value !== 'true') {
    wrapper.findAll('[role="radio"]')[reason]!.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
  }
  await press(wrapper, 'record')
  await flushPromises()
}

/** The words of the block under the claim of a judged finding. */
export const verdict = (wrapper: Mounted) => wrapper.find('[data-verdict]')

export function undoOf(call = -1) {
  const options = vi.mocked(toast).mock.calls.at(call)?.[1] as { action: { label: string, onClick: () => void } } | undefined
  return options!.action
}
