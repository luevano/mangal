<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// what a change makes of something: a line per part (ChangeRow), now and after side by side
const { t } = useI18n()
</script>

<template>
  <table class="table table-sm small align-middle mb-2 side-table" data-test="change-table">
    <thead>
      <tr>
        <th class="col-fit at-number" />
        <th class="at-own">{{ t('common.now') }}</th>
        <th class="col-fit at-mark" />
        <th class="at-theirs">{{ t('common.after') }}</th>
      </tr>
    </thead>
    <tbody>
      <slot />
    </tbody>
  </table>
</template>
