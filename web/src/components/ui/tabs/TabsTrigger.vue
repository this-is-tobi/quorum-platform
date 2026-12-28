<script setup lang="ts">
import type { TabsTriggerProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { TabsTrigger, useForwardProps } from 'reka-ui'
import { cn } from '~/lib/cn'

const props = defineProps<TabsTriggerProps & { class?: HTMLAttributes['class'] }>()

const delegatedProps = reactiveOmit(props, 'class')

const forwardedProps = useForwardProps(delegatedProps)
</script>

<template>
  <TabsTrigger
    data-slot="tabs-trigger"
    :class="cn(
      `text-muted-foreground hover:text-foreground data-[state=active]:border-input data-[state=active]:bg-card data-[state=active]:text-foreground inline-flex min-h-9 flex-1 items-center justify-center gap-1.5 rounded-full border-[1.5px] border-transparent px-3.5 py-1 text-sm font-medium whitespace-nowrap transition-colors data-[state=active]:font-[650] forced-colors:border-[Canvas] forced-colors:data-[state=active]:border-[Highlight] disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4`,
      props.class,
    )"
    v-bind="forwardedProps"
  >
    <slot />
  </TabsTrigger>
</template>
