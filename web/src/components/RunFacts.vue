<script setup lang="ts">
import type { Fact } from '~/lib/words/run'
import { useId } from 'vue'
import ShownText from '~/components/ShownText.vue'

/**
 * A part of a run's page that is a list of facts, under its heading beside them where the page is wide: each line a term
 * and what it holds, one item under another. A path is in the code's face, before its words or under them. Every word
 * is a result's or quorum's, so each is drawn through `ShownText`. With no line there is no part.
 */
defineProps<{ title: string, facts: Fact[] }>()

const id = useId()
</script>

<template>
  <section v-if="facts.length > 0" :aria-labelledby="id" class="grid gap-x-10 gap-y-2.5 min-[940px]:grid-cols-[200px_minmax(0,1fr)]">
    <h2 :id="id" class="qp-heading min-[940px]:pt-3.5">
      {{ title }}
    </h2>
    <dl class="min-w-0 border-t border-border">
      <div v-for="fact in facts" :key="fact.label" class="grid gap-x-6 gap-y-1 border-b border-border py-3.5 min-[940px]:grid-cols-[180px_minmax(0,1fr)]">
        <dt class="font-semibold">
          {{ fact.label }}
        </dt>
        <dd class="max-w-[72ch] min-w-0 wrap-anywhere">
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
