<script setup lang="ts">
import {
  SelectContent,
  SelectItem,
  SelectItemText,
  SelectPortal,
  // eslint-disable-next-line no-restricted-imports -- 0.1.0's select, which the pages still use; the last page to move to the native select removes it
  SelectRoot,
  SelectTrigger,
  SelectValue,
  SelectViewport,
} from 'reka-ui'
import { computed } from 'vue'
import { cn } from '~/lib/cn'

/**
 * A select over a list of strings, composed from Reka UI's parts. `label` is
 * drawn before the value and names the control, with the value, for a screen
 * reader: `Theme: dark`. The attributes that are not props go to the trigger, an `aria-label` of them
 * in place of that name.
 */
defineOptions({ inheritAttrs: false })

const props = defineProps<{
  options: readonly string[]
  label?: string
  placeholder?: string
  disabled?: boolean
  class?: string
}>()

const modelValue = defineModel<string>({ required: true })

const name = computed(() => props.label ? `${props.label}: ${modelValue.value}` : undefined)
</script>

<template>
  <SelectRoot v-model="modelValue" :disabled="props.disabled">
    <SelectTrigger
      :aria-label="name"
      v-bind="$attrs"
      :class="cn('inline-flex h-8 items-center gap-1 rounded-md border border-input bg-background px-2 text-sm disabled:cursor-not-allowed disabled:opacity-50', props.class)"
    >
      <span v-if="props.label" class="text-muted-foreground">{{ props.label }}:</span>
      <SelectValue :placeholder="props.placeholder" />
    </SelectTrigger>
    <SelectPortal>
      <SelectContent position="popper" :side-offset="4" class="z-20 min-w-32 rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md">
        <SelectViewport>
          <SelectItem
            v-for="option in props.options"
            :key="option"
            :value="option"
            class="flex h-8 cursor-default items-center rounded px-2 text-sm outline-none select-none data-highlighted:bg-accent data-highlighted:text-accent-foreground"
          >
            <SelectItemText>{{ option }}</SelectItemText>
          </SelectItem>
        </SelectViewport>
      </SelectContent>
    </SelectPortal>
  </SelectRoot>
</template>
