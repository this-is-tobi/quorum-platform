<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Field, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { api, ApiProblem } from '~/lib/api'
import { expiryDays, readExpiries } from '~/lib/expiries'
import { rolesWith } from '~/lib/roles'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { expiriesWhat, triageCard } from '~/lib/words/settings'

/**
 * The platform page's `Triage` card (the design's 5.9): how many days a not exploitable judgement holds and how many a
 * suppression holds, which every role that reads findings reads and an admin sets. The days are two text inputs with the
 * numeric keypad, each read as the sentence it ends (`Not exploitable holds for [180] days`), with the bounds said under
 * them; a role that cannot set them is told the days in a sentence instead, with no field and no button. A decision takes
 * the days of the time it is recorded, which the dialogs that ask for one say.
 *
 * The form asks nothing of the browser's own validation, so that every problem is the platform's, in its words: a text that
 * is no whole number is sent as 0, which the platform refuses. A refusal of the days is drawn under each field that is out
 * of its bounds, which is marked invalid and names it, and the focus goes to the first; one that is no field's is drawn
 * above the button. A save says `Saved.` in a toast and draws the days the platform kept.
 */
type Day = 'notExploitable' | 'suppression'

const { can, me } = useSession()
const { say } = useToast()

const mayWrite = computed(() => can('settings.write'))
const load = useLoad(expiriesWhat, readExpiries)

const rows: readonly { key: Day, id: string, label: string }[] = [
  { key: 'notExploitable', id: 'triage-not-exploitable', label: triageCard.notExploitable },
  { key: 'suppression', id: 'triage-suppression', label: triageCard.suppression },
]
const draft = reactive<Record<Day, string>>({ notExploitable: '', suppression: '' })
watch(load.data, (held) => {
  if (held !== undefined) {
    draft.notExploitable = String(held.notExploitableDays)
    draft.suppression = String(held.suppressionDays)
  }
}, { immediate: true })

const busy = ref(false)
// The fields a refusal is about, none for one that is no field's, and the platform's words for it.
const refusal = ref<{ at: Day[], title: string }>()
const refusedAt = (key: Day) => refusal.value?.at.includes(key) === true
const formRefusal = computed(() => refusal.value?.at.length === 0 ? refusal.value.title : '')
const describedBy = (id: string, key: Day) => [`${id}-unit`, 'triage-range', refusedAt(key) ? `${id}-error` : ''].filter(part => part !== '').join(' ')

// A whole number of at most 5 digits; any other text is 0, which the platform refuses.
function asDays(text: string): number {
  const trimmed = text.trim()
  return /^\d{1,5}$/.test(trimmed) ? Number(trimmed) : 0
}
const withinBounds = (days: number) => days >= expiryDays.min && days <= expiryDays.max

async function save() {
  if (busy.value) {
    return
  }
  const asked: Record<Day, number> = { notExploitable: asDays(draft.notExploitable), suppression: asDays(draft.suppression) }
  busy.value = true
  refusal.value = undefined
  try {
    const { data } = await api.PUT('/v1/settings/triage', { body: { notExploitableDays: asked.notExploitable, suppressionDays: asked.suppression } })
    if (data !== undefined) {
      load.data.value = data
    }
    say(triageCard.saved)
  } catch (error) {
    const days = error instanceof ApiProblem && error.code === 'settings.days-invalid'
    const at = days ? rows.filter(row => !withinBounds(asked[row.key])).map(row => row.key) : []
    refusal.value = {
      at,
      title: error instanceof ApiProblem ? problemTitle(error, { role: me.value?.role ?? '', action: triageCard.action, can: rolesWith('settings.write') }) : failureWords('The platform did not answer', error),
    }
    if (at.length > 0) {
      await nextTick()
      document.getElementById(rows.find(row => row.key === at[0])!.id)?.focus()
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section aria-labelledby="triage-title" class="bg-card text-card-foreground rounded-xl border p-5 shadow-xs">
    <h2 id="triage-title" class="mb-4 text-sm/5 font-semibold">
      {{ triageCard.title }}
    </h2>

    <div class="grid gap-4 text-sm">
      <p class="text-muted-foreground">
        {{ triageCard.help }}
      </p>

      <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p v-else-if="load.data.value === undefined" role="status" class="text-muted-foreground min-h-5">
        <ShownText v-if="load.words.value" :text="load.words.value" />
      </p>
      <p v-else-if="!mayWrite">
        {{ triageCard.holds(load.data.value.notExploitableDays, load.data.value.suppressionDays) }}
      </p>

      <form v-else class="grid gap-4" novalidate @submit.prevent="save">
        <Field v-for="row in rows" :key="row.key">
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
            <FieldLabel :for="row.id" class="w-auto">
              {{ row.label }}
            </FieldLabel>
            <Input
              :id="row.id"
              v-model="draft[row.key]"
              inputmode="numeric"
              pattern="[0-9]*"
              autocomplete="off"
              spellcheck="false"
              class="w-24 font-mono"
              :aria-invalid="refusedAt(row.key) ? true : undefined"
              :aria-describedby="describedBy(row.id, row.key)"
            />
            <span :id="`${row.id}-unit`">{{ triageCard.days }}</span>
          </div>
          <FieldError v-if="refusedAt(row.key)" :id="`${row.id}-error`">
            <ShownText :text="refusal?.title ?? ''" />
          </FieldError>
        </Field>
        <p id="triage-range" class="text-muted-foreground text-xs/4">
          {{ triageCard.range }}
        </p>
        <p v-if="formRefusal" role="alert" class="text-destructive">
          <ShownText :text="formRefusal" />
        </p>
        <div>
          <Button type="submit" :busy="busy">
            {{ triageCard.save }}
          </Button>
        </div>
      </form>
    </div>
  </section>
</template>
