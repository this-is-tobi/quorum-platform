<script setup lang="ts">
import type { Ref } from 'vue'
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watchEffect } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import KeysDialog from '~/components/KeysDialog.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Select } from '~/components/ui/select'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '~/components/ui/tooltip'
import { useKeys } from '~/composables/useKeys'
import { contrasts, themes, usePreferences } from '~/composables/usePreferences'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { ApiProblem } from '~/lib/api'
import { shownText } from '~/lib/shown-text'
import { viewKeys } from '~/lib/words/keys'
import { failureWords } from '~/lib/words/problems'

/**
 * The app's frame (Decision 34): `quorum · <project> · <view>`, the links to the views
 * that exist, who is signed in with their role and `Sign out`, the theme and contrast
 * controls (Decision 32), the map of keys on `?`, and the page in its slot. When the
 * platform did not load, it says so in the page's place.
 */
interface Control {
  label: string
  value: string
  choices: readonly string[]
  choose: (value: string) => void
}

const route = useRoute()
const session = useSession()
const projects = useProjects()
const { theme, contrast } = usePreferences()

// A choice is one of the list, so what a select gives back is looked up in it, never cast to it.
function control<T extends string>(label: string, current: Ref<T>, choices: readonly T[]): Control {
  return {
    label,
    value: current.value,
    choices,
    choose(value) {
      const chosen = choices.find(choice => choice === value)
      if (chosen !== undefined) {
        current.value = chosen
      }
    },
  }
}

const controls = computed<Control[]>(() => [
  control('Theme', theme, themes),
  control('Contrast', contrast, contrasts),
])

const { say } = useToast()

function choose(picked: Control, value: string) {
  picked.choose(value)
  say(`${picked.label} is now ${value}.`)
}

const keysOpen = ref(false)
useKeys({ '?': () => { keysOpen.value = true } })

const me = session.me
const person = computed(() => me.value ? `${me.value.name} · ${me.value.role || 'no role'}` : '')

// The projects the person may read name the frame; a person with no role reads none.
watchEffect(() => {
  if (me.value?.role && projects.list.value === null) {
    void projects.load().catch(() => undefined)
  }
})

// The project a view is of, when its address names one, else the first, which the other views use until they choose.
const project = computed(() => projects.list.value?.find(candidate => candidate.slug === route.params.project) ?? projects.current.value)

// The footer says the keys of the view it frames.
const keys = computed(() => viewKeys(route.name))

const title = computed(() => ['quorum', me.value?.role ? project.value?.name : undefined, route.meta.view]
  .filter((part): part is string => part !== undefined && part !== '')
  .join(' · '))
watchEffect(() => {
  document.title = shownText(title.value)
})

// The views, in the frame's order: Admin is an admin's.
// A view of a project goes to the project the frame names, and has no link while there is none.
const links = computed(() => [
  { name: 'queue', label: 'Queue', shown: project.value !== undefined, to: { name: 'queue', params: { project: project.value?.slug ?? '' } } },
  { name: 'runs', label: 'Runs', shown: project.value !== undefined, to: { name: 'runs', params: { project: project.value?.slug ?? '' } } },
  { name: 'summary', label: 'Summary', shown: project.value !== undefined, to: { name: 'summary', params: { project: project.value?.slug ?? '' } } },
  { name: 'upload', label: 'Upload', shown: true, to: { name: 'upload' } },
  { name: 'admin', label: 'Admin', shown: me.value?.role === 'admin', to: { name: 'admin' } },
].filter(link => link.shown && me.value?.role))

// The header is sticky, so a row or a field a key brings into view must stop below it: the
// document's scroll padding is the header's height (Decision 36).
const header = useTemplateRef<HTMLElement>('header')
let watching: ResizeObserver | undefined
onMounted(() => {
  const element = header.value
  if (element && typeof ResizeObserver !== 'undefined') {
    watching = new ResizeObserver(() => {
      document.documentElement.style.setProperty('--qp-header', `${element.offsetHeight}px`)
    })
    watching.observe(element)
  }
})
onBeforeUnmount(() => watching?.disconnect())

// A sign-out that failed leaves the person signed in, and says why (PF88). One the platform answered 401 found
// the session over already: the router's handler has opened the sign-in page, and there is nothing to say.
async function signOut() {
  let target: string
  try {
    target = await session.signOut()
  } catch (error) {
    if (error instanceof ApiProblem && error.status === 401) {
      return
    }
    say(shownText(error instanceof ApiProblem
      ? `The platform did not sign you out: ${error.title} Try again.`
      : failureWords('The sign-out did not reach the platform', error)))
    return
  }
  window.location.assign(target)
}
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <header ref="header" class="sticky top-0 z-10 flex flex-wrap items-center gap-3 border-b border-border bg-card px-4 py-2">
      <span class="font-semibold"><ShownText :text="title" /></span>
      <nav v-if="links.length > 0" aria-label="Views" class="flex gap-3 text-sm">
        <RouterLink v-for="link in links" :key="link.name" :to="link.to" class="inline-flex min-h-6 items-center rounded px-1 underline-offset-4 hover:underline">
          {{ link.label }}
        </RouterLink>
      </nav>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <TooltipProvider :delay-duration="300">
          <Tooltip>
            <TooltipTrigger as-child>
              <button type="button" class="h-8 rounded-md border border-border px-2 text-sm text-muted-foreground">
                <ShownText v-if="me" :text="person" />
                <template v-else>
                  not signed in
                </template>
              </button>
            </TooltipTrigger>
            <TooltipContent>Your role decides what you can do here.</TooltipContent>
          </Tooltip>
        </TooltipProvider>
        <Button v-if="me" variant="outline" size="sm" @click="signOut">
          Sign out
        </Button>

        <Select
          v-for="picked in controls"
          :key="picked.label"
          :label="picked.label"
          :options="picked.choices"
          :model-value="picked.value"
          @update:model-value="choose(picked, $event)"
        />

        <Button variant="outline" size="sm" class="min-w-8" aria-keyshortcuts="?" @click="keysOpen = true">
          ?
        </Button>
      </div>
    </header>

    <main class="flex-1 px-4">
      <p v-if="session.failure.value" role="alert" class="mx-auto max-w-2xl py-8">
        <ShownText :text="session.failure.value" />
      </p>
      <slot v-else />
    </main>

    <footer class="border-t border-border px-4 py-2 text-sm text-muted-foreground">
      {{ keys }}
    </footer>
  </div>

  <KeysDialog v-model:open="keysOpen" />
</template>
