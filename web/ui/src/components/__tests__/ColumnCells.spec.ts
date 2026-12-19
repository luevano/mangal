import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { h } from 'vue'
import ColumnCells from '../ColumnCells.vue'

describe('ColumnCells', () => {
  it("a cell per column in their order, with the column's class and the row's", () => {
    const cols = [
      { id: 'title', label: 'Title' },
      { id: 'size', label: 'Size', class: 'd-none d-md-table-cell' },
      { id: 'pages', label: 'Pages' }
    ]
    const w = mount({
      render: () =>
        h(
          'table',
          h(
            'tbody',
            h(
              'tr',
              h(
                ColumnCells,
                { cols, cellClass: { title: 'tree-root' } },
                { title: () => 'One', size: () => '3 MB' }
              )
            )
          )
        )
    })
    const tds = w.findAll('td')
    expect(tds.map((td) => [td.attributes('data-col'), td.text()])).toEqual([
      ['title', 'One'],
      ['size', '3 MB'],
      ['pages', '']
    ])
    expect(tds[0]!.classes()).toContain('tree-root')
    expect(tds[1]!.classes()).toEqual(['d-none', 'd-md-table-cell'])
  })
})
