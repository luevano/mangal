// Package template runs the download name templates (config download.*.name_template).
package template

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"text/template"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
)

func init() {
	config.CheckTemplate = Check
}

type mangaTemplateData struct {
	Provider libmangal.ProviderInfo
	Manga    mangadata.MangaInfo
	Metadata metadata.Metadata
	// Name is metadata.NameOf(Metadata), "Title (Year) [alid-N]", empty without valid
	// metadata
	Name string
}

type volumeTemplateData struct {
	Provider libmangal.ProviderInfo
	Volume   mangadata.VolumeInfo
	Manga    mangadata.MangaInfo
}

type chapterTemplateData struct {
	Provider libmangal.ProviderInfo
	Chapter  mangadata.ChapterInfo
	Volume   mangadata.VolumeInfo
	Manga    mangadata.MangaInfo
}

// parsed templates by text, they're parsed once
var parsed sync.Map

// Parse parses a name template with the template functions.
func Parse(text string) (*template.Template, error) {
	if t, ok := parsed.Load(text); ok {
		return t.(*template.Template), nil
	}
	t, err := template.New("").Funcs(funcMap).Parse(text)
	if err != nil {
		return nil, err
	}
	parsed.Store(text, t)
	return t, nil
}

// Check validates a name template.
func Check(text string) error {
	_, err := Parse(text)
	return err
}

// defaults are libmangal's names, used when a template fails
var defaults = sync.OnceValue(libmangal.DefaultClientOptions)

// execute runs the template of the config key, or returns fallback() if it fails or
// what it gives isn't a file name.
func execute(key, text string, data any, fallback func() string) string {
	t, err := Parse(text)
	if err == nil {
		var sb strings.Builder
		if err = t.Execute(&sb, data); err == nil {
			if err = fileName(sb.String()); err == nil {
				return sb.String()
			}
		}
	}
	name := fallback()
	log.Warn("%s: %s, using %q", key, err, name)
	return name
}

// fileName is an error when name isn't one path element: the library joins it to a
// folder, "../x" or "" would go elsewhere.
func fileName(name string) error {
	switch {
	case name == "", name == ".", name == "..":
		return fmt.Errorf("%q isn't a file name", name)
	case strings.ContainsAny(name, "/\x00"+string(filepath.Separator)):
		return fmt.Errorf("%q isn't a file name (it has a path separator)", name)
	}
	return nil
}

func Provider(provider libmangal.ProviderInfo) string {
	e := config.Download.Provider.NameTemplate
	return execute(e.Key, e.Get(), provider, func() string {
		return defaults().ProviderName(provider)
	})
}

func Manga(provider libmangal.ProviderInfo, manga mangadata.Manga) string {
	return mangaName(config.Download.Manga.NameTemplate.Get(), provider, manga)
}

// MangaWith is Manga with text as the name template (a preview of one not saved yet); the
// fallback template stays the saved one.
func MangaWith(text string) func(libmangal.ProviderInfo, mangadata.Manga) string {
	return func(provider libmangal.ProviderInfo, manga mangadata.Manga) string {
		return mangaName(text, provider, manga)
	}
}

func mangaName(text string, provider libmangal.ProviderInfo, manga mangadata.Manga) string {
	// the name template with valid metadata, the fallback one without
	key := config.Download.Manga.NameTemplate.Key
	meta := manga.Metadata()
	data := mangaTemplateData{
		Provider: provider,
		Manga:    manga.Info(),
		Metadata: meta,
	}
	if metadata.Validate(meta) != nil {
		e := config.Download.Manga.NameTemplateFallback
		key, text = e.Key, e.Get()
	} else {
		data.Name = metadata.NameOf(meta)
	}
	return execute(key, text, data, func() string {
		return defaults().MangaName(provider, manga)
	})
}

func Volume(provider libmangal.ProviderInfo, volume mangadata.Volume) string {
	e := config.Download.Volume.NameTemplate
	data := volumeTemplateData{
		Provider: provider,
		Volume:   volume.Info(),
		Manga:    volume.Manga().Info(),
	}
	return execute(e.Key, e.Get(), data, func() string {
		return defaults().VolumeName(provider, volume)
	})
}

func Chapter(provider libmangal.ProviderInfo, chapter mangadata.Chapter) string {
	e := config.Download.Chapter.NameTemplate
	data := chapterTemplateData{
		Provider: provider,
		Chapter:  chapter.Info(),
		Volume:   chapter.Volume().Info(),
		Manga:    chapter.Volume().Manga().Info(),
	}
	return execute(e.Key, e.Get(), data, func() string {
		return defaults().ChapterName(provider, chapter)
	})
}

// Exec runs a template with the given data, for trying templates out.
func Exec(text string, data any) (string, error) {
	t, err := Parse(text)
	if err != nil {
		return "", fmt.Errorf("parse template: %w", err)
	}
	var sb strings.Builder
	if err := t.Execute(&sb, data); err != nil {
		return "", fmt.Errorf("execute template: %w", err)
	}
	return sb.String(), nil
}
