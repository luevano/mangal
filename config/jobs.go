package config

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/util/afs"
	"github.com/luevano/mangal/v5/util/cron"
	"github.com/spf13/viper"
)

// A provider's value in a job kind's jobs.<kind>.providers: off, on (the kind's own
// schedule), or its own interval (a cron schedule for the watch checks).
const (
	ProviderOn  = "on"
	ProviderOff = "off"
)

// ProviderSettings are a job kind's per-provider settings by provider id, the prebuilt
// defaults included.
type ProviderSettings map[string]string

// On is false when the provider is off for the kind.
func (p ProviderSettings) On(provider string) bool { return p[provider] != ProviderOff }

// Unattended is On for a maintenance job (source checks, addresses, network health): a
// provider the table doesn't name is off when it avoids unattended requests
// (libmangal.ProviderTraits.AvoidUnattended, MangaPlus: a lockout risk).
func (p ProviderSettings) Unattended(loaders []libmangal.ProviderLoader, provider string) bool {
	if v, ok := p[provider]; ok {
		return v != ProviderOff
	}
	l, _, ok := libmangal.FindLoader(loaders, provider)
	return !ok || !l.Info().Traits.AvoidUnattended
}

// UnattendedDefaults are a maintenance job's values of the providers the table doesn't
// name: off for those that avoid unattended requests.
func UnattendedDefaults(loaders []libmangal.ProviderLoader) ProviderSettings {
	p := ProviderSettings{}
	for _, l := range loaders {
		if l.Info().Traits.AvoidUnattended {
			p[l.Info().ID] = ProviderOff
		}
	}
	return p
}

// Override is the provider's own interval (schedule), empty for the kind's.
func (p ProviderSettings) Override(provider string) string {
	if v := p[provider]; v != ProviderOn && v != ProviderOff {
		return v
	}
	return ""
}

func validateDuration(s string) error {
	d, err := time.ParseDuration(s)
	if err == nil && d <= 0 {
		err = fmt.Errorf("%q isn't a positive duration", s)
	}
	return err
}

func validateCron(s string) error {
	_, err := cron.Parse(s)
	return err
}

// providersEntry is a table of provider id = on, off or an interval checked by valid; a
// provider it doesn't name is on (for the maintenance jobs: see Unattended).
func providersEntry(key string, defaults ProviderSettings, valid func(string) error, description string) *entry[map[string]any, ProviderSettings] {
	return reg(entry[map[string]any, ProviderSettings]{
		Key:         key,
		Default:     defaults,
		Description: description,
		Unmarshal: func(raw map[string]any) (ProviderSettings, error) {
			out := make(ProviderSettings, len(raw))
			for id, v := range raw {
				s, ok := v.(string)
				if !ok {
					return nil, fmt.Errorf("%q: expected a string, got %T", id, v)
				}
				s = strings.TrimSpace(s)
				if l := strings.ToLower(s); l == ProviderOn || l == ProviderOff {
					s = l
				}
				out[id] = s
			}
			return out, nil
		},
		Marshal: func(p ProviderSettings) (map[string]any, error) {
			raw := make(map[string]any, len(p))
			for id, s := range p {
				raw[id] = s
			}
			return raw, nil
		},
		Validate: func(p ProviderSettings) error {
			for id, s := range p {
				if s == ProviderOn || s == ProviderOff {
					continue
				}
				if err := valid(s); err != nil {
					return fmt.Errorf("%q: %q isn't on, off or an interval: %w", id, s, err)
				}
			}
			return nil
		},
	})
}

// Current is Get with the config file read again when it sets the key (and the environment
// doesn't), or the database's settings when they changed: a long-running mangal (serve)
// sees what another process wrote.
func (e *entry[Raw, Value]) Current() Value {
	if _, env := EnvVar(e.Key); env {
		return e.Get()
	}
	if StoredIn(e.Key) == StoredDB {
		refreshStore()
		return e.Get()
	}
	file := viper.New()
	file.SetFs(afs.Afero.Fs)
	file.SetConfigFile(Path)
	if err := file.ReadInConfig(); err != nil || !file.IsSet(e.Key) {
		return e.Get()
	}
	value, err := e.decode(file.Get(e.Key))
	if err != nil {
		return e.Get()
	}
	return value
}

