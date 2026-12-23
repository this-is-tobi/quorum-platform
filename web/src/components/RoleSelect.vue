<script setup lang="ts">
import type { Denied } from '~/lib/words/problems'
import type { RoleOption } from '~/lib/words/settings'
import { computed, nextTick, ref } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { NativeSelect, NativeSelectOption } from '~/components/ui/native-select'
import { useStepUp } from '~/composables/useStepUp'
import { ApiProblem } from '~/lib/api'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { roleNotSent, roleOptions } from '~/lib/words/settings'

/**
 * The select of a role, which asks for the one chosen at once: a person's in the organization, a person's or a team's on a
 * project. `give` asks the platform and throws what refuses it: the refusal is then said under the select, tied to it, and
 * the select shows the role the platform holds again and keeps the focus. A role is an act on access, so a person whose sign-in
 * is not recent is asked to confirm it is them first, and the select shows the role held meanwhile. A page of several names in `refused` the one
 * select that shows a refusal, so that choosing in another takes it away. `note` stands under the select, and describes it.
 */
const props = withDefaults(defineProps<{
  id: string
  /** The select's name, which says whose role it is and the one held. */
  label: string
  role: RoleOption['role']
  options?: readonly RoleOption[]
  give: (role: RoleOption['role']) => Promise<void>
  /** What a person whose role cannot give one is told. */
  denied: Denied
  note?: string
}>(), { options: () => roleOptions, note: '' })
const refused = defineModel<string>('refused', { default: '' })
const { before } = useStepUp()

const refusal = ref('')
const shown = computed(() => refused.value === props.id ? refusal.value : '')
// A select put back to the role held is a new element, since a native select keeps what a person chose.
const resets = ref(0)
const held = computed(() => props.options.find(option => option.role === props.role)?.word ?? props.role)
const describedBy = computed(() => [shown.value === '' ? '' : `${props.id}-refusal`, props.note === '' ? '' : `${props.id}-note`].filter(Boolean).join(' ') || undefined)

function choose(word: string) {
  const role = props.options.find(option => option.word === word)?.role
  if (role === undefined || role === props.role) {
    return
  }
  refused.value = ''
  if (!before(props.id, () => void ask(role))) {
    resets.value++
  }
}

async function ask(role: RoleOption['role']) {
  try {
    await props.give(role)
  } catch (error) {
    refusal.value = error instanceof ApiProblem ? problemTitle(error, props.denied) : failureWords(roleNotSent, error)
    refused.value = props.id
    resets.value++
    await nextTick()
    document.getElementById(props.id)?.focus()
  }
}
</script>

<template>
  <div class="flex min-w-0 flex-col items-end gap-1 sm:items-start">
    <NativeSelect
      :id="id"
      :key="resets"
      :model-value="held"
      :aria-label="label"
      :aria-describedby="describedBy"
      :aria-invalid="shown === '' ? undefined : true"
      class="h-7 py-0"
      @update:model-value="choose(String($event))"
    >
      <NativeSelectOption v-for="option in options" :key="option.word" :value="option.word">
        {{ option.word }}
      </NativeSelectOption>
    </NativeSelect>
    <p v-if="shown !== ''" :id="`${id}-refusal`" role="alert" class="text-destructive text-xs/4 whitespace-normal">
      <ShownText :text="shown" />
    </p>
    <p v-if="note !== ''" :id="`${id}-note`" class="text-muted-foreground text-xs/4 whitespace-normal max-sm:text-right">
      <ShownText :text="note" />
    </p>
  </div>
</template>
