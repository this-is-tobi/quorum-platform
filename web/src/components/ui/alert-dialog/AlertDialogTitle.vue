<script setup lang="ts">
import type { AlertDialogTitleProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { AlertDialogTitle } from 'reka-ui'
import { cn } from '~/lib/cn'

const props = defineProps<AlertDialogTitleProps & { class?: HTMLAttributes['class'] }>()

const delegatedProps = reactiveOmit(props, 'class')
</script>

<template>
  <AlertDialogTitle
    data-slot="alert-dialog-title"
    v-bind="delegatedProps"
    :class="cn('text-[1.375rem] leading-[1.2] font-[640] font-stretch-[116%] tracking-[-0.012em] wrap-anywhere md:text-[1.625rem]', props.class)"
  >
    <slot />
  </AlertDialogTitle>
</template>
