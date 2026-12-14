<script setup lang="ts">
import { computed } from 'vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import TriageSettingsCard from '~/components/TriageSettingsCard.vue'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { api } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { choiceCards, otherChoice, platformAction, platformTitle, platformWhat } from '~/lib/words/settings'

/**
 * What the platform chose (the design's 5.9): Decision 31's lines, which the API sends as the start log prints them, each a name,
 * a colon and what it says, drawn as labelled cards. A line goes to the card its name titles, and a later platform's lines
 * join the same cards; a name no card is titled for is a card of its own, titled by the name. The lines are drawn as they come,
 * in the order they come. The page reads its own call and fails and loads alone. The `Triage` card (`TriageSettingsCard`), where
 * an admin sets how many days a decision holds, is drawn right after the `Uploads` card, and last when the platform sends none. It
 * reads a call of its own, so that it is drawn under the failure when the choices did not load, for the role the page is for: a
 * role that cannot open the page is told so and is shown no card.
 */
interface Card {
  name: string
  title: string
  known: boolean
  lines: string[]
}

const session = useSession()

const denied = { role: session.me.value?.role ?? '', action: platformAction, can: rolesWith('settings.read') }
const load = useLoad(platformWhat, async () => {
  const { data } = await api.GET('/v1/admin/choices')
  if (data === undefined) {
    throw new Error('the platform answered its choices with nothing')
  }
  return data
}, denied)

const cards = computed<Card[]>(() => {
  const grouped = new Map<string, Card>()
  for (const line of load.data.value?.lines ?? []) {
    const colon = line.indexOf(': ')
    const name = colon < 0 ? '' : line.slice(0, colon)
    const known = Object.hasOwn(choiceCards, name)
    const card = grouped.get(name) ?? { name, title: known ? choiceCards[name]! : name === '' ? otherChoice : name, known: known || name === '', lines: [] }
    card.lines.push(colon < 0 ? line : line.slice(colon + 2))
    grouped.set(name, card)
  }
  return [...grouped.values()]
})

const idOf = (index: number) => `choice-${index}`
const triageAfter = computed(() => {
  const uploads = cards.value.findIndex(card => card.name === 'uploads')
  return uploads < 0 ? cards.value.length - 1 : uploads
})
</script>

<template>
  <section class="flex flex-col gap-6">
    <header>
      <h1 class="text-xl font-semibold tracking-tight">
        {{ platformTitle }}
      </h1>
    </header>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="load.words.value" role="status" class="text-muted-foreground text-sm">
      <ShownText :text="load.words.value" />
    </p>

    <div v-else-if="load.data.value" class="grid items-start gap-4 lg:grid-cols-2">
      <template v-for="(card, index) in cards" :key="card.name">
        <section :aria-labelledby="idOf(index)" class="bg-card text-card-foreground rounded-xl border p-5 shadow-xs">
          <h2 :id="idOf(index)" class="mb-4 text-sm/5 font-semibold">
            <template v-if="card.known">
              {{ card.title }}
            </template>
            <ShownText v-else :text="card.title" />
          </h2>
          <ul class="flex flex-col gap-2 text-sm">
            <li v-for="(line, at) in card.lines" :key="at" class="wrap-anywhere">
              <ShownText :text="line" />
            </li>
          </ul>
        </section>
        <TriageSettingsCard v-if="index === triageAfter" />
      </template>
      <TriageSettingsCard v-if="cards.length === 0" />
    </div>

    <!-- The card reads its own call: the choices failing leave the expiries where an admin can set them. -->
    <div v-if="load.error.value && session.can('settings.read')" class="grid items-start gap-4 lg:grid-cols-2">
      <TriageSettingsCard />
    </div>
  </section>
</template>
