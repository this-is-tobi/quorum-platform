<script setup lang="ts">
import type { Draft } from '~/lib/decision'
import type { whyFalse, whyNotExploitable } from '~/lib/words/judgement'
import { computed, ref, useId, watch } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Field, FieldDescription, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { Label } from '~/components/ui/label'
import { RadioGroup, RadioGroupItem } from '~/components/ui/radio-group'
import { Textarea } from '~/components/ui/textarea'
import { locationsOf } from '~/lib/decision'
import { batchTitle } from '~/lib/words/queue'

/**
 * The dialog of a judgement that needs its reason (the design's 5.5), which `WhyFalseDialog` and `WhyNotExploitableDialog`
 * word: a required radio group, a note, and for checked elsewhere the places of the code, one a line and at most 16: a
 * seventeenth stays as it was typed and is refused under the field, which cannot be recorded until 16 or fewer remain.
 * It records nothing and closes by itself on nothing: the page that asked records the decision, and closes it once it is
 * recorded, so that a refusal stays here, under its field: the places' when the dialog asks for them, else the reasons'
 * (the field is marked invalid and names the refusal). For a batch, `count` puts the findings it decides in the title.
 * Where the focus goes when it closes is the page's to say (`closeAutoFocus`) when what opened it is gone.
 */
const props = defineProps<{
  value: 'false' | 'not-exploitable'
  words: typeof whyFalse | typeof whyNotExploitable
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
const id = useId()
const reason = ref('')
const locations = ref('')
const note = ref('')

const title = computed(() => props.count === undefined ? props.words.title : batchTitle(props.words.title, props.count))
const asksLocations = computed(() => 'locations' in props.words && reason.value === 'checked-elsewhere')
const tooMany = computed(() => asksLocations.value && locationsOf(locations.value).length > maxLocations)
// The refusal belongs to the field the person last filled in the dialog: the places' when it asks for them, else the reasons'.
const refusedReasons = computed(() => (props.refusal ?? '') !== '' && !asksLocations.value)
const refusedLocations = computed(() => tooMany.value || ((props.refusal ?? '') !== '' && asksLocations.value))
const locationsDescribedBy = computed(() => [`${id}-locations-help`, tooMany.value ? `${id}-too-many` : '', asksLocations.value && props.refusal ? `${id}-refusal` : ''].filter(part => part !== '').join(' '))

watch(open, (now) => {
  if (now) {
    reason.value = ''
    locations.value = ''
    note.value = ''
  }
})

function record() {
  if (reason.value === '' || props.busy || tooMany.value) {
    return
  }
  emit('record', {
    axis: 'judgement',
    value: props.value,
    reason: reason.value,
    ...(asksLocations.value ? { locations: locationsOf(locations.value) } : {}),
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
        <RadioGroup v-model="reason" required :aria-label="words.title" class="gap-2" :aria-invalid="refusedReasons ? 'true' : undefined" :aria-describedby="refusedReasons ? `${id}-refusal` : undefined">
          <div v-for="option in words.reasons" :key="option.value" class="flex items-start gap-2">
            <RadioGroupItem :id="`${id}-${option.value}`" :value="option.value" class="size-6" />
            <Label :for="`${id}-${option.value}`" class="pt-0.5 leading-5 font-normal">
              {{ option.words }}
            </Label>
          </div>
        </RadioGroup>
        <p v-if="refusedReasons" :id="`${id}-refusal`" role="alert" class="text-destructive text-sm">
          <ShownText :text="refusal ?? ''" />
        </p>
        <Field v-if="'locations' in words && asksLocations">
          <FieldLabel :for="`${id}-locations`">
            {{ words.locations.label }}
          </FieldLabel>
          <Textarea
            :id="`${id}-locations`"
            v-model="locations"
            rows="3"
            spellcheck="false"
            class="font-mono"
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
          <Input :id="`${id}-note`" v-model="note" autocomplete="off" />
          <FieldDescription v-if="'expires' in words" class="text-xs/4">
            {{ words.expires }}
          </FieldDescription>
        </Field>
        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">
            {{ words.cancel }}
          </Button>
          <Button type="submit" :disabled="reason === '' || busy || tooMany">
            {{ words.record }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
