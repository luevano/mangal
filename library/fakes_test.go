package library

import (
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

// dirManga is a provider's manga of the tests (PlanMove's).
type dirManga struct {
	info mangadata.MangaInfo
	meta metadata.Metadata
}

func (m *dirManga) String() string                     { return m.info.Title }
func (m *dirManga) Info() mangadata.MangaInfo          { return m.info }
func (m *dirManga) Metadata() metadata.Metadata        { return m.meta }
func (m *dirManga) SetMetadata(meta metadata.Metadata) { m.meta = meta }
