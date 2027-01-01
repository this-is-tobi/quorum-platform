<script setup lang="ts">
import type { Draft } from '~/lib/decision'
import type { whyFalse, whyNotExploitable } from '~/lib/words/judgement'
import { computed, ref, useId, watch } from 'vue'
import CheckRow from '~/components/CheckRow.vue'
import ChoiceRow from '~/components/ChoiceRow.vue'
import ExpiryNote from '~/components/ExpiryNote.vue'
import ShownText from '~/components/ShownText.vue'
import { Field, FieldDescription, FieldLabel, FieldLegend, FieldSet } from '~/components/ui/field'
import { RadioGroup } from '~/components/ui/radio-group'
import { Textarea } from '~/components/ui/textarea'
import { useSession } from '~/composables/useSession'
import { locationsOf, maxNote } from '~/lib/decision'
import { reasonGroup } from '~/lib/words/judgement'

/**
 * What a false or a not exploitable judgement needs besides itself (the design's 5.5), which the reason dialogs of the queue and
 * the form of a finding's page draw alike: the `Reason` fieldset of framed choices, each row whole its own label, for checked
 * elsewhere the places of the code, one a line and at most 16 (a seventeenth stays as it was typed and is refused under the
 * field), a note of two lines, and after how many days a judgement that expires does so, which the organization sets
 * (`ExpiryNote`, read each time these are drawn). An admin's own decision of a finding has the checkbox `Never expire` besides:
 * checked, the line says `It never expires.`; a batch has none, since the platform's batch takes no `never`. What is chosen and
 * typed is written into the draft. `take()` answers the decision, or nothing: with no reason it says `Choose a reason.` under
 * the choices (the group is marked invalid and names the sentence) and puts the focus on the first; with too many places it puts
 * the focus on their field. A refusal of the platform stands under the field it is about: the places' when they are asked
 * for, else the reasons'.
 */
const props = defineProps<{
  words: typeof whyFalse | typeof whyNotExploitable
  /** The finding's project, whose admin may choose that the decision never expires. */
  project?: string
  /** Why the platform refused the decision, in its own words. */
  refusal?: string
  /** A decision of many findings, which takes no `never`. */
  batch?: boolean
}>()
const draft = defineModel<Draft>({ required: true })

const maxLocations = 16
const { can } = useSession()
const id = useId()
// What the person chose and typed, from the draft they began with; the places as typed, which the draft holds one by one.
const reason = ref(draft.value.reason ?? '')
const note = ref(draft.value.note ?? '')
const never = ref(draft.value.never === true)
const places = ref((draft.value.locations ?? []).join('\n'))
const asksLocations = computed(() => 'locations' in props.words && reason.value === 'checked-elsewhere')
// The draft is written whole from what is held here: two changes of one tick would each begin from the draft not yet given back.
watch([reason, note, never, places], () => {
  draft.value = {
    axis: draft.value.axis,
    value: draft.value.value,
    ...(reason.value === '' ? {} : { reason: reason.value }),
    ...(asksLocations.value ? { locations: locationsOf(places.value) } : {}),
    ...(never.value ? { never: true } : {}),
    ...(note.value === '' ? {} : { note: note.value }),
  }
})
const unchosen = ref(false)
watch(reason, () => {
  unchosen.value = false
})

function chooseReason(next: unknown) {
  if (typeof next === 'string') {
    reason.value = next
  }
}

const mayNever = computed(() => !props.batch && 'never' in props.words && can('settings.write', props.project))
const neverWords = computed(() => never.value && 'neverExpires' in props.words ? props.words.neverExpires : '')
const tooMany = computed(() => asksLocations.value && locationsOf(places.value).length > maxLocations)
// The refusal belongs to the field the person last filled: the places' when they are asked for, else the reasons'.
const refusedReasons = computed(() => (props.refusal ?? '') !== '' && !asksLocations.value)
const reasonsDescribedBy = computed(() => [unchosen.value ? `${id}-choose` : '', refusedReasons.value ? `${id}-refusal` : ''].filter(part => part !== '').join(' '))
const refusedLocations = computed(() => tooMany.value || ((props.refusal ?? '') !== '' && asksLocations.value))
const locationsDescribedBy = computed(() => [`${id}-locations-help`, tooMany.value ? `${id}-too-many` : '', asksLocations.value && props.refusal ? `${id}-refusal` : ''].filter(part => part !== '').join(' '))

function take(): Draft | undefined {
  if (reason.value === '') {
    unchosen.value = true
    document.getElementById(`${id}-${props.words.reasons[0].value}`)?.focus()
    return undefined
  }
  if (tooMany.value) {
    document.getElementById(`${id}-locations`)?.focus()
    return undefined
  }
  return {
    axis: 'judgement',
    value: draft.value.value,
    reason: reason.value,
    ...(asksLocations.value ? { locations: locationsOf(places.value) } : {}),
    ...(never.value && mayNever.value ? { never: true } : {}),
    note: note.value,
  }
}

defineExpose({ take, tooMany })
</script>

<template>
  <FieldSet class="gap-2">
    <FieldLegend :id="`${id}-legend`" variant="label" class="mb-2 font-semibold data-[variant=label]:text-[0.9375rem]">
      {{ reasonGroup.legend }}
    </FieldLegend>
    <RadioGroup :model-value="reason" required :aria-labelledby="`${id}-legend`" class="gap-2" :aria-invalid="unchosen || refusedReasons ? 'true' : undefined" :aria-describedby="reasonsDescribedBy || undefined" @update:model-value="chooseReason">
      <ChoiceRow v-for="option in words.reasons" :id="`${id}-${option.value}`" :key="option.value" :value="option.value">
        {{ option.words }}
      </ChoiceRow>
    </RadioGroup>
    <p v-if="unchosen" :id="`${id}-choose`" role="alert" class="text-destructive text-sm">
      {{ reasonGroup.choose }}
    </p>
    <p v-if="refusedReasons" :id="`${id}-refusal`" role="alert" class="text-destructive text-sm">
      <ShownText :text="refusal ?? ''" />
    </p>
  </FieldSet>
  <Field v-if="'locations' in words && asksLocations" class="gap-1.5">
    <FieldLabel :for="`${id}-locations`">
      {{ words.locations.label }}
    </FieldLabel>
    <Textarea
      :id="`${id}-locations`"
      v-model="places"
      rows="2"
      spellcheck="false"
      class="field-sizing-fixed min-h-16.5 font-mono"
      :aria-invalid="refusedLocations ? 'true' : undefined"
      :aria-describedby="locationsDescribedBy"
    />
    <FieldDescription :id="`${id}-locations-help`" class="nth-last-2:mt-0">
      {{ words.locations.help }}
    </FieldDescription>
    <p v-if="tooMany" :id="`${id}-too-many`" role="alert" class="text-destructive text-sm">
      {{ words.locations.tooMany }}
    </p>
    <p v-if="refusal" :id="`${id}-refusal`" role="alert" class="text-destructive text-sm">
      <ShownText :text="refusal" />
    </p>
  </Field>
  <Field class="gap-1.5">
    <FieldLabel :for="`${id}-note`">
      {{ words.note }}
    </FieldLabel>
    <Textarea :id="`${id}-note`" v-model="note" rows="2" :maxlength="maxNote" class="field-sizing-fixed min-h-16.5" />
    <CheckRow v-if="mayNever && 'never' in words" :id="`${id}-never-expire`" v-model="never" class="mt-2">
      {{ words.never }}
    </CheckRow>
    <ExpiryNote v-if="'expires' in words" :words="words.expires" :never="neverWords" class="pt-0.5" />
  </Field>
</template>
