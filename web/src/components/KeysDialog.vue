<script setup lang="ts">
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '~/components/ui/dialog'

/** The map of keys, in a dialog, open or closed by its `open` model. */
const open = defineModel<boolean>('open', { required: true })

// Decision 33's map. Most of these act from the pages of the next tasks on; the map
// is the same everywhere, so it is whole from the first.
const keys = [
  { key: 'j, k', where: 'queue, finding page', what: 'next and previous finding of the queue\'s filter' },
  { key: 'enter', where: 'queue', what: 'open the selected finding' },
  { key: 'escape', where: 'anywhere', what: 'close a dialog or a chooser, leave the filter, or go back to the queue from a finding' },
  { key: '/', where: 'queue', what: 'focus the filter' },
  { key: 'd', where: 'queue', what: 'show or hide the discarded findings' },
  { key: 't', where: 'queue, finding page', what: 'judge true' },
  { key: 'f', where: 'queue, finding page', what: 'judge false: the chooser, w wrong claim, c checked elsewhere (then the locations, one a line)' },
  { key: 'n', where: 'queue, finding page', what: 'not exploitable: the chooser, p not in the execute path, c not controllable, m mitigated' },
  { key: 'u', where: 'queue, finding page', what: 'set the judgement back to undecided' },
  { key: 'r', where: 'queue, finding page', what: 'resolve, or reopen a resolved finding' },
  { key: '?', where: 'anywhere', what: 'the map of keys, in a dialog' },
]
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>Keys</DialogTitle>
        <DialogDescription>
          A key never acts while a text field has the focus, escape aside, or with Ctrl, Meta or Alt held.
        </DialogDescription>
      </DialogHeader>
      <table class="w-full border-collapse text-left text-sm">
        <thead>
          <tr class="border-b border-border text-muted-foreground">
            <th class="py-1 pr-3 font-normal">
              Key
            </th>
            <th class="py-1 pr-3 font-normal">
              Where
            </th>
            <th class="py-1 font-normal">
              What
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in keys" :key="row.key" class="border-b border-border align-top">
            <td class="py-1 pr-3 font-mono">
              {{ row.key }}
            </td>
            <td class="py-1 pr-3">
              {{ row.where }}
            </td>
            <td class="py-1">
              {{ row.what }}
            </td>
          </tr>
        </tbody>
      </table>
    </DialogContent>
  </Dialog>
</template>
