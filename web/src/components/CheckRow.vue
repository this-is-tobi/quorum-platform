<script setup lang="ts">
import { Checkbox } from '~/components/ui/checkbox'
import { Label } from '~/components/ui/label'

/** A checkbox of a form with its words, which the slot holds: the row is the box's label, the whole of it. */
defineProps<{ id: string }>()
const checked = defineModel<boolean>({ required: true })

// The design draws a box of 18px. Its button is 24px, the least a control may be, and takes 18px of its row.
const box = 'relative isolate -m-0.75 size-6 border-0 bg-transparent data-[state=checked]:bg-transparent before:absolute before:inset-0.75 before:-z-10 before:rounded-[6px] before:border-[1.5px] before:border-input before:bg-card data-[state=checked]:before:border-link data-[state=checked]:before:bg-link'
</script>

<template>
  <Label :for="id" class="min-h-6 cursor-pointer items-center gap-2.5 text-[0.9375rem] leading-5">
    <Checkbox :id="id" :model-value="checked" :class="box" data-drawn-inside @update:model-value="checked = $event === true" />
    <span><slot /></span>
  </Label>
</template>
