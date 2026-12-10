<script setup lang="ts">
import type { PrimitiveProps } from 'reka-ui'
import type { ButtonHTMLAttributes, HTMLAttributes } from 'vue'
import type { ButtonVariants } from '.'
import { Primitive } from 'reka-ui'
import { onBeforeUnmount, onMounted, ref, useAttrs } from 'vue'
import { cn } from '~/lib/cn'
import { buttonVariants } from '.'

interface Props extends PrimitiveProps {
  variant?: ButtonVariants['variant']
  size?: ButtonVariants['size']
  class?: HTMLAttributes['class']
  type?: ButtonHTMLAttributes['type']
  /** The button's own request is running: it looks disabled, ignores a press and keeps the keyboard's focus, which `disabled` would drop to `body`. */
  busy?: boolean
}

defineOptions({ inheritAttrs: false })

const props = withDefaults(defineProps<Props>(), {
  as: 'button',
})
const attrs = useAttrs()

// The button owns whether it is available: a page's own `aria-disabled` (its form has nothing to save) and its `busy` say it
// together. A page that is idle says `aria-disabled` as `undefined`, which as an attribute of its own would drop the `true`
// that `busy` gives, so the attributes are merged here and this one is worked out from both.
// `attrs` is not reactive, so each of these is read as the button is drawn or pressed, not kept.
const unavailable = () => props.busy || attrs['aria-disabled'] === 'true' || attrs['aria-disabled'] === true
function bound() {
  return {
    'data-slot': 'button',
    ...attrs,
    'aria-disabled': unavailable() ? 'true' : undefined,
    'aria-busy': props.busy ? 'true' : undefined,
  }
}

// A press on a button that says it is not available does nothing, whoever says it: a click, a submit through it and the
// Enter in one of its form's fields, which the browser sends as a click on the form's button. A listener on the way down
// stops the click before the button's own handler and before the form's submission. It is the element's own listener, not a
// template's `@click.capture`: Vue drops a second of its listeners on an event that the first has seen in the same millisecond.
// It is attached once, to the element that is there at mount: an `as-child` button whose child changes element would lose the guard.
const root = ref<InstanceType<typeof Primitive>>()
onMounted(() => (root.value?.$el as HTMLElement | undefined)?.addEventListener('click', ignorePress, { capture: true }))
onBeforeUnmount(() => (root.value?.$el as HTMLElement | undefined)?.removeEventListener('click', ignorePress, { capture: true }))
function ignorePress(event: Event) {
  if (unavailable()) {
    event.preventDefault()
    event.stopImmediatePropagation()
  }
}
</script>

<template>
  <Primitive
    ref="root"
    v-bind="bound()"
    :data-variant="variant"
    :data-size="size"
    :as="as"
    :as-child="asChild"
    :type="type ?? (as === 'button' && !asChild ? 'button' : undefined)"
    :class="cn(buttonVariants({ variant, size }), 'aria-disabled:pointer-events-none aria-disabled:opacity-50', props.class)"
  >
    <slot />
  </Primitive>
</template>
