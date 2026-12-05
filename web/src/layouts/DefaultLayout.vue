<script setup lang="ts">
import type { Ref } from 'vue'
import { computed, ref, watchEffect } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import KeysDialog from '~/components/KeysDialog.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Select } from '~/components/ui/select'
import { Toast } from '~/components/ui/toast'
import { Tooltip } from '~/components/ui/tooltip'
import { useKeys } from '~/composables/useKeys'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { contrasts, themes, useTheme } from '~/composables/useTheme'
import { shownText } from '~/lib/shown-text'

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
const router = useRouter()
const session = useSession()
const projects = useProjects()
const { theme, contrast } = useTheme()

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

const toast = ref({ open: false, text: '' })

function choose(picked: Control, value: string) {
  picked.choose(value)
  toast.value = { open: true, text: `${picked.label} is now ${value}.` }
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

const title = computed(() => ['quorum', me.value?.role ? projects.current.value?.name : undefined, route.meta.view]
  .filter((part): part is string => part !== undefined && part !== '')
  .join(' · '))
watchEffect(() => {
  document.title = shownText(title.value)
})

// The views that exist, in the frame's order: a link arrives with its page, and Admin is an admin's.
const links = computed(() => [
  { name: 'queue', label: 'Queue', shown: true },
  { name: 'runs', label: 'Runs', shown: true },
  { name: 'summary', label: 'Summary', shown: true },
  { name: 'upload', label: 'Upload', shown: true },
  { name: 'admin', label: 'Admin', shown: me.value?.role === 'admin' },
].filter(link => link.shown && me.value?.role && router.hasRoute(link.name)))

async function signOut() {
  window.location.assign(await session.signOut())
}
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <header class="sticky top-0 z-10 flex flex-wrap items-center gap-3 border-b border-border bg-surface px-4 py-2">
      <span class="font-semibold"><ShownText :text="title" /></span>
      <nav v-if="links.length > 0" aria-label="Views" class="flex gap-3 text-sm">
        <RouterLink v-for="link in links" :key="link.name" :to="{ name: link.name }" class="rounded px-1 underline-offset-4 hover:underline">
          {{ link.label }}
        </RouterLink>
      </nav>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <Tooltip text="Your role decides what you can do here.">
          <button type="button" class="h-8 rounded border border-border px-2 text-sm text-muted">
            <ShownText v-if="me" :text="person" />
            <template v-else>
              not signed in
            </template>
          </button>
        </Tooltip>
        <Button v-if="me" @click="signOut">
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

        <button
          type="button"
          class="h-8 min-w-8 rounded border border-border px-2 text-sm"
          aria-keyshortcuts="?"
          @click="keysOpen = true"
        >
          ?
        </button>
      </div>
    </header>

    <main class="flex-1 px-4">
      <p v-if="session.failure.value" role="alert" class="mx-auto max-w-2xl py-8">
        <ShownText :text="session.failure.value" />
      </p>
      <slot v-else />
    </main>

    <footer class="border-t border-border px-4 py-2 text-sm text-muted">
      ? shows the keys
    </footer>
  </div>

  <KeysDialog v-model:open="keysOpen" />
  <Toast v-model:open="toast.open" :text="toast.text" />
</template>
