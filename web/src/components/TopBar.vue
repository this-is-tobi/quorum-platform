<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core'
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import BarNav from '~/components/BarNav.vue'
import BrandMark from '~/components/BrandMark.vue'
import PersonMenu from '~/components/PersonMenu.vue'
import ProjectSwitcher from '~/components/ProjectSwitcher.vue'
import { useProjects } from '~/composables/useProjects'
import { holdsRole, useSession } from '~/composables/useSession'
import { pagesAt } from '~/lib/nav'
import { productName } from '~/lib/words/shell'

/**
 * The bar at the top of every signed-in page (Decision 16): the brand, which leads to the projects page, then inside a project
 * a slash and the project's switcher, then the pages of where the address is, and the person's menu. It scrolls away with
 * the page. Under 940 px the pages are behind a button, after the person's menu. Under 560 px, and from 940 to 1,160 px
 * where the pages need the room, the brand shows its mark alone. A long project name is cut short before the pages give way.
 * A list of projects that did not load is a sentence and a button where the switcher was: they take a row of their own,
 * under the rest.
 */
const route = useRoute()
const session = useSession()
const projects = useProjects()
const narrow = useMediaQuery('(width < 58.75rem)')

const inside = computed(() => typeof route.params.project === 'string' ? route.params.project : undefined)
const failed = computed(() => projects.failure.value !== null)
const pages = computed(() => holdsRole(session.me.value)
  ? pagesAt(route, permission => session.can(permission, inside.value), session.me.value?.role === 'admin')
  : [])
const undecided = computed(() => projects.current.value?.counts?.undecided.count)
</script>

<template>
  <header class="bg-card border-b">
    <div class="mx-auto flex min-h-15 w-full max-w-316 items-center gap-x-6.5 px-8 py-2 max-[72.5rem]:gap-x-3.5 max-[58.75rem]:flex-wrap max-[58.75rem]:px-4.5" :class="failed && 'flex-wrap'">
      <RouterLink :to="{ name: 'projects' }" class="text-foreground inline-flex min-h-6 shrink-0 items-center gap-2.5 text-[1.0625rem] font-bold hover:no-underline">
        <BrandMark />
        <span class="max-[35rem]:sr-only min-[58.75rem]:max-[72.5rem]:sr-only">{{ productName }}</span>
      </RouterLink>
      <!-- It takes what the pages leave, and is cut short in it: never under its basis, so that a short name stays whole when the pages wrap. -->
      <div v-if="inside !== undefined" :class="failed ? 'order-last basis-full' : 'flex max-w-max min-w-0 shrink-0 grow basis-32 items-center gap-1.5 max-[35rem]:basis-28'">
        <span v-if="!failed" aria-hidden="true" class="text-input">/</span>
        <ProjectSwitcher />
      </div>
      <div class="ml-auto flex min-w-0 items-center gap-x-6.5 max-[72.5rem]:gap-x-3.5">
        <PersonMenu v-if="narrow" />
        <BarNav v-if="pages.length > 0" :items="pages" :undecided="undecided" :narrow="narrow" />
        <PersonMenu v-if="!narrow" />
      </div>
    </div>
  </header>
</template>
