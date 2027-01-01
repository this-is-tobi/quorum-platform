<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '~/lib/cn'

const props = defineProps<{ value: string, class?: HTMLAttributes['class'] }>()
</script>

<template>
  <option data-slot="native-select-option" :value="props.value" :class="cn('bg-popover text-popover-foreground', props.class)">
    <slot />
  </option>
</template>
