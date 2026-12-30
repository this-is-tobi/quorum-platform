<script setup lang="ts">
import type { NavItem } from '~/lib/nav'
import { createReusableTemplate } from '@vueuse/core'
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { Button } from '~/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '~/components/ui/popover'
import { cn } from '~/lib/cn'
import { itemOf } from '~/lib/nav'
import { mainNavLabel, menuLabel, undecidedHidden } from '~/lib/words/shell'
import { count } from '~/lib/words/values'

/**
 * The bar's pages: words, the current one in a filled pill, with the project's undecided findings after `Findings`. Under
 * 940 px they are behind a `Menu` button, in a popover that a page chosen or `escape` closes. A background is painted over
 * under forced colours, so the current page's pill is told there by the colour of its edge.
 */
const props = defineProps<{ items: readonly NavItem[], undecided?: number, narrow: boolean }>()

const route = useRoute()
const open = ref(false)
// The same list in the bar and in the popover.
const [DefineNav, ReuseNav] = createReusableTemplate()

const current = computed(() => itemOf(route.name))
function to(item: NavItem) {
  return item.scope === 'project' ? { name: item.name, params: { project: route.params.project } } : { name: item.name }
}

function linkClass(item: NavItem) {
  return cn(
    'block rounded-full border-[1.5px] border-transparent font-medium whitespace-nowrap hover:no-underline',
    props.narrow ? 'px-[0.78125rem] py-[0.53125rem]' : 'px-[0.65625rem] py-[0.34375rem]',
    item.name === current.value
      ? 'bg-foreground text-card font-semibold forced-colors:border-[Highlight]'
      : 'text-muted-foreground hover:text-foreground forced-colors:border-[Canvas]',
  )
}

// Back and Forward change the page under an open popover, and a screen widened (a tablet turned) takes its button away: the
// popover is not to be found open again when the screen narrows.
watch([() => route.fullPath, () => props.narrow], () => {
  open.value = false
})
</script>

<template>
  <div class="min-w-0">
    <DefineNav>
      <nav :aria-label="mainNavLabel">
        <ul :class="narrow ? 'grid gap-0.5' : 'flex flex-wrap justify-end gap-0.5'">
          <li v-for="item in items" :key="item.name">
            <RouterLink :to="to(item)" :aria-current="item.name === current ? 'page' : undefined" :class="linkClass(item)" @click="open = false">
              {{ item.label }} <span v-if="item.count && undecided !== undefined" class="ml-0.5 font-[650]">{{ count(undecided) }}<span class="sr-only">{{ undecidedHidden }}</span></span>
            </RouterLink>
          </li>
        </ul>
      </nav>
    </DefineNav>

    <Popover v-if="narrow" v-model:open="open">
      <PopoverTrigger as-child>
        <Button type="button" variant="outline" size="sm">
          {{ menuLabel }}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" class="w-60 p-2" :aria-label="menuLabel">
        <ReuseNav />
      </PopoverContent>
    </Popover>
    <ReuseNav v-else />
  </div>
</template>
