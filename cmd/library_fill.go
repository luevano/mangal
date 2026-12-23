package cmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/path"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

var libraryFillArgs = struct {
	From     []string
	ID       string
	Provider string
	MangaID  string
	Chapters string
	Apply    bool
	Selector string
	Missing  []string
}{}

func init() {
	libraryCmd.AddCommand(libraryFillCmd)
	f := libraryFillCmd.Flags()
	f.StringSliceVar(&libraryFillArgs.From, "from", nil, "Provider to get the chapters from (several: search the title on each and list the candidates)")
	f.StringVar(&libraryFillArgs.ID, "id", "", "The manga's id, instead of a title query")
	f.StringVar(&libraryFillArgs.Provider, "provider", "", "Fill this provider's manga (--manga-id) instead of a library manga's source, in the library or not")
	f.StringVar(&libraryFillArgs.MangaID, "manga-id", "", "The --provider's manga to fill")
	f.StringVarP(&libraryFillArgs.Chapters, "chapters", "c", "", "Only these chapter numbers (12, 10-20, 30-)")
	f.BoolVar(&libraryFillArgs.Apply, "apply", false, "Download them, instead of only listing what would happen")
	f.StringVarP(&libraryFillArgs.Selector, "manga-selector", "m", "exact", "Manga selector of the search (first|last|exact|closest|<index>)")
	f.StringSliceVar(&libraryFillArgs.Missing, "missing", nil, "Get these chapters the library manga lacks (numbers and ranges, volume:chapter) instead of the unavailable ones")
	_ = libraryFillCmd.MarkFlagRequired("from")
	_ = libraryFillCmd.RegisterFlagCompletionFunc("from", completionProviderIDs)
	_ = libraryFillCmd.RegisterFlagCompletionFunc("provider", completionProviderIDs)
	libraryFillCmd.MarkFlagsRequiredTogether("provider", "manga-id")
}

var libraryFillCmd = &cobra.Command{
	Use:   "fill (<id> | --provider <provider> --manga-id <id>) --from <provider> [title]",
	Short: "Get a library manga's unavailable chapters from another provider",
	Long: `Get the chapters the library manga's current source (id from "mangal library ls") lists
but can't download (unavailable: retired, external, ...) and its folder doesn't have, from
another provider's manga: the --id, else the one the manga selector picks from a search of
the title (the source's title without one). With --provider and --manga-id, it's that
provider's manga instead, in the library or not (its folder is where its downloads go).
Chapters match by number; of several with one,
the first available, as the provider lists them.

They go into the library manga's folder with the source's titles (file name, ComicInfo.xml
Title) and series metadata; their downloads stay recorded as the other provider's (its
chapter URL is the ComicInfo.xml Web, its Notes have a "mangal:" line saying where they're from), and the folder's
source doesn't change.

Only lists what would happen unless --apply is set. With several --from providers, it
searches the title on each and lists the candidates, to run again with one --from and --id.`,
	Example: `  mangal library fill 12 --from mango-mangapill
  mangal library fill 12 --from mango-mangapill --chapters 1-2 --apply
  mangal library fill 12 --from mango-mangapill --id 2085/dark-gathering
  mangal library fill --provider mango-mangadex --manga-id d64b0768-bebe-433c-b923-99870503c0a3 --from mango-mangapill
  mangal library fill 12 --from mango-mangapill,mango-weebcentral`,
	RunE: func(cmd *cobra.Command, args []string) error {
		st := newStatus(cmd)
		defer st.Done()
		ctx := st.Context(cmd.Context())
		c, err := newBackend(cmd)
		if err != nil {
			return err
		}
		if c.app != nil {
			if _, err := path.ExistingDownloads(); err != nil {
				return err
			}
		}
		req := core.FillReq{Provider: libraryFillArgs.Provider, MangaID: libraryFillArgs.MangaID}
		if req.Provider == "" {
			if len(args) == 0 {
				return errors.New("give a library manga id, or --provider and --manga-id")
			}
			id, err := parseMangaID(cmd, args[0])
			if err != nil {
				return err
			}
			args = args[1:]
			lm, err := c.Library.Manga(ctx, id)
			if err != nil {
				return err
			}
			if len(lm.Sources) == 0 {
				return fmt.Errorf("library manga %d has no source", lm.ID)
			}
			src := lm.Sources[0]
			req.Provider, req.MangaID, req.Query = src.Provider, src.MangaID, src.Title
			if len(libraryFillArgs.Missing) != 0 {
				svc, err := newServices(cmd)
				if err != nil {
					return err
				}
				list, err := svc.Volumes.List(ctx, id)
				if err != nil {
					return err
				}
				if req.Missing, err = chapterRefs(list, libraryFillArgs.Missing); err != nil {
					return err
				}
			}
		} else if len(libraryFillArgs.Missing) != 0 {
			return errors.New("--missing takes a library manga id")
		}
		var mangaID, query string
		st.Print(func() {
			mangaID, query, err = mangaQuery(cmd, "id", libraryFillArgs.ID, strings.Join(args, " "))
		})
		if err != nil {
			return err
		}
		if len(libraryFillArgs.From) > 1 {
			if mangaID != "" {
				return errors.New("--id needs a single --from")
			}
			if query == "" {
				query = req.Query
			}
			if query == "" {
				if query, err = providerMangaTitle(ctx, cmd, c, req.Provider, req.MangaID); err != nil {
					return err
				}
			}
			return printSearch(ctx, cmd, st, c, libraryFillArgs.From, query)
		}
		ctx = st.Context(ctx)
		req.Chapters = libraryFillArgs.Chapters
		req.From = core.RetitleFrom{Provider: libraryFillArgs.From[0], MangaID: mangaID, Query: query, Selector: libraryFillArgs.Selector}
		plan, err := planFill(ctx, c, req)
		st.Done()
		if err != nil {
			return err
		}
		if plan.From.ID != "" {
			cmd.Println(i18n.T("cli.library.fill.header", map[string]string{"provider": plan.Provider.ID, "title": strconv.Quote(plan.Manga.Title), "from": plan.From.ID, "from_title": strconv.Quote(plan.FromManga.Title)}))
		}
		printLines(cmd, plan.Lines())
		if plan.Nothing() {
			cmd.Println(i18n.T("cli.library.fill.nothing", nil))
			return nil
		}
		if !libraryFillArgs.Apply {
			cmd.Println(i18n.T("cli.library.fill.apply_hint", nil))
			return nil
		}
		if c.rc != nil {
			if err := c.rc.ApplyFill(ctx, req, "cli"); err != nil {
				return err
			}
			cmd.Println(i18n.T("cli.library.fill.started", map[string]string{"server": c.rc.Name()}))
			return nil
		}
		job := runJobHere(ctx, st, plan.Job("cli"))
		printJobChapters(cmd, job, true)
		if job.Status == jobs.Cancelled {
			return ctx.Err()
		}
		return job.Err
	},
}

