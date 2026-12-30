<script setup lang="ts">
import type { StatsRead } from '~/composables/useStats'
import type { components } from '~/types/api'
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import SeatKey from '~/components/SeatKey.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useCardState } from '~/composables/useCardState'
import { loadWords } from '~/composables/useLoad'
import { useNextFinding } from '~/composables/useNextFinding'
import { filterLink } from '~/lib/filters'
import { countsOf, freeSeats, judged, pageRoom, seatsOf } from '~/lib/seats'
import { aroundTime, judgedSentence, judgeNext, keptSentence, oldestSentence, openCaption, readNext, seatScale, seenWords, uploadResult, waitCaption, waitingTitle } from '~/lib/words/dashboard'
import { graphWhat } from '~/lib/words/graphs'
import { halfCircleLabel } from '~/lib/words/seats'
import { count } from '~/lib/words/values'
import HeroLayout from './HeroLayout.vue'

/**
 * The head of a project's dashboard: its open findings as seats in a half circle with what waits in the middle,
 * beside it the same as a title and a sentence, with the way to the next finding to judge and to the upload, and the
 * key under both. While the findings are not read, the project's name is the title, and the seats are free then and
 * whenever no finding has a judgement to seat.
 */
const props = defineProps<{
  project: string
  name: string
  open: StatsRead<'/v1/stats/open'>
  oldest?: components['schemas']['OldestUndecided']
  mayDecide: boolean
  mayUpload: boolean
}>()

const router = useRouter()
const { state, failure } = useCardState(props.open, graphWhat.open, () => false)
const loading = computed(() => loadWords(graphWhat.open, { error: undefined, pending: props.open.pending.value, slow: props.open.slow.value }))

const total = computed(() => props.open.data.value?.total)
const next = useNextFinding(() => props.project)

const counts = computed(() => total.value && countsOf(total.value))
// Free seats stand in the room until there is a judgement to seat: the suppressed have no seat.
const emptyRoom = freeSeats(31, pageRoom)
const seating = computed(() => {
  const each = counts.value
  return each && judged.some(judgement => each[judgement] > 0) ? seatsOf(each, pageRoom) : emptyRoom
})
const label = computed(() => total.value === undefined || counts.value === undefined ? '' : halfCircleLabel(total.value.open.count, counts.value, total.value.suppressed.count, total.value.unreviewed.count))

const title = computed(() => total.value && waitingTitle({ open: total.value.open.count, undecided: total.value.undecided.count, suppressed: total.value.suppressed.count }))

interface Part { key: string, before: string, figure: string, after: string, to?: ReturnType<typeof filterLink> }

// Each sentence in three: the figure between is drawn in weight, and the oldest one's age is a link.
function cut(key: string, sentence: string, figure: string): Part {
  const [before, after] = aroundTime(sentence, figure)
  return { key, before, figure, after }
}

function oldestPart({ days, profile, level, filter }: components['schemas']['OldestUndecided']): Part {
  const [before, after] = oldestSentence(profile, level)
  return { key: 'oldest', before, figure: seenWords(days), after, to: filterLink(filter, router) }
}

const sentence = computed<Part[]>(() => {
  const group = total.value
  if (group === undefined) {
    return []
  }
  const judgedByPeople = group.true.count + group.notExploitable.count + group.false.count
  const kept = keptSentence(group.open.count)
  const people = judgedSentence(judgedByPeople)
  return [
    kept && cut('kept', kept, count(group.open.count)),
    people && cut('judged', people, count(judgedByPeople)),
    props.oldest && oldestPart(props.oldest),
  ].filter(part => part !== undefined && part !== '')
})

const openLink = computed(() => total.value && total.value.open.count > 0 ? filterLink(total.value.open.filter, router) : undefined)
const waiting = computed(() => (total.value?.undecided.count ?? 0) > 0)
</script>

<template>
  <HeroLayout :seating="seating" :label="label" :figure="total && count(total.undecided.count)" :faded="total === undefined">
    <template v-if="total" #caption>
      <RouterLink v-if="openLink" :to="openLink" class="inline-flex min-h-6 items-center text-inherit">
        {{ waitCaption(total.undecided.count, total.open.count) }}
      </RouterLink>
      <template v-else>
        {{ openCaption }}
      </template>
    </template>
    <template #under>
      <p v-if="seating.per > 1" class="mx-auto mt-2.5 max-w-160 text-sm text-muted-foreground">
        {{ seatScale(seating.per) }}
      </p>
    </template>
    <!-- Under both columns, so that in one column what waits is said before it is counted out. -->
    <template #below>
      <SeatKey v-if="total && total.open.count > 0" data-key :group="total" class="mt-6" />
    </template>

    <h1 class="qp-title text-balance wrap-anywhere">
      <template v-if="title">
        {{ title }}
      </template>
      <ShownText v-else :text="name" />
    </h1>
    <p v-if="state === 'loading'" role="status" data-loading class="mt-3.5 min-h-6 text-muted-foreground">
      {{ loading }}
    </p>
    <ProblemNotice v-else-if="state === 'error'" class="mt-3.5" :message="failure ?? ''" @reload="open.reload()" />
    <p v-if="sentence.length > 0" data-sentence class="mt-3.5 max-w-[46ch] text-base text-muted-foreground wrap-anywhere">
      <template v-for="(part, at) in sentence" :key="part.key">
        {{ at > 0 ? ' ' : '' }}{{ part.before }}<RouterLink v-if="part.to" :to="part.to" class="font-semibold text-foreground underline underline-offset-3">{{ part.figure }}</RouterLink><b v-else class="font-semibold text-foreground">{{ part.figure }}</b>{{ part.after }}
      </template>
    </p>
    <span v-if="waiting && next.loading.value" data-loading hidden />
    <div v-if="total && ((waiting && next.to.value) || mayUpload)" class="mt-5.5 flex flex-wrap gap-2.5">
      <Button v-if="waiting && next.to.value" as-child>
        <RouterLink :to="next.to.value">
          {{ mayDecide ? judgeNext : readNext }}
        </RouterLink>
      </Button>
      <Button v-if="mayUpload" as-child variant="outline">
        <RouterLink :to="{ name: 'upload', params: { project } }">
          {{ uploadResult }}
        </RouterLink>
      </Button>
    </div>
  </HeroLayout>
</template>
