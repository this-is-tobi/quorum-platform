<script setup lang="ts">
import ProblemNotice from '~/components/ProblemNotice.vue'
import { FieldDescription } from '~/components/ui/field'
import { useLoad } from '~/composables/useLoad'
import { readExpiries } from '~/lib/expiries'
import { expiriesWhat } from '~/lib/words/settings'

/**
 * The line of a reason dialog that says after how many days a not exploitable judgement expires: the days the organization
 * set, read from the platform each time the dialog opens (the dialog's content is drawn only while it is open, and this is
 * a part of it). It says nothing while it reads, `Loading the expiries…` once the read has taken 300 ms, and, when the read
 * failed, the failure in the frame's error with a `Reload`. None of it stops the person from deciding: the platform gives
 * the decision the days of the time it is recorded.
 */
defineProps<{ words: (days: number) => string }>()
const expiries = useLoad(expiriesWhat, readExpiries)
</script>

<template>
  <ProblemNotice v-if="expiries.error.value" :message="expiries.words.value" @reload="expiries.reload()" />
  <FieldDescription v-else class="min-h-4 text-xs/4">
    {{ expiries.data.value === undefined ? expiries.words.value : words(expiries.data.value.notExploitableDays) }}
  </FieldDescription>
</template>
