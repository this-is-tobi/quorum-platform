<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { provenanceLines } from '~/lib/words/ci'

/**
 * What a CI run says of itself, in the first of the run page's boxes: the repository and the workflow, the event and the
 * commit, then the run, its attempt and the host. Every word is the CI's own, so each is drawn through `ShownText`; a link
 * is made only where `forge.ts` builds an address from the claims, so a host that is not a host name or an address, or one
 * that is missing, leaves the words and no link. A link is a navigation and nothing more: it leaves no referrer and no
 * opener, and shows the host in the box it is in. It is a target of 24 px by the room above and under it, and no box
 * of its own, so that a long name breaks with the comma that follows it. What the platform checked of the claims is the
 * page's to say.
 */
const props = defineProps<{ claims: components['schemas']['CIClaims'] }>()

const lines = computed(() => provenanceLines(props.claims))
</script>

<template>
  <div data-slot="run-provenance" class="leading-6 wrap-anywhere">
    <p v-for="(line, at) in lines" :key="at">
      <template v-for="(part, index) in line" :key="index">
        <a v-if="part.href" :href="part.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="py-1.25 font-semibold underline underline-offset-3"><ShownText :text="part.text" /></a>
        <ShownText v-else :text="part.text" />
      </template>
    </p>
  </div>
</template>
