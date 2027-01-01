<script setup lang="ts">
import type { DecidedFirst, Draft } from '~/lib/decision'
import { computed, nextTick, ref, useId, watch } from 'vue'
import CheckRow from '~/components/CheckRow.vue'
import ChoiceRow from '~/components/ChoiceRow.vue'
import DecidedFirstNotice from '~/components/DecidedFirstNotice.vue'
import ExpiryNote from '~/components/ExpiryNote.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Field, FieldLabel, FieldLegend, FieldSet } from '~/components/ui/field'
import { RadioGroup } from '~/components/ui/radio-group'
import { Textarea } from '~/components/ui/textarea'
import { useSession } from '~/composables/useSession'
import { maxNote, offersOver } from '~/lib/decision'
import { decidedFirstWords } from '~/lib/words/judgement'
import { suppressDialog as words } from '~/lib/words/suppression'
import { localDate } from '~/lib/words/values'

/**
 * The dialog of a suppression (the design's 5.5), which a finding's page loads when a person first asks to suppress: what a
 * suppression hides, the date the organization's days end on (`ExpiryNote`, read each time the dialog opens: none of it stops
 * the person from suppressing while it loads or when it did not), which reads `It never expires.` in its place while the admin's
 * checkbox for a suppression that never expires is checked, the `Re-check` that lifts it before then, `When its row changes` by
 * default, and a note. It records nothing and closes by itself on nothing: the page that asked records the decision and closes
 * it once it is recorded, so that a refusal stays here, under the re-checks it is about. A suppression that never expires and has
 * no re-check is refused here with the platform's words and the focus on the re-checks, before anything is asked of it. Where
 * the focus goes when it closes is the page's to say (`closeAutoFocus`).
 */
const props = defineProps<{
  /** The finding's project, whose admin may choose that it never expires. */
  project?: string
  /** The finding's number, for the title. */
  number: number
  /** Whether a decision is being recorded: the dialog waits. */
  busy?: boolean
  /** Why the platform refused the decision, in its own words. */
  refusal?: string
  /** What someone else decided first: it stands over the button, which records over it. */
  decidedFirst?: DecidedFirst
}>()
const emit = defineEmits<{ record: [draft: Draft], closeAutoFocus: [event: Event] }>()
const open = defineModel<boolean>('open', { default: false })

const { can } = useSession()
const mayNever = computed(() => can('settings.write', props.project))
const id = useId()
const recheck = ref<'row' | 'file' | 'date'>('row')
const never = ref(false)
const note = ref('')
const unrechecked = ref(false)

const refused = computed(() => unrechecked.value || (props.refusal ?? '') !== '')
const describedBy = computed(() => [unrechecked.value ? `${id}-never` : '', (props.refusal ?? '') !== '' ? `${id}-refusal` : ''].filter(part => part !== '').join(' '))

const until = (days: number) => words.until(localDate(new Date(Date.now() + days * 86_400_000)), days)

watch(open, (now) => {
  if (now) {
    recheck.value = 'row'
    never.value = false
    note.value = ''
    unrechecked.value = false
  }
})
watch([recheck, never], () => {
  unrechecked.value = false
})

function chooseRecheck(next: unknown) {
  const offered = words.rechecks.options.find(option => option.value === next)
  if (offered !== undefined) {
    recheck.value = offered.value
  }
}

// The refusal, the platform's or this dialog's, is said under the re-checks: the focus is on the one chosen.
function focusRechecks() {
  void nextTick(() => document.getElementById(`${id}-${recheck.value}`)?.focus())
}
watch(() => props.refusal, (now) => {
  if ((now ?? '') !== '') {
    focusRechecks()
  }
})

function record() {
  if (props.busy) {
    return
  }
  if (never.value && recheck.value === 'date') {
    unrechecked.value = true
    focusRechecks()
    return
  }
  emit('record', {
    axis: 'suppression',
    value: 'suppressed',
    ...(recheck.value === 'date' ? {} : { recheck: recheck.value }),
    ...(never.value ? { never: true } : {}),
    note: note.value,
  })
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent :aria-describedby="`${id}-what`" @close-auto-focus="emit('closeAutoFocus', $event)">
      <DialogHeader>
        <DialogTitle>{{ words.title(number) }}</DialogTitle>
        <DialogDescription :id="`${id}-what`">
          {{ words.what }}
        </DialogDescription>
      </DialogHeader>
      <form class="grid gap-4" @submit.prevent="record">
        <ExpiryNote field="suppressionDays" :words="until" :never="never ? words.neverExpires : ''" />
        <FieldSet class="gap-2">
          <FieldLegend :id="`${id}-legend`" variant="label" class="mb-2 font-semibold data-[variant=label]:text-[0.9375rem]">
            {{ words.rechecks.legend }}
          </FieldLegend>
          <RadioGroup :model-value="recheck" :aria-labelledby="`${id}-legend`" class="gap-2" :aria-invalid="refused ? 'true' : undefined" :aria-describedby="describedBy || undefined" @update:model-value="chooseRecheck">
            <ChoiceRow v-for="option in words.rechecks.options" :id="`${id}-${option.value}`" :key="option.value" :value="option.value">
              {{ option.words }}
            </ChoiceRow>
          </RadioGroup>
          <p v-if="unrechecked" :id="`${id}-never`" role="alert" class="text-destructive text-sm">
            {{ words.neverNeedsRecheck }}
          </p>
          <p v-if="refusal" :id="`${id}-refusal`" role="alert" class="text-destructive text-sm">
            <ShownText :text="refusal" />
          </p>
        </FieldSet>
        <CheckRow v-if="mayNever" :id="`${id}-never-expire`" v-model="never">
          {{ words.never }}
        </CheckRow>
        <Field class="gap-1.5">
          <FieldLabel :for="`${id}-note`">
            {{ words.note }}
          </FieldLabel>
          <Textarea :id="`${id}-note`" v-model="note" rows="2" :maxlength="maxNote" class="field-sizing-fixed min-h-16.5" />
        </Field>
        <DecidedFirstNotice v-if="decidedFirst" :first="decidedFirst" />
        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">
            {{ words.cancel }}
          </Button>
          <Button type="submit" :busy="busy">
            {{ offersOver(decidedFirst) ? decidedFirstWords.record : words.record }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
