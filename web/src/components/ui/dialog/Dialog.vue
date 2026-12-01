<script setup lang="ts">
import { DialogRoot } from 'reka-ui'

/** A modal dialog, open or closed by its `open` model: Reka UI's root, which traps the focus and closes on escape. */
const open = defineModel<boolean>('open', { default: false })
</script>

<template>
  <DialogRoot v-model:open="open">
    <slot />
  </DialogRoot>
</template>
