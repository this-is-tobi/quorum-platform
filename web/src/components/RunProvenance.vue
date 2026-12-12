<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { provenanceLine, provenanceNote } from '~/lib/words/ci'

/**
 * What a CI run says of itself in the run's head: `from CI on <host>: <repository> · <workflow> · <event> · commit <7> · run <id>
 * attempt <n>`, and under it, muted, what the platform checked of it and what it did not. Every word is the CI's own, so each is
 * drawn through `ShownText`; a link is made only where `forge.ts` builds an address from the claims, so a host that is not
 * a host name or an address, or one that is missing, leaves the words and no link. A link is a navigation and nothing more: it leaves no referrer
 * and no opener, and shows the host in the line it is in.
 */
const props = defineProps<{ claims: components['schemas']['CIClaims'] }>()

const parts = computed(() => provenanceLine(props.claims))
</script>

<template>
  <div data-slot="run-provenance">
    <p class="mt-1 text-sm text-muted-foreground wrap-anywhere">
      <template v-for="(part, index) in parts" :key="index">
        <a v-if="part.href" :href="part.href" rel="noopener noreferrer" referrerpolicy="no-referrer" class="inline-flex min-h-6 items-center text-foreground underline underline-offset-3"><ShownText :text="part.text" /></a>
        <ShownText v-else :text="part.text" />
      </template>
    </p>
    <p class="text-xs/5 text-muted-foreground">
      {{ provenanceNote }}
    </p>
  </div>
</template>
