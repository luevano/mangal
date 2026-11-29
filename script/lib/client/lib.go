package client

import (
	"context"
	"fmt"

	luadoc "github.com/luevano/gopher-luadoc"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	mangalclient "github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/script/lib/util"
	lua "github.com/yuin/gopher-lua"
)

const (
	libName = "client"

	mangaTypeName             = libName + "_manga"
	volumeTypeName            = libName + "_volume"
	chapterTypeName           = libName + "_chapter"
	downloadedChapterTypeName = libName + "_downloaded_chapter"
	pageTypeName              = libName + "_page"
	pageWithImageTypeName     = libName + "_page_with_image"
)

// Download downloads the chapter of the client's provider somewhere else than this
// machine (a server).
type Download func(ctx context.Context, c *libmangal.Client, chapter mangadata.Chapter) (*metadata.DownloadedChapter, error)

// Lib is the module over client; download, when set, is download_chapter's.
func Lib(client *libmangal.Client, download Download) *luadoc.Lib {
	classManga := &luadoc.Class{
		Name:        mangaTypeName,
		Description: "",
		Methods: []*luadoc.Method{
			{
				Name:        "info",
				Description: "",
				Value:       mangaInfo,
				Returns: []*luadoc.Param{
					{
						Name:        "info",
						Description: "",
						Type: luadoc.TableLiteral(
							"title", luadoc.String,
							"url", luadoc.String,
							"id", luadoc.String,
							"banner", luadoc.String,
							"cover", luadoc.String,
						),
					},
				},
			},
		},
	}

	classVolume := &luadoc.Class{
		Name:        volumeTypeName,
		Description: "",
		Methods: []*luadoc.Method{
			{
				Name:        "info",
				Description: "",
				Value:       volumeInfo,
				Returns: []*luadoc.Param{
					{
						Name:        "info",
						Description: "",
						Type: luadoc.TableLiteral(
							"number", luadoc.Number,
						),
					},
				},
			},
		},
	}

	classChapter := &luadoc.Class{
		Name:        chapterTypeName,
		Description: "",
		Methods: []*luadoc.Method{
			{
				Name:        "info",
				Description: "",
				Value:       chapterInfo,
				Returns: []*luadoc.Param{
					{
						Name:        "info",
						Description: "",
						Type: luadoc.TableLiteral(
							"title", luadoc.String,
							"number", luadoc.Number,
							"url", luadoc.String,
						),
					},
				},
			},
		},
	}

	classDownloadedChapter := &luadoc.Class{
		Name:        downloadedChapterTypeName,
		Description: "Downloaded chapter data",
		Methods: []*luadoc.Method{
			{
				Name:        "info",
				Description: "What was downloaded and where",
				Value:       downloadedChapterInfo,
				Returns: []*luadoc.Param{
					{
						Name: "info",
						Type: luadoc.TableLiteral(
							"number", luadoc.Number,
							"title", luadoc.String,
							"path", luadoc.String,
							"directory", luadoc.String,
							"filename", luadoc.String,
							"pages", luadoc.Number,
							"skipped", luadoc.String,
							"status", luadoc.String,
						),
						Description: "pages is 0 and skipped says why when the chapter wasn't downloaded",
					},
				},
			},
		},
	}

	classPage := &luadoc.Class{
		Name:        pageTypeName,
		Description: "Single page of the chapter",
		Methods: []*luadoc.Method{
			{
				Name:        "extension",
				Description: "Image extension of the page, starting with a dot. For example: .jpeg .png",
				Value:       pageExtension,
				Returns: []*luadoc.Param{
					{
						Name: "extension",
						Type: luadoc.String,
					},
				},
			},
			{
				Name:        "chapter",
				Description: "Chapter of the page",
				Value:       pageChapter,
				Returns: []*luadoc.Param{
					{
						Name: "chapter",
						Type: chapterTypeName,
					},
				},
			},
		},
	}

	classPageWithImage := &luadoc.Class{
		Name:        pageWithImageTypeName,
		Description: "Page with downloaded image",
		Methods: []*luadoc.Method{
			{
				Name:        "image",
				Description: "Get image bytes",
				Value:       pageImage,
				Returns: []*luadoc.Param{
					{
						Name:        "image",
						Description: "Image bytes",
						Type:        luadoc.String,
					},
				},
			},
			{
				Name:        "extension",
				Description: "GetExtension gets the image extension of this page. An extension must start with the dot. For example: .jpeg .png",
				Value:       pageExtension,
				Returns: []*luadoc.Param{
					{
						Name:        "extension",
						Description: "Image extension",
						Type:        luadoc.String,
					},
				},
			},
		},
	}

	return &luadoc.Lib{
		Name:        libName,
		Description: "Core mangal client (provider wrapper) functionality",
		Classes: []*luadoc.Class{
			classManga,
			classVolume,
			classChapter,
			classPage,
			classPageWithImage,
			classDownloadedChapter,
		},
		Funcs: []*luadoc.Func{
			{
				Name:        "search_mangas",
				Description: "Searches for mangas with the given query",
				Value:       newSearchMangas(client),
				Params: []*luadoc.Param{
					{
						Name: "query",
						Type: luadoc.String,
					},
				},
				Returns: []*luadoc.Param{
					{
						Name: "mangas",
						Type: luadoc.List(classManga.Name),
					},
				},
			},
			{
				Name:        "manga_volumes",
				Description: "",
				Value:       newMangaVolumes(client),
				Params: []*luadoc.Param{
					{
						Name: "manga",
						Type: classManga.Name,
					},
				},
				Returns: []*luadoc.Param{
					{
						Name: "volumes",
						Type: luadoc.List(classVolume.Name),
					},
				},
			},
			{
				Name:        "volume_chapters",
				Description: "",
				Value:       newVolumeChapters(client),
				Params: []*luadoc.Param{
					{
						Name: "volume",
						Type: classVolume.Name,
					},
				},
				Returns: []*luadoc.Param{
					{
						Name: "chapters",
						Type: luadoc.List(classChapter.Name),
					},
				},
			},
			{
				Name:        "chapter_pages",
				Description: "Get chapter pages",
				Value:       newChapterPages(client),
				Params: []*luadoc.Param{
					{
						Name: "chapter",
						Type: classChapter.Name,
					},
				},
				Returns: []*luadoc.Param{
					{
						Name: "pages",
						Type: luadoc.List(classPage.Name),
					},
				},
			},
			{
				Name:        "download_page",
				Description: "Download page",
				Value:       newDownloadPage(client),
				Params: []*luadoc.Param{
					{
						Name: "page",
						Type: classPage.Name,
					},
				},
				Returns: []*luadoc.Param{
					{
						Name: "page_with_image",
						Type: classPageWithImage.Name,
					},
				},
			},
			{
				Name:        "download_chapter",
				Description: "Download chapter; on a server connection it is the server's download (its paths, no pages count)",
				Value:       newDownloadChapter(client, download),
				Params: []*luadoc.Param{
					{
						Name: "chapter",
						Type: classChapter.Name,
					},
				},
				Returns: []*luadoc.Param{
					{
						Name: "downloaded_chapter",
						Type: classDownloadedChapter.Name,
					},
				},
			},
		},
	}
}

