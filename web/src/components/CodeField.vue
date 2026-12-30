<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'

/**
 * The field a code is typed in, of the sign-in and of a terminal's: the code's face, large, spaced and centred, with the
 * label, help and error its page gives it. The attributes a page adds are the input's own. The letters are shown in capitals,
 * as the platform reads them. They and the field's sides follow the width of the place, with a floor for the letters that
 * grows with the reader's letter size, low enough that a whole code is seen on a phone with letters twice the size.
 */
defineOptions({ inheritAttrs: false })

const props = defineProps<{ id: string, label: string, help?: string, error?: string }>()
const code = defineModel<string>({ required: true })

const input = useTemplateRef<InstanceType<typeof Input>>('input')
const describedBy = computed(() => [props.error ? `${props.id}-error` : '', props.help ? `${props.id}-help` : ''].filter(Boolean).join(' ') || undefined)

defineExpose({ element: computed(() => input.value?.$el as HTMLElement | undefined) })
</script>

<template>
  <Field class="@container items-center gap-2.5 text-center">
    <FieldLabel :for="id" class="justify-center text-[0.9375rem] font-semibold">
      {{ label }}
    </FieldLabel>
    <Input
      :id="id"
      ref="input"
      v-model="code"
      v-bind="$attrs"
      class="h-[3.625rem] max-w-[18.75rem] rounded-[0.875rem] px-[min(1rem,2cqw)] text-center font-mono text-[length:clamp(0.75rem,7cqw,1.4375rem)] font-semibold tracking-[.14em] uppercase md:text-[length:clamp(0.75rem,7cqw,1.4375rem)]"
      :aria-invalid="error ? true : undefined"
      :aria-describedby="describedBy"
    />
    <FieldError v-if="error" :id="`${id}-error`">
      <ShownText :text="error" />
    </FieldError>
    <FieldDescription v-if="help" :id="`${id}-help`" class="text-[0.8125rem]">
      {{ help }}
    </FieldDescription>
  </Field>
</template>
