<script setup lang="ts">
import type { ButtonVariant } from './variants'
import { buttonClass } from './variants'

/** A button with the classes of the platform's buttons; the attributes that are not props go to it. */
defineOptions({ inheritAttrs: false })

const props = withDefaults(defineProps<{
  variant?: ButtonVariant
  type?: 'button' | 'submit'
  class?: string
}>(), { variant: 'secondary', type: 'button', class: undefined })
</script>

<template>
  <button v-bind="$attrs" :type="props.type" :class="buttonClass(props.variant, props.class)">
    <slot />
  </button>
</template>
