<script setup lang="ts">
import { Label } from '~/components/ui/label'
import { RadioGroupItem } from '~/components/ui/radio-group'

/** One choice of a `RadioGroup`, drawn as a framed row that is its radio's label, the whole of it. The slot holds its words. */
defineProps<{ id: string, value: string }>()

// The design draws a radio of 18px. Its button is 24px, the least a control may be, and takes 18px of its row.
const radio = 'relative -m-0.75 size-6 border-0 bg-transparent before:absolute before:inset-0.75 before:rounded-full before:border-[1.5px] before:border-input before:bg-card data-[state=checked]:before:border-link'
</script>

<template>
  <Label :for="id" class="border-input hover:border-foreground has-[[data-state=checked]]:border-foreground has-[[data-state=checked]]:bg-muted cursor-pointer items-center gap-3 rounded-lg border-[1.5px] px-4 py-2.5 text-[0.9375rem] leading-normal font-medium transition-colors has-[[data-state=checked]]:font-semibold">
    <RadioGroupItem :id="id" :value="value" :class="radio" data-drawn-inside />
    <span><slot /></span>
  </Label>
</template>
