<script setup lang="ts">
/**
 * One lens's vote as the design's 3.2 draws it, in the text colour: filled for `keep`, an outline for `reject`, an outline
 * crossed for `failed`, 10 pixels. It is `aria-hidden`: the words beside it carry the vote.
 */
defineProps<{ kind: 'keep' | 'reject' | 'failed' }>()

const base = 'size-2.5 shrink-0 rounded-full border-[1.5px] border-foreground'
const looks = {
  keep: 'bg-foreground',
  reject: '',
  failed: 'bg-[linear-gradient(135deg,transparent_calc(50%-0.75px),var(--foreground)_calc(50%-0.75px)_calc(50%+0.75px),transparent_calc(50%+0.75px))]',
}
</script>

<template>
  <i :data-pip="kind" aria-hidden="true" :class="[base, looks[kind]]" />
</template>
