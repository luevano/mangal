<script setup lang="ts">
import { matchLevel, matchText, percent } from '@/composables/match'

// a metadata search's match score as a pill coloured by its band (composables/match.ts);
// words: "match 72%" instead of just "72%"
defineProps<{ score: number; cutoff: number; words?: boolean }>()
</script>

<template>
  <span :class="['match-pill', `match-${matchLevel(score, cutoff)}`]">{{
    words ? matchText(score) : percent(score)
  }}</span>
</template>
