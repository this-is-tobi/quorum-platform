<script setup lang="ts">
import type { Contrast, Theme } from '~/composables/useTheme'
import { computed, ref } from 'vue'
import KeysDialog from '~/components/KeysDialog.vue'
import { Select } from '~/components/ui/select'
import { Toast } from '~/components/ui/toast'
import { Tooltip } from '~/components/ui/tooltip'
import { useKeys } from '~/composables/useKeys'
import { useTheme } from '~/composables/useTheme'

/**
 * The app's frame: the platform's name, the role, the theme and contrast
 * controls (Decision 32), the map of keys on `?`, and the page in its slot.
 */
interface Control {
  label: string
  value: string
  choices: readonly string[]
  choose: (value: string) => void
}

const { theme, contrast } = useTheme()
const controls = computed<Control[]>(() => [
  { label: 'Theme', value: theme.value, choices: ['system', 'light', 'dark'], choose: (value) => { theme.value = value as Theme } },
  { label: 'Contrast', value: contrast.value, choices: ['standard', 'more'], choose: (value) => { contrast.value = value as Contrast } },
])

const toast = ref({ open: false, text: '' })

function choose(control: Control, value: string) {
  control.choose(value)
  toast.value = { open: true, text: `${control.label} is now ${value}.` }
}

const keysOpen = ref(false)
useKeys({ '?': () => { keysOpen.value = true } })
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <header class="sticky top-0 z-10 flex flex-wrap items-center gap-3 border-b border-border bg-surface px-4 py-2">
      <span class="font-semibold">quorum-platform</span>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <Tooltip text="Your role decides what you can do here.">
          <button type="button" class="h-8 rounded border border-border px-2 text-sm text-muted">
            not signed in
          </button>
        </Tooltip>

        <Select
          v-for="control in controls"
          :key="control.label"
          :label="control.label"
          :options="control.choices"
          :model-value="control.value"
          @update:model-value="choose(control, $event)"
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
      <slot />
    </main>

    <footer class="border-t border-border px-4 py-2 text-sm text-muted">
      ? shows the keys
    </footer>
  </div>

  <KeysDialog v-model:open="keysOpen" />
  <Toast v-model:open="toast.open" :text="toast.text" />
</template>
