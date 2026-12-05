<script setup lang="ts">
import { useId } from 'vue'
import { cn } from '~/lib/cn'

/**
 * A text field with its label above it, which names it for a screen reader. The
 * attributes that are not props, `autocomplete` and the like, go to the input.
 */
defineOptions({ inheritAttrs: false })

const props = defineProps<{
  label: string
  type?: string
  class?: string
}>()

const model = defineModel<string>({ required: true })
const id = useId()
</script>

<template>
  <div class="flex flex-col gap-1">
    <label :for="id" class="text-sm text-muted">{{ props.label }}</label>
    <input
      v-bind="$attrs"
      :id="id"
      v-model="model"
      :type="props.type ?? 'text'"
      :class="cn('h-8 rounded border border-border bg-bg px-2 text-sm text-text', props.class)"
    >
  </div>
</template>
