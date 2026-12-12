<script setup lang="ts">
import { CircleCheck } from '@lucide/vue'
import { computed } from 'vue'
import { firstRunWords, stepsLabel } from '~/lib/words/first-run'

/**
 * The card of three steps to a first triage (the design's 5.11), which the first run draws with the repository form in
 * the first step and a project's dashboard draws while its organization's only project has no run read. A step done
 * says `Done`; the first step not done is the current one, which the markers say to the eye and `aria-current` to the rest.
 * The default slot is the first step's body, which stays drawn, hidden, once a project is added: what it holds may still be at work.
 * The `send` slot is what follows the second step's line (the dashboard's `Upload a result`). The line names the step to
 * CI only where `mayAddCi` says the person may add it, as the dashboard's empty state does.
 */
const props = defineProps<{ added: boolean, sent?: boolean, mayAddCi: boolean }>()

const steps = computed(() => [
  { title: firstRunWords.add, line: undefined, done: props.added },
  { title: firstRunWords.send, line: firstRunWords.sendLine(props.mayAddCi), done: props.sent === true },
  { title: firstRunWords.read, line: firstRunWords.readLine, done: false },
])
const current = computed(() => !props.added ? 0 : props.sent ? 2 : 1)
const marker = (index: number) => index === current.value ? 'bg-primary text-primary-foreground border-primary' : index < current.value ? 'bg-muted border-transparent' : 'bg-card'
</script>

<template>
  <section :aria-label="stepsLabel" class="bg-card text-card-foreground rounded-xl border shadow-xs">
    <ol class="divide-y">
      <li
        v-for="(step, index) in steps"
        :key="step.title"
        :aria-current="index === current ? 'step' : undefined"
        class="grid grid-cols-[2rem_minmax(0,1fr)] gap-3 px-4 py-5 sm:gap-4 sm:p-6"
      >
        <span aria-hidden="true" class="grid size-8 place-items-center rounded-full border font-semibold tabular-nums" :class="marker(index)">{{ index + 1 }}</span>
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-x-2.5">
            <h2 class="text-base/6 font-semibold">
              {{ step.title }}
            </h2>
            <span v-if="step.done" class="text-muted-foreground inline-flex items-center gap-1 text-sm font-medium">
              <CircleCheck class="size-4" aria-hidden="true" />{{ firstRunWords.done }}
            </span>
          </div>
          <p v-if="step.line" class="text-muted-foreground mt-0.5">
            <template v-if="typeof step.line === 'string'">
              {{ step.line }}
            </template>
            <template v-else>
              {{ step.line.before }}<code class="font-mono text-[13px]">{{ step.line.code }}</code>{{ step.line.after }}
            </template>
          </p>
          <div v-else-if="index === 0" :hidden="added">
            <slot />
          </div>
          <div v-if="index === 1 && $slots.send" class="mt-3">
            <slot name="send" />
          </div>
        </div>
      </li>
    </ol>
  </section>
</template>