var Jobs = configJobs{
	Check: configJobsCheck{
		Enabled: boolEntry("jobs.check.enabled", true,
			"Whether `mangal serve` checks the watches on their schedule (watch.schedule, a watch's own). Off, only manual checks run."),
		Providers: providersEntry("jobs.check.providers", ProviderSettings{}, validateCron,
			"Watch checks per provider id: off (the scheduler skips its watches), on, or a cron schedule of its own for its watches without one, e.g. mango-mangadex = \"0 */8 * * *\"."),
	},
	Sources: configJobsSources{
		Enabled: boolEntry("jobs.sources.enabled", true,
			"Whether `mangal serve` checks that the library sources are still on their providers (health L11) every health.source_check_interval."),
		Providers: providersEntry("jobs.sources.providers", ProviderSettings{}, validateDuration,
			"Source checks per provider id: off (never asked, `mangal health --network` included), on, or its own interval (a Go duration, e.g. mango-mangadex = \"336h\"). A provider that avoids unattended requests (MangaPlus: a lockout risk) is off unless set on."),
	},
	URLs: configJobsURLs{
		Enabled: boolEntry("jobs.urls.enabled", true,
			"Whether `mangal serve` looks up the web pages of the library sources without one (as `mangal library urls`) every jobs.urls.interval."),
		Interval: durationEntry("jobs.urls.interval", "168h",
			"How often `mangal serve` looks up the sources without a web page (only those, each at most once per interval), 168h a week. Read on each run.", false),
		Providers: providersEntry("jobs.urls.providers", ProviderSettings{}, validateDuration,
			"Source address lookups per provider id: off (never asked, `mangal library urls` included), on, or its own interval (a Go duration). A provider that avoids unattended requests (MangaPlus: a lockout risk) is off unless set on."),
	},
	Scan: configJobsScan{
		ChapterInfo: boolEntry("jobs.scan.chapter_info", false,
			"A library scan also reads the chapter info (pages, image formats and sizes) of the chapters that have none: each file's page headers are read, which takes a while on a big library. Off, a chapter's info is read when it's first shown or opened in the reader."),
	},
	Readers: configJobsReaders{
		Enabled: boolEntry("jobs.readers.enabled", true,
			"Whether `mangal serve` marks read what its users read on their connected readers (Komga, Kavita) every jobs.readers.interval."),
		Interval: durationEntry("jobs.readers.interval", "30m",
			"How often `mangal serve` asks the connected readers (Komga, Kavita) what was read since the last time, 15m at the shortest. Read on each run.", false),
	},
	Trackers: configJobsReaders{
		Enabled: boolEntry("jobs.trackers.enabled", true,
			"Whether `mangal serve` marks read what the trackers say its users read (those with read.from_trackers on) every jobs.trackers.interval."),
		Interval: durationEntry("jobs.trackers.interval", "24h",
			"How often `mangal serve` asks the trackers (AniList, Kitsu, MyAnimeList, MangaUpdates) for your lists, 1h at the shortest. Read on each run.", false),
	},
	Health: configJobsHealth{
		Providers: providersEntry("jobs.health.providers", ProviderSettings{}, validateDuration,
			"Network health checks (A2, a probe of each provider) per provider id: off (not asked) or on. A provider that avoids unattended requests (MangaPlus: a lockout risk) is off unless set on."),
	},
	DelayMin: durationEntry("jobs.delay_min", "1s",
		"Shortest pause between two requests to the same provider in the maintenance jobs (source checks, source addresses): a random one between this and jobs.delay_max, so the site doesn't see a beat.", false),
	DelayMax: durationEntry("jobs.delay_max", "3s",
		"Longest pause between two requests to the same provider in the maintenance jobs, see jobs.delay_min.", false),
}

// JobDelay is a random pause between jobs.delay_min and jobs.delay_max (read again), the
// one between two requests to a provider in the maintenance jobs.
func JobDelay() time.Duration {
	lo, err := time.ParseDuration(Jobs.DelayMin.Current())
	if err != nil {
		lo = time.Second
	}
	hi, err := time.ParseDuration(Jobs.DelayMax.Current())
	if err != nil || hi < lo {
		hi = lo
	}
	return lo + rand.N(hi-lo+1)
}
