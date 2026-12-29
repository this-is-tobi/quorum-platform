<script setup lang="ts">
import type { Draft } from '~/lib/decision'
import type { whyFalse, whyNotExploitable } from '~/lib/words/judgement'
import { computed, ref, useId, watch } from 'vue'
import ExpiryNote from '~/components/ExpiryNote.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Checkbox } from '~/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Field, FieldDescription, FieldLabel, FieldLegend, FieldSet } from '~/components/ui/field'
import { Label } from '~/components/ui/label'
import { RadioGroup, RadioGroupItem } from '~/components/ui/radio-group'
import { Textarea } from '~/components/ui/textarea'
import { useSession } from '~/composables/useSession'
import { locationsOf, maxNote } from '~/lib/decision'
import { reasonGroup } from '~/lib/words/judgement'
import { batchTitle } from '~/lib/words/queue'

/**
 * The dialog of a judgement that needs its reason (the design's 5.5), which `WhyFalseDialog` and `WhyNotExploitableDialog`
 * word: the `Reason` fieldset of framed choices, each row whole its own label, a note of three lines, and for checked
 * elsewhere the places of the code, one a line and at most 16: a seventeenth stays as it was typed and is refused under the
 * field, which cannot be recorded until 16 or fewer remain. The button that records is never disabled for want of a reason:
 * pressed with none chosen it records nothing, says `Choose a reason.` under the choices (the group is marked invalid and
 * names the sentence) and puts the focus on the first choice; choosing one takes the sentence away. It records nothing and
 * closes by itself on nothing: the page that asked records the decision, and closes it once it is recorded, so that a
 * refusal stays here, under its field: the places' when the dialog asks for them, else the reasons' (the field is marked
 * invalid and names the refusal). For a batch, `count` puts the findings it decides in the title. Where the focus goes when
 * it closes is the page's to say (`closeAutoFocus`) when what opened it is gone.
 *
 * A judgement that expires says after how many days, which the organization sets (`ExpiryNote`, which reads them each time
 * the dialog opens). An admin's own decision of a finding has the checkbox `Never expire` besides: checked, the line says `It never
 * expires.` and the decision is sent with `never`. A batch has none, since the platform's batch takes no `never`. None of this
 * stops the person from deciding.
 */
const props = defineProps<{
  value: 'false' | 'not-exploitable'
  words: typeof whyFalse | typeof whyNotExploitable
  /** The finding's project, whose admin may choose that the decision never expires; none for a batch, which has no such choice. */
  project?: string
  /** How many findings a batch decides; none for a finding's own decision. */
  count?: number
  /** Whether a decision is being recorded: the dialog waits. */
  busy?: boolean
  /** Why the platform refused the decision, in its own words, to show under the field it is about. */
  refusal?: string
}>()
const emit = defineEmits<{ record: [draft: Draft], closeAutoFocus: [event: Event] }>()
const open = defineModel<boolean>('open', { default: false })

const maxLocations = 16
const { can } = useSession()
const id = useId()
const reason = ref('')
const locations = ref('')
const note = ref('')
const unchosen = ref(false)
const never = ref(false)

const title = computed(() => props.count === undefined ? props.words.title : batchTitle(props.words.title, props.count))
const asksLocations = computed(() => 'locations' in props.words && reason.value === 'checked-elsewhere')
const mayNever = computed(() => props.count === undefined && 'never' in props.words && can('settings.write', props.project))
const neverWords = computed(() => never.value && 'neverExpires' in props.words ? props.words.neverExpires : '')
const tooMany = computed(() => asksLocations.value && locationsOf(locations.value).length > maxLocations)
// The refusal belongs to the field the person last filled in the dialog: the places' when it asks for them, else the reasons'.
const refusedReasons = computed(() => (props.refusal ?? '') !== '' && !asksLocations.value)
const reasonsDescribedBy = computed(() => [unchosen.value ? `${id}-choose` : '', refusedReasons.value ? `${id}-refusal` : ''].filter(part => part !== '').join(' '))
const refusedLocations = computed(() => tooMany.value || ((props.refusal ?? '') !== '' && asksLocations.value))
const locationsDescribedBy = computed(() => [`${id}-locations-help`, tooMany.value ? `${id}-too-many` : '', asksLocations.value && props.refusal ? `${id}-refusal` : ''].filter(part => part !== '').join(' '))

