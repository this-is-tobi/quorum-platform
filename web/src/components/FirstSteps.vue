<script setup lang="ts">
import { computed } from 'vue'
import RunMark from '~/components/marks/RunMark.vue'
import ShownText from '~/components/ShownText.vue'
import { afterSlashes, repositoryLink } from '~/lib/repository'
import { firstRunWords, repositoryOn, stepsLabel } from '~/lib/words/first-run'

/**
 * The three steps to a first judgement, which the first run draws with the repository form in the first step, and the
 * dashboard of a project that no run has reached draws under its free seats, with the first step done. A step done
 * says `done`; the first step not done is the current one, which the numbers say to the eye and `aria-current` to the
 * rest. The default slot is the first step's body on the first run, which stays drawn, hidden, once a project is added:
 * what it holds may still be at work.
 */
const props = defineProps<{ added: boolean, project?: { repository: string, defaultBranch: string } }>()

const held = computed(() => {
  if (props.project === undefined) {
    return []
  }
  const link = repositoryLink(props.project.repository)
  return afterSlashes(repositoryOn(link ? `${link.host}/${link.path}` : props.project.repository, props.project.defaultBranch))
})

const current = computed(() => props.added ? 1 : 0)
function marker(index: number) {
  if (index === current.value) {
    return 'border-primary bg-primary text-primary-foreground'
  }
  return index < current.value ? 'border-input text-muted-foreground' : 'border-input'
}
const steps = computed(() => [
  { title: firstRunWords.add, done: props.added },
  { title: firstRunWords.send, done: false },
  { title: firstRunWords.read, done: false },
])
</script>

<template>
  <!-- On a dashboard the steps are a part of the page, under a heading; on the first run they are what the page asks. -->
  <section :aria-label="stepsLabel">
    <h2 v-if="project" class="qp-heading mb-3.5">
      {{ stepsLabel }}
    </h2>
    <div class="qp-sheet text-card-foreground">
      <ol class="px-4.5 py-1 cramped:px-2 sm:px-7 sm:py-2">
        <li
          v-for="(step, index) in steps"
          :key="step.title"
          :aria-current="index === current ? 'step' : undefined"
          class="grid grid-cols-[2.125rem_minmax(0,1fr)] gap-x-4.5 border-border py-5 not-first:border-t cramped:grid-cols-1 cramped:gap-y-3"
        >
          <span aria-hidden="true" class="grid size-8.5 place-items-center rounded-full border-2 font-[650] tabular-nums" :class="marker(index)">{{ index + 1 }}</span>
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-x-3.5 gap-y-1 pt-1">
              <component :is="project ? 'h3' : 'h2'" class="qp-heading">
                {{ step.title }}
              </component>
              <span v-if="step.done" class="text-muted-foreground inline-flex items-center gap-2 text-[0.9375rem] font-medium">
                <RunMark state="whole" />{{ firstRunWords.done }}
              </span>
            </div>
            <template v-if="index === 0">
              <p v-if="project" class="text-muted-foreground mt-0.5 wrap-anywhere">
                <template v-for="(part, at) in held" :key="at">
                  <ShownText :text="part" /><wbr v-if="at < held.length - 1">
                </template>
              </p>
              <div v-else :hidden="added">
                <slot />
              </div>
            </template>
            <p v-else-if="index === 1" class="text-muted-foreground mt-0.5">
              <template v-if="project">
                {{ firstRunWords.nextSeats }}
              </template>
              <template v-else>
                {{ firstRunWords.sendLine.before }}<code class="font-mono text-[0.8125rem] whitespace-nowrap">{{ firstRunWords.sendLine.code }}</code>{{ firstRunWords.sendLine.after }}
              </template>
            </p>
            <p v-else class="text-muted-foreground mt-0.5">
              {{ firstRunWords.readLine }}
            </p>
          </div>
        </li>
      </ol>
    </div>
  </section>
</template>
