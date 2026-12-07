<script setup lang="ts">
import { Menu, PanelLeft } from '@lucide/vue'
import { computed } from 'vue'
import { Button } from '~/components/ui/button'
import { useSidebar } from '~/components/ui/sidebar'
import { hideSidebar, openMenu, showSidebar } from '~/lib/words/shell'

/**
 * The header's button for the sidebar (Decision 16), inside its provider: it hides and shows the sidebar of a
 * wide screen, keeping the choice in this browser, and opens it as a sheet under 1,024 px. Its name says what
 * the next press does, and `aria-expanded` what the sidebar is now.
 */
const { isMobile, state, openMobile, toggleSidebar } = useSidebar()

const label = computed(() => isMobile.value ? openMenu : state.value === 'expanded' ? hideSidebar : showSidebar)
const expanded = computed(() => isMobile.value ? openMobile.value : state.value === 'expanded')
</script>

<template>
  <Button type="button" variant="ghost" size="icon-sm" :aria-label="label" :aria-expanded="expanded" @click="toggleSidebar">
    <Menu v-if="isMobile" aria-hidden="true" />
    <PanelLeft v-else aria-hidden="true" />
  </Button>
</template>