watch(open, (now) => {
  if (now) {
    reason.value = ''
    locations.value = ''
    note.value = ''
    unchosen.value = false
    never.value = false
  }
})
watch(reason, () => {
  unchosen.value = false
})

function record() {
  if (props.busy || tooMany.value) {
    return
  }
  if (reason.value === '') {
    unchosen.value = true
    document.getElementById(`${id}-${props.words.reasons[0].value}`)?.focus()
    return
  }
  emit('record', {
    axis: 'judgement',
    value: props.value,
    reason: reason.value,
    ...(asksLocations.value ? { locations: locationsOf(locations.value) } : {}),
    ...(never.value && mayNever.value ? { never: true } : {}),
    note: note.value,
  })
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent :aria-describedby="undefined" @close-auto-focus="emit('closeAutoFocus', $event)">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
      </DialogHeader>
      <form class="grid gap-4" @submit.prevent="record">
        <FieldSet class="gap-2">
          <FieldLegend :id="`${id}-legend`" variant="label" class="mb-2">
            {{ reasonGroup.legend }}
          </FieldLegend>
          <RadioGroup v-model="reason" required :aria-labelledby="`${id}-legend`" class="gap-2" :aria-invalid="unchosen || refusedReasons ? 'true' : undefined" :aria-describedby="reasonsDescribedBy || undefined">
            <Label v-for="option in words.reasons" :key="option.value" :for="`${id}-${option.value}`" class="border-input hover:border-foreground has-[[data-state=checked]]:border-foreground has-[[data-state=checked]]:bg-muted cursor-pointer items-center gap-3 rounded-lg border-[1.5px] px-4 py-2.5 leading-5 font-medium transition-colors has-[[data-state=checked]]:font-semibold">
              <RadioGroupItem :id="`${id}-${option.value}`" :value="option.value" class="size-6" />
              <span>{{ option.words }}</span>
            </Label>
          </RadioGroup>
          <p v-if="unchosen" :id="`${id}-choose`" role="alert" class="text-destructive text-sm">
            {{ reasonGroup.choose }}
          </p>
          <p v-if="refusedReasons" :id="`${id}-refusal`" role="alert" class="text-destructive text-sm">
            <ShownText :text="refusal ?? ''" />
          </p>
        </FieldSet>
        <Field v-if="'locations' in words && asksLocations">
          <FieldLabel :for="`${id}-locations`">
            {{ words.locations.label }}
          </FieldLabel>
          <Textarea
            :id="`${id}-locations`"
            v-model="locations"
            rows="3"
            spellcheck="false"
            class="field-sizing-fixed font-mono"
            :aria-invalid="refusedLocations ? 'true' : undefined"
            :aria-describedby="locationsDescribedBy"
          />
          <FieldDescription :id="`${id}-locations-help`" class="text-xs/4">
            {{ words.locations.help }}
          </FieldDescription>
          <p v-if="tooMany" :id="`${id}-too-many`" role="alert" class="text-destructive text-sm">
            {{ words.locations.tooMany }}
          </p>
          <p v-if="refusal" :id="`${id}-refusal`" role="alert" class="text-destructive text-sm">
            <ShownText :text="refusal" />
          </p>
        </Field>
        <Field>
          <FieldLabel :for="`${id}-note`">
            {{ words.note }}
          </FieldLabel>
          <Textarea :id="`${id}-note`" v-model="note" rows="3" :maxlength="maxNote" class="field-sizing-fixed" />
          <Label v-if="mayNever && 'never' in words" :for="`${id}-never-expire`" class="cursor-pointer items-start gap-2.5 leading-5 font-normal">
            <Checkbox :id="`${id}-never-expire`" v-model="never" class="size-6" />
            <span class="pt-0.5">{{ words.never }}</span>
          </Label>
          <ExpiryNote v-if="'expires' in words" :words="words.expires" :never="neverWords" />
        </Field>
        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">
            {{ words.cancel }}
          </Button>
          <Button type="submit" :busy="busy" :disabled="tooMany">
            {{ words.record }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
