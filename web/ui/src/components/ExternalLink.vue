<script setup lang="ts">
// a link that leaves mangal (a site's page, a login page): a small grey button with the
// "opens outside" icon after its text, opened in a new tab. No text: the icon alone (title
// says where).
defineProps<{ href: string }>()
</script>

<template>
  <a
    class="btn btn-sm btn-outline-secondary text-nowrap"
    :href="href"
    target="_blank"
    rel="noopener noreferrer"
    data-test="external-link"
    ><slot /><i
      class="bi bi-box-arrow-up-right"
      :class="{ 'ms-1': !!$slots.default }"
      aria-hidden="true"
  /></a>
</template>
