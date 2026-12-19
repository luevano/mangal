<!-- a data row's icon buttons (chapters, versions): each <span> in the slot is a group,
     a gap and a thin rule between groups -->
<template>
  <td class="text-end text-nowrap row-tools"><slot /></td>
</template>

<style>
.row-tools > span + span {
  margin-left: 0.5rem;
  padding-left: 0.5rem;
  border-left: 1px solid var(--bs-border-color);
}
</style>
