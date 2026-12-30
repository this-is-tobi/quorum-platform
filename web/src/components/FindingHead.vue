<script setup lang="ts">
import ShownText from '~/components/ShownText.vue'

/**
 * The claim of a finding on its sheet, under the cited line, between two rules in the colour of a judgement: the claim, as
 * the heading of the level the page gives it, then what the page puts under it. The heading takes the focus by script, and
 * the wires leave from it where no line is cited (`data-claim`). A finding's page and a blind label's draw it alike. The
 * claim is a result's text.
 */
defineProps<{
  level: 'h1' | 'h2'
  claimId: string
  claim: string
  /** A judgement a later version adds is drawn as undecided. */
  judgement: string
}>()

const rules: Record<string, string> = {
  undecided: 'border-(--qp-undecided)',
  true: 'border-(--qp-true)',
  'not-exploitable': 'border-(--qp-not-exploitable)',
  false: 'border-(--qp-false)',
}
</script>

<template>
  <div data-slot="finding-head" class="border-y-[1.5px] px-4.5 pt-4.5 pb-5.5 last:border-b-0 min-[58.75rem]:pt-5.5 min-[58.75rem]:pr-7.5 min-[58.75rem]:pb-6.5 min-[58.75rem]:pl-20.5" :class="rules[judgement] ?? rules.undecided">
    <component :is="level" :id="claimId" tabindex="-1" data-claim class="text-[1.3125rem]/[1.28] font-[640] tracking-[-0.012em] text-pretty wrap-anywhere font-stretch-[116%] min-[58.75rem]:text-[1.5625rem]">
      <ShownText :text="claim" />
    </component>
    <slot />
  </div>
</template>
