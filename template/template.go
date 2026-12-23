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

func Manga(in libmangal.NameInput) string {
	return mangaName(config.Download.Manga.NameTemplate.Get(), in)
}

// MangaWith is Manga with text and fallback as the name templates (a preview of ones not
// saved yet; empty is the saved one), not logging their errors.
func MangaWith(text, fallback string) func(libmangal.NameInput) string {
	return func(in libmangal.NameInput) string {
		name, _, _ := MangaChecked(text, fallback, in)
		return name
	}
}

func mangaName(text string, in libmangal.NameInput) string {
	name, fallback, err := MangaChecked(text, "", in)
	if err != nil {
		key := config.Download.Manga.NameTemplate.Key
		if fallback {
			key = config.Download.Manga.NameTemplateFallback.Key
		}
		log.Warn("%s: %s, using %q", key, err, name)
	}
	return name
}

func Volume(in libmangal.NameInput) string {
	e := config.Download.Volume.NameTemplate
	data := volumeTemplateData{Provider: in.Provider, Volume: in.Volume, Manga: in.Manga}
	return execute(e.Key, e.Get(), data, func() string { return libmangal.DefaultVolumeName(in) })
}

// VolumeFile is the name of the manga's file with the whole volume (download.volume.file_template).
func VolumeFile(in libmangal.NameInput) string {
	e := config.Download.Volume.FileTemplate
	return execute(e.Key, e.Get(), in, func() string { return in.Manga.Title + " " + libmangal.DefaultVolumeName(in) })
}

func Chapter(in libmangal.NameInput) string {
	e := config.Download.Chapter.NameTemplate
	data := chapterTemplateData{Provider: in.Provider, Chapter: in.Chapter, Volume: in.Volume, Manga: in.Manga}
	return execute(e.Key, e.Get(), data, func() string { return libmangal.DefaultChapterName(in) })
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