func mangaInfo(state *lua.LState) int {
	manga := util.Check[mangadata.Manga](state, 1)
	info := manga.Info()

	table := state.NewTable()

	table.RawSetString("title", lua.LString(info.Title))
	table.RawSetString("url", lua.LString(info.URL))
	table.RawSetString("id", lua.LString(info.ID))
	table.RawSetString("banner", lua.LString(info.Banner))
	table.RawSetString("cover", lua.LString(info.Cover))

	state.Push(table)
	return 1
}

func volumeInfo(state *lua.LState) int {
	volume := util.Check[mangadata.Volume](state, 1)
	info := volume.Info()

	table := state.NewTable()

	table.RawSetString("number", util.Float32(info.Number))

	state.Push(table)
	return 1
}

func chapterInfo(state *lua.LState) int {
	chapter := util.Check[mangadata.Chapter](state, 1)
	info := chapter.Info()

	table := state.NewTable()

	table.RawSetString("title", lua.LString(info.Title))
	table.RawSetString("url", lua.LString(info.URL))
	table.RawSetString("number", util.Float32(info.Number))

	state.Push(table)
	return 1
}

func missingClientError(state *lua.LState) int {
	state.RaiseError("missing provider client")
	return 0
}

func newSearchMangas(client *libmangal.Client) lua.LGFunction {
	if client == nil {
		return missingClientError
	}

	return func(state *lua.LState) int {
		query := state.CheckString(1)

		mangas, err := client.SearchMangasContext(state.Context(), query)
		util.Must(state, err)

		table := util.SliceToTable(state, mangas, func(manga mangadata.Manga) lua.LValue {
			return util.NewUserData(state, manga, mangaTypeName)
		})

		state.Push(table)
		return 1
	}
}

