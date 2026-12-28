<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import ShownText from '~/components/ShownText.vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { reloadLabel } from '~/lib/words/shell'

/**
 * What a card says when it did not load (Decision 21): the words of the failure, as the text they are, and a
 * `Reload` that asks for that card alone. The card's own parts stay where they are.
 */
defineProps<{ message: string }>()
const emit = defineEmits<{ reload: [] }>()
</script>

<template>
  <Alert variant="destructive">
    <CircleAlert />
    <AlertDescription>
      <p><ShownText :text="message" /></p>
      <Button type="button" variant="outline" size="sm" class="mt-2" @click="emit('reload')">
        {{ reloadLabel }}
      </Button>
    </AlertDescription>
  </Alert>
</template>
