<script setup lang="ts">
import BrandMark from '~/components/BrandMark.vue'
import { useDocumentTitle } from '~/composables/useDocumentTitle'

/**
 * The frame of the pages a person sees before they have a role (Decision 16): the sign-in pages and the
 * no-role page, a centred card on the muted background with no sidebar and no header, since there is nothing
 * of the organization to show yet. The platform's mark stands above the page. The page is its main region.
 */
useDocumentTitle()
</script>

<template>
  <main id="main" tabindex="-1" class="bg-muted grid min-h-svh place-items-center p-4">
    <div class="bg-card text-card-foreground w-full max-w-md rounded-xl border p-6 shadow-xs">
      <BrandMark class="mb-4" />
      <slot />
    </div>
  </main>
</template>
