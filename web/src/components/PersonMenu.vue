<script setup lang="ts">
import type { Contrast, Density, Theme } from '~/composables/usePreferences'
import { ChevronDown, LogOut } from '@lucide/vue'
import { computed, useId } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuSeparator, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { contrasts, densities, themes, usePreferences } from '~/composables/usePreferences'
import { useSession } from '~/composables/useSession'
import { useSignOut } from '~/composables/useSignOut'
import { initials } from '~/lib/initials'
import { announce, comfortableLabel, compactLabel, contrastLabel, darkLabel, densityLabel, identityLine, lightLabel, localSignIn, moreLabel, rolesOnProjects, signOutLabel, standardLabel, systemLabel, themeLabel } from '~/lib/words/shell'

/**
 * The person's menu (Decision 16): an avatar of their initials and their name, which opens their name and how
 * they signed in, the three display choices a person makes for themselves (theme, contrast, density), each
 * kept in this browser and applied at once, and `Sign out`. A choice is told to a screen reader in the app's
 * polite live region; a sighted person sees the change itself, so no toast opens.
 */
const session = useSession()
const preferences = usePreferences()
const announcer = useAnnouncer()

const me = session.me
const name = computed(() => me.value?.name ?? '')
const signedInWith = computed(() => me.value?.mode === 'local' ? localSignIn : identityLine(me.value?.issuerHost ?? '', me.value?.role || rolesOnProjects(me.value?.projects ?? 0)))

interface Control<T extends string> {
  label: string
  choices: readonly { value: T, label: string }[]
  current: T
  choose: (value: unknown) => void
}

// A choice is one of the list, so what a menu gives back is looked up in it, never cast to it.
function control<T extends string>(label: string, choices: readonly { value: T, label: string }[], current: T, set: (value: T) => void): Control<T> {
  return {
    label,
    choices,
    current,
    choose(value) {
      const chosen = typeof value === 'string' ? choices.find(choice => choice.value === value) : undefined
      if (chosen !== undefined) {
        set(chosen.value)
        announcer.say(announce(label, chosen.label))
      }
    },
  }
}

const themeLabels: Record<Theme, string> = { system: systemLabel, light: lightLabel, dark: darkLabel }
const contrastLabels: Record<Contrast, string> = { standard: standardLabel, more: moreLabel }
const densityLabels: Record<Density, string> = { comfortable: comfortableLabel, compact: compactLabel }

const controls = computed(() => [
  control(themeLabel, themes.map(value => ({ value, label: themeLabels[value] })), preferences.theme.value, (value) => { preferences.theme.value = value }),
  control(contrastLabel, contrasts.map(value => ({ value, label: contrastLabels[value] })), preferences.contrast.value, (value) => { preferences.contrast.value = value }),
  control(densityLabel, densities.map(value => ({ value, label: densityLabels[value] })), preferences.density.value, (value) => { preferences.density.value = value }),
])

const ids = [useId(), useId(), useId()]

const { signOut } = useSignOut()
</script>

<template>
  <DropdownMenu v-if="me" :modal="false">
    <DropdownMenuTrigger as-child>
      <button type="button" class="hover:bg-accent data-[state=open]:bg-accent flex h-8 items-center gap-2 rounded-md pr-2 pl-1 text-sm font-medium">
        <span aria-hidden="true" class="bg-muted text-foreground grid size-6 shrink-0 place-items-center rounded-full border text-xs/4 font-semibold">{{ initials(name) }}</span>
        <ShownText :text="name" class="sr-only sm:not-sr-only max-w-48 truncate" />
        <ChevronDown class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
      </button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="min-w-60">
      <DropdownMenuLabel class="grid">
        <ShownText :text="name" />
        <ShownText :text="signedInWith" class="text-muted-foreground text-xs/4 font-normal" />
      </DropdownMenuLabel>
      <template v-for="(group, index) in controls" :key="group.label">
        <DropdownMenuSeparator />
        <DropdownMenuLabel :id="ids[index]" class="text-muted-foreground pb-0.5 text-xs/4">
          {{ group.label }}
        </DropdownMenuLabel>
        <DropdownMenuRadioGroup :model-value="group.current" :aria-labelledby="ids[index]" @update:model-value="group.choose">
          <DropdownMenuRadioItem v-for="choice in group.choices" :key="choice.value" :value="choice.value">
            {{ choice.label }}
          </DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </template>
      <DropdownMenuSeparator />
      <DropdownMenuItem @select="signOut">
        <LogOut aria-hidden="true" />
        {{ signOutLabel }}
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
