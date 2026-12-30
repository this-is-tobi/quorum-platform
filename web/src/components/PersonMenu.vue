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
import { announce, comfortableLabel, compactLabel, contrastLabel, darkLabel, densityLabel, identityLine, lightLabel, localSignIn, moreLabel, platformVersion, readsQuorum, rolesOnProjects, signOutLabel, standardLabel, systemLabel, themeLabel } from '~/lib/words/shell'

/**
 * The person's menu (Decision 16): an avatar of their initials and their name, which opens their name and how
 * they signed in, the three display choices a person makes for themselves (theme, contrast, density), each
 * kept in this browser and applied at once, `Sign out`, and two quiet lines that are no entries: the releases of
 * quorum the platform reads, and the platform's own version. A choice is told to a screen reader in the app's
 * polite live region; a sighted person sees the change itself, so no toast opens.
 */
const session = useSession()
const preferences = usePreferences()
const announcer = useAnnouncer()

const me = session.me
const config = session.config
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
const versionId = useId()

const { signOut } = useSignOut()
</script>

<template>
  <DropdownMenu v-if="me" :modal="false">
    <DropdownMenuTrigger as-child>
      <button type="button" class="hover:bg-accent data-[state=open]:bg-accent text-muted-foreground flex h-9 shrink-0 items-center gap-2 rounded-full pr-2 pl-1.5 text-sm font-medium">
        <span aria-hidden="true" class="bg-muted text-foreground grid size-6 shrink-0 place-items-center rounded-full border text-xs/4 font-semibold">{{ initials(name) }}</span>
        <ShownText :text="name" class="sr-only sm:not-sr-only max-w-48 truncate" />
        <ChevronDown class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
      </button>
    </DropdownMenuTrigger>
    <!-- A screen reader's arrow keys pass by plain text in a menu: the menu says the two version lines itself. -->
    <DropdownMenuContent align="end" class="min-w-60 cramped:min-w-0" :aria-describedby="config ? versionId : undefined">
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
      <DropdownMenuItem class="text-sm" @select="signOut">
        <LogOut aria-hidden="true" />
        {{ signOutLabel }}
      </DropdownMenuItem>
      <template v-if="config">
        <DropdownMenuSeparator />
        <DropdownMenuLabel :id="versionId" class="text-muted-foreground grid text-xs/4 font-normal">
          <ShownText :text="readsQuorum(config.quorum.first, config.quorum.last)" />
          <ShownText :text="platformVersion(config.version)" />
        </DropdownMenuLabel>
      </template>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
