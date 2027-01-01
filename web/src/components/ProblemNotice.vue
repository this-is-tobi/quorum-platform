<script setup lang="ts">
import { Info } from '@lucide/vue'
import { useTemplateRef } from 'vue'
import RunMark from '~/components/marks/RunMark.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { keepPlace } from '~/lib/focus'
import { reloadLabel } from '~/lib/words/shell'

/**
 * What a part says when it did not load (Decision 21), and a sign-in that failed: the mark of a refusal, the words as the
 * text they are, and a `Reload` that asks for that part alone. The part's own title and controls stay where they are.
 * It is a sheet of its own, unless it stands inside one (`bare`). `reloadable` is false where there is nothing to ask again,
 * the `action` slot holds another way on in the place of `Reload`, and `calm` is for what is no failure: a session that ended.
 * A press of `Reload` takes the notice away, and the part it stands in keeps the person's place (`keepPlace`).
 */
withDefaults(defineProps<{ message: string, bare?: boolean, reloadable?: boolean, calm?: boolean }>(), { reloadable: true })
const emit = defineEmits<{ reload: [] }>()

const notice = useTemplateRef<HTMLElement>('notice')

// The place is taken while the notice stands, and before the parent hears of the press: a focus it places then ends the watch.
function reload() {
  keepPlace(notice.value!)
  emit('reload')
}
</script>

<template>
  <div ref="notice" role="alert" data-slot="alert" class="flex flex-wrap items-center gap-x-3.5 gap-y-2.5 text-left text-[0.9375rem]" :class="!bare && 'qp-sheet px-7 py-[1.375rem]'">
    <!-- The mark stands at the first line of the words, centred in a box one line high; the button stays beside their middle. -->
    <div class="flex min-w-0 flex-[1_1_15.75rem] items-start gap-3.5">
      <span class="flex h-[1lh] shrink-0 items-center">
        <Info v-if="calm" class="size-[1.125rem]" aria-hidden="true" />
        <RunMark v-else state="refused" />
      </span>
      <p class="min-w-0 wrap-anywhere">
        <ShownText :text="message" />
      </p>
    </div>
    <slot name="action">
      <Button v-if="reloadable" type="button" variant="outline" size="sm" data-reload @click="reload">
        {{ reloadLabel }}
      </Button>
    </slot>
  </div>
</template>
