<!-- a data row's icon buttons (chapters, versions), the same four groups in every row type:
     info | read (marks, use) | the file (repack, save, a version / compare) | delete. Each
     group is a cell, so the table lines the shared icons up whatever a row lacks; a thin rule
     between groups. The header spans them: <th colspan="4" class="col-fit">. The cells shrink
     to their buttons, the spare width goes to Title -->
<template>
  <td class="row-tools text-nowrap" data-test="tools-info"><slot name="info" /></td>
  <td class="row-tools text-nowrap" data-test="tools-read"><slot name="read" /></td>
  <td class="row-tools text-nowrap" data-test="tools-file"><slot name="file" /></td>
  <td class="row-tools text-nowrap" data-test="tools-delete"><slot name="delete" /></td>
</template>

<style>
.row-tools {
  padding-left: 0.25rem;
  padding-right: 0.25rem;
}
.row-tools + .row-tools:not(:empty) {
  border-left: 1px solid var(--bs-border-color);
}
@media (min-width: 992px) {
  .row-tools {
    width: 1%;
  }
}
/* a group no row has collapses: no gap, no rule */
.row-tools:empty {
  padding: 0;
}
</style>
