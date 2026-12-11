<script setup lang="ts">
import { computed } from 'vue'
import { matchLevel, matchWords, percent } from '@/composables/match'

// a metadata search's match score as a pill coloured by its band (composables/match.ts);
// words adds what the score says ("needs review") inside it
const props = defineProps<{ score: number; cutoff: number; words?: boolean }>()
const said = computed(() => (props.words ? matchWords(props.score, props.cutoff) : ''))
</script>

<template>
  <span :class="['match-pill', `match-${matchLevel(score, cutoff)}`]">{{ said ? `${percent(score)} ${said}` : percent(score) }}</span>
</template>
