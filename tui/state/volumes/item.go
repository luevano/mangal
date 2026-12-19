package volumes

import (
	"charm.land/bubbles/v2/list"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/i18n"
)

var (
	_ list.Item        = (*item)(nil)
	_ list.DefaultItem = (*item)(nil)
)

// item implements list.item.
type item struct {
	volume mangadata.Volume
}

// FilterValue implements list.Item.
func (i *item) FilterValue() string {
	return i18n.T("tui.volumes.volume", map[string]string{"volume": i.volume.String()})
}

// Title implements list.DefaultItem.
func (i *item) Title() string {
	return i.FilterValue()
}

// Description implements list.DefaultItem.
func (i *item) Description() string {
	return ""
}
