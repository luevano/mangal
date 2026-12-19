package metadata

import (
	"github.com/luevano/libmangal/metadata"

	"github.com/luevano/mangal/v5/i18n"
)

const (
	titleSize       = 80
	scoreSize       = 3
	descriptionSize = 80
	tagsSize        = 20
	peopleSize      = 20
	urlSize         = 100
	dateSize        = 10
	publisherSize   = 10 // need to tweak
	statusSize      = 10
	formatSize      = 10
	countrySize     = 2
	chaptersSize    = 5
	idSize          = 6
	extraIDsSize    = 40
)

// field represents a key-value pair with
// a given max width for the rendered value
//
// the minimum width is 4; for a list, the width
// applies only on the list items
type field struct {
	name  string
	value any
	width int
}

// fields represents all possible metadata fields
type fields struct {
	title,
	alternateTitles,
	score,
	description,
	cover,
	banner,
	tags,
	genres,
	characters,
	authors,
	artists,
	translators,
	letterers,
	startDate,
	endDate,
	publisher,
	status,
	format,
	country,
	chapters,
	notes,
	url,
	id,
	extraIDs field
}

func allFields(meta metadata.Metadata) fields {
	return fields{
		title:           field{i18n.T("tui.metadata.field_title", nil), meta.Title(), titleSize},
		alternateTitles: field{i18n.T("tui.metadata.field_alternate_titles", nil), meta.AlternateTitles(), titleSize},
		score:           field{i18n.T("tui.metadata.field_score", nil), meta.Score(), scoreSize},
		description:     field{i18n.T("tui.metadata.field_description", nil), meta.Description(), descriptionSize},
		cover:           field{i18n.T("tui.metadata.field_cover", nil), meta.Cover(), urlSize},
		banner:          field{i18n.T("tui.metadata.field_banner", nil), meta.Banner(), urlSize},
		tags:            field{i18n.T("tui.metadata.field_tags", nil), meta.Tags(), tagsSize},
		genres:          field{i18n.T("tui.metadata.field_genres", nil), meta.Genres(), tagsSize},
		characters:      field{i18n.T("tui.metadata.field_characters", nil), meta.Characters(), peopleSize},
		authors:         field{i18n.T("tui.metadata.field_authors", nil), meta.Authors(), peopleSize},
		artists:         field{i18n.T("tui.metadata.field_artists", nil), meta.Artists(), peopleSize},
		translators:     field{i18n.T("tui.metadata.field_translators", nil), meta.Translators(), peopleSize},
		letterers:       field{i18n.T("tui.metadata.field_letterers", nil), meta.Letterers(), peopleSize},
		startDate:       field{i18n.T("tui.metadata.field_start_date", nil), meta.StartDate(), dateSize},
		endDate:         field{i18n.T("tui.metadata.field_end_date", nil), meta.EndDate(), dateSize},
		publisher:       field{i18n.T("tui.metadata.field_publisher", nil), meta.Publisher(), publisherSize},
		status:          field{i18n.T("tui.metadata.field_status", nil), meta.Status(), statusSize},
		format:          field{i18n.T("tui.metadata.field_format", nil), meta.Format(), formatSize},
		country:         field{i18n.T("tui.metadata.field_country", nil), meta.Country(), countrySize},
		chapters:        field{i18n.T("tui.metadata.field_chapters", nil), meta.Chapters(), chaptersSize},
		notes:           field{i18n.T("tui.metadata.field_notes", nil), meta.Notes(), descriptionSize},
		url:             field{i18n.T("tui.metadata.field_url", nil), meta.URL(), urlSize},
		id:              field{i18n.T("tui.metadata.field_id", nil), meta.ID(), idSize},
		extraIDs:        field{i18n.T("tui.metadata.field_extra_i_ds", nil), meta.ExtraIDs(), extraIDsSize},
	}
}
