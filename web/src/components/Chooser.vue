<script setup lang="ts">
import type { Draft } from '~/lib/decision'
import { computed, nextTick, ref, useId, useTemplateRef, watch } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Field, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { Popover } from '~/components/ui/popover'
import { cn } from '~/lib/cn'
import { locationsOf } from '~/lib/decision'
import { isTyping } from '~/lib/keys'

/**
 * The chooser of a judgement that needs its reason (Decision 33): `f` asks why a finding is false,
 * `n` why it is not exploitable. Its keys act only while it is open: a letter picks the reason, a
 * checked elsewhere one asks where the code is, one place a line, and Enter records it with the note,
 * which is optional. Escape cancels. A key typed in the locations or in the note is that field's.
 */
const props = defineProps<{
  kind: 'false' | 'not-exploitable'
  /** Whether a decision is being recorded: the chooser waits. */
  busy: boolean
  /** Why the platform refused the decision, in its own words, to show where the person is looking. */
  refusal: string
  disabled?: boolean
  class?: string
  /** Where the focus goes when the chooser closes, in place of its button. */
  restoreFocus?: () => void
}>()

const emit = defineEmits<{ choose: [draft: Draft] }>()
const open = defineModel<boolean>('open', { default: false })

interface Reason { key: string, value: string, words: string }

const choosers = {
  false: {
    title: 'Why false?',
    trigger: 'false',
    key: 'f',
    reasons: [
      { key: 'w', value: 'wrong-claim', words: 'wrong claim: the code does not do what the claim says' },
      { key: 'c', value: 'checked-elsewhere', words: 'checked elsewhere: code the voters were not shown refutes it' },
    ] satisfies Reason[],
  },
  'not-exploitable': {
    title: 'Why not exploitable?',
    trigger: 'not exploitable',
    key: 'n',
    reasons: [
      { key: 'p', value: 'not-in-execute-path', words: 'not in the execute path' },
      { key: 'c', value: 'not-controllable', words: 'not controllable' },
      { key: 'm', value: 'mitigated', words: 'mitigated' },
    ] satisfies Reason[],
  },
} as const

const chooser = computed(() => choosers[props.kind])
const reason = ref('')
const locations = ref('')
const note = ref('')
const titleId = useId()
const locationsField = useTemplateRef<HTMLTextAreaElement>('locationsField')
const asksLocations = computed(() => reason.value === 'checked-elsewhere')

watch(open, (now) => {
  if (now) {
    reason.value = ''
    locations.value = ''
    note.value = ''
  }
})

async function pick(value: string) {
  reason.value = value
  if (value === 'checked-elsewhere') {
    await nextTick()
    locationsField.value?.focus()
  }
}

function record() {
  if (reason.value === '' || props.busy) {
    return
  }
  emit('choose', {
    axis: 'judgement',
    value: props.kind,
    reason: reason.value,
    ...(asksLocations.value ? { locations: locationsOf(locations.value) } : {}),
    note: note.value,
  })
}

// The keys of an open chooser. A letter typed in a field is the field's, and Enter on a button
// is the button's own click.
function onKeys(event: KeyboardEvent) {
  if (event.ctrlKey || event.metaKey || event.altKey || isTyping(event.target)) {
    return
  }
  const picked = chooser.value.reasons.find(candidate => candidate.key === event.key)
  if (picked) {
    event.preventDefault()
    void pick(picked.value)
  } else if (event.key === 'Enter' && !(event.target instanceof HTMLButtonElement)) {
    event.preventDefault()
    record()
  }
}
</script>

<template>
  <Popover v-model:open="open" :label="chooser.title" :class="props.class" :restore-focus="props.restoreFocus" @keydown="onKeys">
    <template #trigger>
      <Button variant="outline" :disabled="props.disabled" :aria-keyshortcuts="chooser.key">
        {{ chooser.key }}&nbsp;{{ chooser.trigger }}
      </Button>
    </template>

    <h2 :id="titleId" class="font-semibold">
      {{ chooser.title }}
    </h2>
    <div role="group" :aria-labelledby="titleId" class="mt-2 flex flex-col gap-1">
      <button
        v-for="option in chooser.reasons"
        :key="option.value"
        type="button"
        :aria-pressed="reason === option.value"
        :aria-keyshortcuts="option.key"
        :class="cn('flex min-h-8 items-baseline gap-2 rounded-md border px-2 py-1 text-left text-sm', reason === option.value ? 'border-link bg-selected' : 'border-border')"
        @click="pick(option.value)"
      >
        <kbd class="font-mono" aria-hidden="true">{{ option.key }}</kbd>
        <span>{{ option.words }}</span>
      </button>
    </div>

    <div v-if="asksLocations && props.kind === 'false'" class="mt-3 flex flex-col gap-1">
      <label :for="`${titleId}-locations`" class="text-sm text-muted-foreground">Where is that code? One location a line: path:start-end (at most 16).</label>
      <textarea
        :id="`${titleId}-locations`"
        ref="locationsField"
        v-model="locations"
        rows="3"
        spellcheck="false"
        class="rounded-md border border-input bg-background px-2 py-1 font-mono text-sm text-foreground"
      />
    </div>

    <div class="mt-3">
      <Field>
        <FieldLabel :for="`${titleId}-note`">
          Note (optional)
        </FieldLabel>
        <Input :id="`${titleId}-note`" v-model="note" autocomplete="off" @keydown.enter.prevent="record" />
      </Field>
    </div>
    <p class="mt-2 text-sm text-muted-foreground">
      Enter records it · Escape cancels
    </p>
    <p v-if="props.refusal" role="alert" class="mt-2 text-sm">
      <ShownText :text="props.refusal" />
    </p>
    <div class="mt-3">
      <Button :disabled="reason === '' || props.busy" @click="record">
        Record
      </Button>
    </div>
  </Popover>
</template>