// runJobHere runs the job the TUI and serve queue here, until it's over.
func runJobHere(ctx context.Context, st *status, spec jobs.Spec) jobs.Job {
	manager := jobs.New(ctx)
	// waits for the job's notification too
	defer manager.Shutdown(10 * time.Second)
	if c, err := core.Default(); err == nil {
		core.NotifyJobs(manager, c)
	}
	id := manager.Add(spec).ID
	var job jobs.Job
	for {
		changed := manager.Changed()
		job, _ = manager.Get(id)
		if !job.Status.Active() {
			break
		}
		if job.Message != "" {
			st.Set(job.Message)
		}
		<-changed
	}
	st.Done()
	return job
}

// printJobChapters prints the errors of the job's chapters, and the files (paths) of
// those downloaded.
func printJobChapters(cmd *cobra.Command, job jobs.Job, paths bool) {
	for _, r := range job.Results {
		n := stringutil.FormatFloat32(r.Chapter.Info().Number)
		switch {
		case r.Err != nil:
			cmd.PrintErrln(i18n.T("cli.common.chapter_error", map[string]string{"chapter": n, "error": r.Err.Error()}))
		case r.Down != nil && paths:
			cmd.Println(r.Down.Path())
		}
	}
}

// planFill is the fill's plan on the backend.
func planFill(ctx context.Context, b backend, req core.FillReq) (core.FillPlan, error) {
	if b.rc != nil {
		return b.rc.PlanFill(ctx, req)
	}
	return b.app.PlanFill(ctx, req)
}

// providerMangaTitle is the title of the provider's manga with the id.
func providerMangaTitle(ctx context.Context, cmd *cobra.Command, b backend, provider, id string) (string, error) {
	if b.app != nil {
		_, info, found, err := b.app.Env().ProviderManga(ctx, provider, id, "")
		if err == nil && !found {
			err = fmt.Errorf("%s has no manga %q", provider, id)
		}
		return info.Title, err
	}
	c, err := b.acquire(ctx, cmd, provider)
	if err != nil {
		return "", err
	}
	manga, found, err := c.MangaByIDContext(ctx, id)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("%s has no manga %q", provider, id)
	}
	return manga.Info().Title, nil
}
