<script setup lang="ts">
import type { Expiries } from '~/lib/expiries'
import ProblemNotice from '~/components/ProblemNotice.vue'
import { FieldDescription } from '~/components/ui/field'
import { useLoad } from '~/composables/useLoad'
import { readExpiries } from '~/lib/expiries'
import { expiriesWhat } from '~/lib/words/settings'

/**
 * The line of a dialog that says after how many days a decision expires: the days the organization set for it, a not exploitable
 * judgement's or, by `field`, a suppression's, read from the platform each time the dialog opens (the dialog's content is drawn
 * only while it is open, and this is a part of it). It says nothing while it reads, `Loading the expiries…` once the read has
 * taken 300 ms, in a status region, and, when the read failed, the failure in the frame's error with a `Reload`. None of it stops
 * the person from deciding: the platform gives the decision the days of the time it is recorded. While `never` says something, the
 * decision never expires and its words are all the line says, whatever the read did: no date is drawn that the decision will not have.
 */
const { field = 'notExploitableDays', never = '' } = defineProps<{ words: (days: number) => string, field?: keyof Expiries, never?: string }>()
const expiries = useLoad(expiriesWhat, readExpiries)
</script>

<template>
  <FieldDescription v-if="never !== ''" class="min-h-4 text-xs/4">
    {{ never }}
  </FieldDescription>
  <ProblemNotice v-else-if="expiries.error.value" :message="expiries.words.value" @reload="expiries.reload()" />
  <FieldDescription v-else class="min-h-4 text-xs/4">
    <template v-if="expiries.data.value !== undefined">
      {{ words(expiries.data.value[field]) }}
    </template>
    <span v-else role="status">{{ expiries.words.value }}</span>
  </FieldDescription>
</template>
