<script setup lang="ts">
import type { Fact } from '~/lib/facts'
import { useId } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { shownText } from '~/lib/shown-text'
import { namelessLine } from '~/lib/words/values'

/**
 * A part of a page that is a list of facts, under its heading beside them where the page is wide: each line a term and what
 * it holds, one item under another; a line with no name shows no term and keeps one for a screen reader. A path is in the
 * code's face, before its words or under them. Every word is a result's, quorum's or the platform's, so each is drawn
 * through `ShownText`, and a term through `shownText`. With no line there is no part.
 */
defineProps<{ title: string, facts: Fact[] }>()

const id = useId()
</script>

<template>
  <section v-if="facts.length > 0" :aria-labelledby="id" class="grid gap-x-10 gap-y-2.5 min-[58.75rem]:grid-cols-[12.5rem_minmax(0,1fr)]">
    <h2 :id="id" class="qp-heading min-[58.75rem]:pt-3.5">
      {{ title }}
    </h2>
    <dl class="min-w-0 border-t border-border">
      <div v-for="fact in facts" :key="fact.label" class="grid gap-x-6 gap-y-1 border-b border-border py-3.5 min-[58.75rem]:grid-cols-[11.25rem_minmax(0,1fr)]">
        <dt v-if="fact.label" class="font-semibold wrap-anywhere">
          {{ shownText(fact.label) }}
        </dt>
        <!-- A group with no term is read as part of the term above it. -->
        <dt v-else class="sr-only">
          {{ namelessLine }}
        </dt>
        <dd class="max-w-[72ch] min-w-0 wrap-anywhere" :class="fact.label ? undefined : 'min-[58.75rem]:col-start-2'">
          <ul class="flex flex-col gap-2">
            <li v-for="(item, at) in fact.items" :key="at">
              <ShownText v-if="item.path" :text="item.path" class="font-mono text-sm" /><ShownText v-if="item.text" :text="item.text" />
              <ShownText v-if="item.under" :text="item.under" class="block font-mono text-sm text-muted-foreground" />
            </li>
          </ul>
        </dd>
      </div>
    </dl>
  </section>
</template>
