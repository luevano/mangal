// showRow scrolls to a chapter's row (data-path), once it's there (a tab switching, a volume
// unfolding), and lights it up for a moment
export function showRow(path: string, tries = 20) {
  setTimeout(() => {
    const row = document.querySelector(`tr[data-path="${CSS.escape(path)}"]`)
    if (!row) {
      if (tries > 1) showRow(path, tries - 1)
      return
    }
    row.scrollIntoView({ block: 'center', behavior: 'smooth' })
    for (const td of row.querySelectorAll('td'))
      td.animate(
        [{ backgroundColor: 'color-mix(in srgb, var(--mg-accent) 35%, transparent)' }, {}],
        { duration: 2500, easing: 'ease-in' }
      )
  }, 300)
}
