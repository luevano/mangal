package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/storage"
)

// ProcessingProfile is a named Processing to pick instead of setting each step (MANGA-102):
// a global one (everyone's, changed by an admin) or a user's own (only they see it). A
// manga's processing or the server's default (download.process.profile) refer to one by
// its id: changing the profile changes theirs.
type ProcessingProfile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Global is everyone's; else it's Owner's.
	Global     bool       `json:"global"`
	Owner      string     `json:"owner,omitempty"`
	Processing Processing `json:"processing"`
	Created    time.Time  `json:"created"`
	Updated    time.Time  `json:"updated"`
	// UsedBy are the library mangas whose processing is this profile, Default is whether
	// it's the server's default.
	UsedBy  []ProfileUse `json:"used_by,omitempty"`
	Default bool         `json:"default,omitempty"`
}

// ProfileUse is a library manga using a processing profile.
type ProfileUse struct {
	Manga int64  `json:"manga"`
	Title string `json:"title"`
}

func profileOf(p storage.Profile) (ProcessingProfile, error) {
	out := ProcessingProfile{ID: p.ID, Name: p.Name, Global: p.User == "", Owner: p.User, Created: p.Created, Updated: p.Updated}
	if err := json.Unmarshal([]byte(p.Processing), &out.Processing); err != nil {
		return out, fmt.Errorf("processing profile %q: %w", p.Name, err)
	}
	return out, nil
}

// resolveProcessing is p with its profile's steps when it refers to one (Profile kept),
// p itself otherwise; a profile that's gone is an error.
func resolveProcessing(db *storage.DB, p Processing) (Processing, error) {
	if p.Profile == 0 {
		return p, nil
	}
	sp, err := storage.Profiles{DB: db}.Get(p.Profile)
	if errors.Is(err, storage.ErrProfileNotFound) {
		return p, &NotFoundError{What: fmt.Sprintf("processing profile %d is gone: pick another processing", p.Profile)}
	}
	if err != nil {
		return p, err
	}
	prof, err := profileOf(sp)
	if err != nil {
		return p, err
	}
	out := prof.Processing
	out.Profile = p.Profile
	return out, nil
}

// defaultProcessingOf is the server's default processing of new chapters: its profile's
// (download.process.profile) when set, else the download.process.* keys'.
func defaultProcessingOf(db *storage.DB) (Processing, error) {
	if id := config.Download.Process.Profile.Get(); id != 0 {
		return resolveProcessing(db, Processing{Profile: int64(id)})
	}
	return DefaultProcessing(), nil
}

// visibleProfile is the profile with the id when ctx's user may use it (a global one or
// their own), not found otherwise.
func (c *Core) visibleProfile(ctx context.Context, id int64) (ProcessingProfile, error) {
	sp, err := c.env.Storage.Profiles().Get(id)
	if errors.Is(err, storage.ErrProfileNotFound) || err == nil && sp.User != "" && sp.User != c.user(ctx) {
		return ProcessingProfile{}, &NotFoundError{What: fmt.Sprintf("no processing profile %d", id)}
	}
	if err != nil {
		return ProcessingProfile{}, err
	}
	return profileOf(sp)
}

// requestProcessing is p as a request gives it, resolved: its profile one ctx's user may
// use, the steps checked.
func (c *Core) requestProcessing(ctx context.Context, p Processing) (Processing, error) {
	if p.Profile != 0 {
		prof, err := c.visibleProfile(ctx, p.Profile)
		if err != nil {
			return p, err
		}
		out := prof.Processing
		out.Profile = p.Profile
		return out, nil
	}
	return p, p.Validate()
}

// profileUses are who uses the profile: the mangas and whether it's the default.
func (c *Core) profileUses() (map[int64][]ProfileUse, int64, error) {
	list, err := c.env.Storage.Library().MangaProcessings()
	if err != nil {
		return nil, 0, err
	}
	out := map[int64][]ProfileUse{}
	for _, m := range list {
		if p, err := processingOf(m.Processing); err == nil && p != nil && p.Profile != 0 {
			out[p.Profile] = append(out[p.Profile], ProfileUse{Manga: m.ID, Title: m.Title})
		}
	}
	return out, int64(config.Download.Process.Profile.Get()), nil
}

func (l localVersions) Profiles(ctx context.Context) ([]ProcessingProfile, error) {
	c := l.core
	list, err := c.env.Storage.Profiles().List(c.user(ctx))
	if err != nil {
		return nil, err
	}
	uses, def, err := c.profileUses()
	if err != nil {
		return nil, err
	}
	out := make([]ProcessingProfile, 0, len(list))
	for _, sp := range list {
		p, err := profileOf(sp)
		if err != nil {
			return nil, err
		}
		p.UsedBy, p.Default = uses[p.ID], p.ID == def
		out = append(out, p)
	}
	return out, nil
}

// checkProfile checks a profile's name and steps (no profile of its own).
func checkProfile(name string, p Processing) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", invalid("give the profile a name")
	}
	if p.Profile != 0 {
		return "", "", invalid("a profile's steps can't be another profile")
	}
	if err := p.Validate(); err != nil {
		return "", "", err
	}
	data, err := json.Marshal(p)
	return name, string(data), err
}

func profileErr(err error) error {
	if errors.Is(err, storage.ErrProfileExists) {
		return invalid("%s", err)
	}
	return err
}

func (l localVersions) AddProfile(ctx context.Context, p ProcessingProfile) (ProcessingProfile, error) {
	name, data, err := checkProfile(p.Name, p.Processing)
	if err != nil {
		return ProcessingProfile{}, err
	}
	sp := storage.Profile{Name: name, Processing: data}
	if !p.Global {
		sp.User = l.core.user(ctx)
	}
	sp, err = l.core.env.Storage.Profiles().Add(sp)
	if err != nil {
		return ProcessingProfile{}, profileErr(err)
	}
	return profileOf(sp)
}

func (l localVersions) SetProfile(ctx context.Context, id int64, name string, p Processing) (ProcessingProfile, error) {
	if _, err := l.core.visibleProfile(ctx, id); err != nil {
		return ProcessingProfile{}, err
	}
	name, data, err := checkProfile(name, p)
	if err != nil {
		return ProcessingProfile{}, err
	}
	sp, err := l.core.env.Storage.Profiles().Update(id, name, data)
	if err != nil {
		return ProcessingProfile{}, profileErr(err)
	}
	// its upscaler may be another now
	l.core.SyncUpscalerWatches()
	return profileOf(sp)
}

func (l localVersions) RemoveProfile(ctx context.Context, id int64) error {
	c := l.core
	prof, err := c.visibleProfile(ctx, id)
	if err != nil {
		return err
	}
	uses, def, err := c.profileUses()
	if err != nil {
		return err
	}
	var users []string
	if def == id {
		users = append(users, "the server's default ("+config.Download.Process.Profile.Key+")")
	}
	for _, u := range uses[id] {
		users = append(users, fmt.Sprintf("%q (%d)", u.Title, u.Manga))
	}
	if len(users) != 0 {
		return invalid("processing profile %q is in use, pick another processing for: %s", prof.Name, strings.Join(users, ", "))
	}
	// shortcut: a manga made to use it between the check and the removal fails loudly at its next download
	return c.env.Storage.Profiles().Remove(id)
}