func newMangaVolumes(client *libmangal.Client) lua.LGFunction {
	if client == nil {
		return missingClientError
	}

	return func(state *lua.LState) int {
		manga := util.Check[mangadata.Manga](state, 1)

		volumes, err := client.MangaVolumesContext(state.Context(), manga)
		util.Must(state, err)

		table := util.SliceToTable(state, volumes, func(volume mangadata.Volume) lua.LValue {
			return util.NewUserData(state, volume, volumeTypeName)
		})

		state.Push(table)
		return 1
	}
}

func newVolumeChapters(client *libmangal.Client) lua.LGFunction {
	if client == nil {
		return missingClientError
	}

	return func(state *lua.LState) int {
		volume := util.Check[mangadata.Volume](state, 1)

		chapters, err := client.VolumeChaptersContext(state.Context(), volume)
		util.Must(state, err)

		table := util.SliceToTable(state, chapters, func(chapter mangadata.Chapter) lua.LValue {
			return util.NewUserData(state, chapter, chapterTypeName)
		})

		state.Push(table)
		return 1
	}
}

func newChapterPages(client *libmangal.Client) lua.LGFunction {
	if client == nil {
		return missingClientError
	}

	return func(state *lua.LState) int {
		chapter := util.Check[mangadata.Chapter](state, 1)

		pages, err := client.ChapterPagesContext(state.Context(), chapter)
		util.Must(state, err)

		table := util.SliceToTable(state, pages, func(page mangadata.Page) lua.LValue {
			return util.NewUserData(state, page, pageTypeName)
		})

		state.Push(table)
		return 1
	}
}

func newDownloadPage(client *libmangal.Client) lua.LGFunction {
	if client == nil {
		return missingClientError
	}

	return func(state *lua.LState) int {
		page := util.Check[mangadata.Page](state, 1)

		pageWithImage, err := client.DownloadPageContext(state.Context(), page)
		util.Must(state, err)

		util.Push(state, pageWithImage, pageWithImageTypeName)
		return 1
	}
}

func pageImage(state *lua.LState) int {
	page := util.Check[mangadata.PageWithImage](state, 1)
	image := page.Image()

	state.Push(lua.LString(image))
	return 1
}

func pageExtension(state *lua.LState) int {
	page := util.Check[mangadata.Page](state, 1)
	state.Push(lua.LString(page.Extension()))
	return 1
}

func pageChapter(state *lua.LState) int {
	page := util.Check[mangadata.Page](state, 1)
	util.Push(state, page.Chapter(), chapterTypeName)
	return 1
}

func downloadedChapterInfo(state *lua.LState) int {
	down := util.Check[*metadata.DownloadedChapter](state, 1)

	table := state.NewTable()
	table.RawSetString("number", util.Float32(down.Number))
	table.RawSetString("title", lua.LString(down.Title))
	table.RawSetString("path", lua.LString(down.Path()))
	table.RawSetString("directory", lua.LString(down.Directory))
	table.RawSetString("filename", lua.LString(down.Filename))
	table.RawSetString("pages", lua.LNumber(down.Pages))
	table.RawSetString("skipped", lua.LString(down.Skipped))
	table.RawSetString("status", lua.LString(down.ChapterStatus))

	state.Push(table)
	return 1
}

func newDownloadChapter(client *libmangal.Client, download Download) lua.LGFunction {
	if client == nil {
		return missingClientError
	}

	return func(state *lua.LState) int {
		chapter := util.Check[mangadata.Chapter](state, 1)
		if download != nil {
			downChap, err := download(state.Context(), client, chapter)
			util.Must(state, err)
			util.Push(state, downChap, downloadedChapterTypeName)
			return 1
		}
		if name := config.Server(); name != "" {
			util.Must(state, fmt.Errorf("download_chapter writes on this machine and this runs on %s: mangal.api.post(\"/downloads\", ...) downloads there", name))
		}

		downChap, err := mangalclient.DownloadChapter(state.Context(), client, chapter, config.DownloadOptions(), nil)
		util.Must(state, err)

		util.Push(state, downChap, downloadedChapterTypeName)
		return 1
	}
}
