# mangal

Download manga, keep the library up to date and read it, from the browser, the terminal or scripts.

> [!WARNING]
> **Work in progress.** Things change between versions, sometimes the data too (mangal migrates it on start).
> Back up mangal's data folder (`mangal path`) before updating.

> [!NOTE]
> **The web UI is the main way to use mangal.** New features get there first. The TUI still works, but it's behind:
> volumes, covers and Komga/Kavita, among others, are only in the web UI and the CLI for now.

[Features](#features) · [Install](#install) · [Quick start](#quick-start) · [Server](#server) · [Library](#library) · [Providers](#providers) · [Accounts](#accounts-and-metadata) · [Settings](#settings) · [Automation](#automation) · [Development](#development)

## Features

| | |
|---|---|
| **Search and download** | One provider or several at once, by title or id. CBZ, PDF, EPUB, ZIP, TAR or images, with `ComicInfo.xml` and `series.json` |
| **Library** | What's downloaded, whichever provider it came from: scan, merge, move to another provider, rename, retitle, trash and undo |
| **Volumes and covers** | Which volume each chapter is in, a folder or a file per volume, covers per volume and language |
| **Chapter versions** | Upscale, split spreads, convert to WebP or remove pages, with the other versions kept |
| **Watches** | New chapters downloaded on a schedule, with Discord notifications |
| **Reader** | In the browser, paged or webtoon, for downloaded and online chapters |
| **Progress** | Synced with AniList, Kitsu, MyAnimeList and MangaUpdates, and read from Komga and Kavita |
| **Health** | What's wrong in the library and the watches, each with its fix |
| **Server** | Web UI, JSON API and OPDS, with users, roles and API tokens |

## Install

You need Go 1.27 or newer, [just](https://github.com/casey/just) and Node (^22.18 or >=24.12, for the web UI):

```sh
git clone https://github.com/luevano/mangal.git
cd mangal
just install    # into $GOBIN, ~/go/bin by default
```

<details>
<summary>Without the web UI</summary>

Only Go is needed. The TUI, the CLI and the API work, the web UI isn't included:

```sh
go install github.com/luevano/mangal/v5@latest
```

</details>

<details>
<summary>Coming from v4</summary>

A v4 config (usually `~/.config/mangal/mangal.toml`) doesn't work with v5: its keys are ignored with a warning. Remove it.

</details>

## Quick start

```sh
mangal config set download.path ~/manga    # where the manga goes
mangal user rename mangal david            # the user made on the first start, an admin
mangal user passwd david                   # needed to log into the web UI
mangal web --open
```

`mangal web` serves the web UI on this machine. `mangal serve` also checks the watches on their schedule, see [Server](#server).

From the terminal, `mangal` alone opens the TUI (`?` shows each screen's keys, `,` the settings), and every command explains itself with `-h`:

```sh
mangal search dark gathering                   # every provider at once
mangal inline download -p mango-mangapill -q "One-Punch Man" -m exact -c 1-10
mangal library ls
```

Commands that change the library only list what they would do. `--apply` does it, and `mangal library undo` reverts it.

## Server

`mangal serve` serves the web UI, the API (`/api/v1`) and OPDS (`/opds`) on `127.0.0.1:6977` (`serve.host`, `serve.port`), and runs the watches and the other jobs.

<details>
<summary><b>Run it as a service</b></summary>

Copy [`mangal.service`](mangal.service) to `/etc/systemd/system/`, set `User` and mangal's path in it, then:

```sh
systemctl enable --now mangal
journalctl -u mangal -p warning    # only the warnings and errors
```

Behind a reverse proxy nothing needs setting; `serve.trusted_proxies` puts the clients' addresses in the logs. [`nginx.conf.example`](nginx.conf.example) is an nginx site for it.

For a second server (another library), give it its own config file with its own `data.path`, `cache.path`, `download.path` and `serve.port`, and run everything of it with `--config <file>`.

</details>

<details>
<summary><b>Watches</b>: keep mangas up to date</summary>

A watch downloads a manga's new chapters. They're checked every 4 hours by default (`watch.schedule`, a cron schedule; a watch can have its own).

```sh
mangal watch add mango-mangapill "One-Punch Man" --from 240    # chapters up to 240 count as read
mangal watch ls                          # last check, next check, errors
mangal watch check --dry-run             # what a check would download now
mangal watch hold 12 hiatus              # check once more, then pause
mangal watch move 12 mango-weebcentral   # another provider
mangal notify webhook                    # Discord messages for new chapters
```

Nothing runs at start: checks wait for the next tick. Missing older chapters can be filled in too, on their own schedule (`watch.gap_schedule`, off by default).

</details>

<details>
<summary><b>Jobs</b>: the other scheduled work</summary>

Checking that each manga is still on its provider, reading progress from Komga, Kavita and the trackers, library scans and more. Each can be run now, paused, or set per provider:

```sh
mangal jobs                       # every kind, its schedule and last run
mangal jobs run sources
mangal jobs pause check
mangal jobs set urls --schedule 336h --provider mango-weebcentral=off
```

</details>

<details>
<summary><b>Users, roles and API tokens</b></summary>

Read history, positions, searches and tracker logins belong to each user. The library, watches, jobs and settings are shared.

| Role | Can |
|---|---|
| `reader` | read the library, keep their place |
| `downloader` | also search the sites, read online and download |
| `manager` | also handle watches, library fixes, health and jobs |
| `admin` | everything: users, settings, logs |

```sh
mangal user add kid                       # a reader; --role for another
mangal user use kid                       # mangal on this machine is kid now
mangal token add phone --perms read       # an API token, for a program
mangal user roles --all                   # what each role and permission allows
```

The first start makes the user `mangal`, an admin without a password: the TUI and the CLI use it. A user without a password can't log in from the web UI.

</details>

<details>
<summary><b>API and OPDS</b></summary>

Every request logs in: people with their user (basic auth for OPDS readers), programs with an API token. [`web/openapi.yaml`](web/openapi.yaml) describes the API.

```sh
curl -H "Authorization: Bearer $TOKEN" 127.0.0.1:6977/api/v1/watches
curl -N -H "Authorization: Bearer $TOKEN" 127.0.0.1:6977/api/v1/events    # live events
mangal api status
```

</details>

<details>
<summary><b>Use a server from another machine</b></summary>

The TUI and the CLI can work on a server instead of this machine:

```sh
mangal connection add https://mangal.example.com --name home
mangal connection login home --user david
mangal connection use home
```

`--remote <connection>` and `--local` choose for a single run.

</details>

## Library

mangal keeps track of what's downloaded, whichever provider it came from. A chapter that's already there isn't downloaded again.

<details>
<summary><b>Everyday commands</b></summary>

```sh
mangal library ls
mangal library scan                             # find what was moved, deleted or added by hand
mangal library merge <keep> <other>             # one manga in two folders
mangal library move <id> <provider> <title>     # get it from another provider from now on
mangal library bind <id> --anilist 30013        # link its metadata
mangal library rename --chapters                # folders and files to the current name templates
mangal library rm <id>                          # to the trash
mangal library undo                             # revert the last operation
```

These only list the changes until you add `--apply` (`scan` updates mangal's records right away, never the files). Each operation first saves a copy of mangal's database, and nothing is overwritten.

Each manga folder has a `.libmangal.json`, so it's found again after a rename.

</details>

<details>
<summary><b>Volumes</b>: folders or files per volume</summary>

The volume of each chapter comes from its download, a lookup on a site, or you.

```sh
mangal library volume lookup 12                       # ask its site
mangal library volume tag -h                          # or set it by hand
mangal library volume layout 12 --layout folders      # a folder per volume
mangal library volume layout 12 --layout files        # a file per volume, once it's complete
```

`download.volume.layout` is the default for every manga, and each manga can have its own. The names come from `download.volume.name_template` (folders) and `download.volume.file_template` (files).

> [!IMPORTANT]
> Komga makes a series of each folder, so volume folders split the manga there. Komga and Kavita see each volume file as a new, unread book.

</details>

<details>
<summary><b>Covers</b></summary>

Covers come from the manga's providers and metadata sites, or from your own images. The ones not in use are kept in the manga's `.covers/` folder.

```sh
mangal library cover ls 12
mangal library cover fetch 12
mangal library cover add 12 ~/covers/vol1.jpg --volume 1
```

</details>

<details>
<summary><b>Chapters a provider can't give</b></summary>

Some chapters are listed but can't be downloaded: external, paid, or taken down. `providers.filter.show_unavailable_chapters` and `providers.filter.show_retired_chapters` show them. To get them from another provider, into the same folder and with the right titles:

```sh
mangal library fill 12 --from mango-mangapill,mango-weebcentral    # search both, list what matches
mangal library fill 12 --from mango-mangapill --id 2085/dark-gathering --chapters 1-67
```

Already downloaded chapters with poor titles ("Chapter 3") can take another provider's:

```sh
mangal library retitle 12 --from mango-mangadex
```

</details>

<details>
<summary><b>Chapter versions</b>: upscale, split, convert</summary>

A chapter can have several versions: a repack, or the same chapter from another provider. One is active (what readers see), the others are kept in `.versions/`.

```sh
mangal library version ls 12
mangal library version repack -h
mangal library version use -h
```

`download.process` does it to new downloads.

</details>

<details>
<summary><b>Health</b>: what needs fixing</summary>

```sh
mangal health              # each problem with the command that fixes it
mangal health --network    # also ask the providers and AniList
```

Without `--network` it makes no requests.

</details>

## Providers

Most are built in, from [mangoprovider](https://github.com/luevano/mangoprovider). `mangal providers ls` lists them.

<details>
<summary><b>Lua providers</b></summary>

A provider can also be a Lua script: a folder with a `main.lua` (the scraper) and a `mangal.toml` (its metadata) in `$XDG_CONFIG_HOME/mangal/providers`. [saturno](https://github.com/luevano/saturno) has examples.

```sh
mangal providers new --id mysite --website https://example.com
```

In its `mangal.toml`:

- `rate_limits = [{ rate = "1/2s", match = "site.com", burst = 1 }]`: request limits (`match` and `burst` are optional)
- `[[history]]`: old ids of a renamed provider
- `[[settings]]`: its own settings
- `icon = "https://..."`: its icon, when the site's `/favicon.ico` isn't it

</details>

<details>
<summary><b>Renamed providers</b></summary>

An old id keeps working, with a warning. `mangal migrate` lists what's saved under old ids, `--apply` moves it. A moved watch may need the manga on the new site: `mangal watch move <id>`.

</details>

## Accounts and metadata

Metadata comes from AniList, then Kitsu, MyAnimeList (once set up) and MangaUpdates when the ones before find nothing, or from the provider. No account is needed for it.

<details>
<summary><b>Log in</b></summary>

`mangal accounts` shows every account. In the web UI they're under Accounts.

| | Command | Needs |
|---|---|---|
| AniList | `mangal anilist` | an API client of yours |
| Kitsu | `mangal kitsu` | name and password |
| MyAnimeList | `mangal myanimelist` | an API client of yours |
| MangaUpdates | `mangal mangaupdates` | name and password |

- **No browser on that machine:** `mangal anilist login` and `mangal myanimelist login` print the address to open, and take the one you end on.
- **AniList without a callback:** register the client with the redirect URL `https://anilist.co/api/v2/oauth/pin` and use `mangal anilist login --pin`.
- **MyAnimeList client:** register it at <https://myanimelist.net/apiconfig> (App Type "other", redirect URL `http://localhost:6969/oauth/mal/callback`), then `mangal myanimelist client`.
- **On a server:** log into AniList and MyAnimeList once from mangal on the server, which saves the API client. After that, each user can log in from the web UI.

</details>

<details>
<summary><b>Sync what you read</b></summary>

Only the mangas you track are synced, with the trackers turned on in `read.history.*`:

```sh
mangal library track 12 al           # al, kt, mal or mu
mangal library track reads -h        # mark read here what the trackers have
```

Komga and Kavita can tell mangal what you read there. Nothing is written to them:

```sh
mangal reader connect komga http://192.168.1.10:25600
mangal reader sync
```

`mangal --incognito` records and syncs nothing for that run.

</details>

<details>
<summary><b>When the metadata is of the wrong manga</b></summary>

Give the right ids, to a library manga or to a provider's:

```sh
mangal library bind 12 --anilist 74347 --kitsu 24147
mangal bind mango-mangapill "One-Punch Man" --anilist 74347
```

The first linked site gives the metadata (AniList, Kitsu, MyAnimeList, MangaUpdates), the others are backups.

</details>

## Settings

Change them in the web UI (Config), the TUI (`,`) or with:

```sh
mangal config info                              # every setting, explained
mangal config set download.path ~/manga
```

<details>
<summary><b>Where they're kept, and which one wins</b></summary>

- **`mangal.toml`** has what's about this machine: paths, logging, the server's address, the TUI's look. `mangal config write` creates it, with the defaults as comments.
- **mangal's database** has the rest (library, providers, metadata, watches, jobs), so every mangal on the same data does the same.

A command's flag wins over an environment variable, which wins over the saved value. A variable is `MANGAL_` and the key in upper case, with `_` for `.` and `-`: `MANGAL_DOWNLOAD_PATH`. A secret can come from a file: `MANGAL_<KEY>_FILE`.

`mangal config clean` finds keys mangal no longer uses.

Logins, API clients, tokens and the Discord webhook aren't settings: they're kept in mangal's data, or in the OS keyring with `auth.keyring`.

</details>

<details>
<summary><b>Name templates</b></summary>

Folders and files are named by the `download.*.name_template` settings and `download.volume.file_template`, as Go [text/template](https://pkg.go.dev/text/template)s.

```sh
mangal templates funcs                                                  # the extra functions
mangal templates exec '{{ sanitizeWindows .Test }}' -V '{"Test":"asdfg<>:?"}'    # try one
```

After changing one, `mangal library rename --chapters` renames what's already there.

</details>

## Automation

<details>
<summary><b>Inline</b>: one command, no questions</summary>

```sh
mangal inline json -p mango-mangapill -q "Tengoku Daimakyou" -m exact -c 10-15 --chapter-populate
mangal inline download -p mango-mangapill -q "Tengoku Daimakyou" -m exact -c 10-15 -f CBZ
```

`json` prints what `download` would get. `-c` takes `all`, `first`, `last`, a number, a range (`10-15`, `-5`, `30-`), `@text@` (titles with it), `new` (after the last one in the library), `unread`, or several separated by commas.

Each result has its `metadata` and `metadata_source` (`anilist`, `kitsu`, `mal` or `provider`). The `anilist` and `anilist_bad_match` fields are kept for older scripts.

</details>

<details>
<summary><b>Lua scripts</b></summary>

```sh
mangal script -f run.lua -p mango-mangapill -V "title=tengoku"
```

This `run.lua` searches, asks which manga, and prints its chapters as JSON:

```lua
local mangal = require('mangal')
local client = mangal.client
local fzf = mangal.prompt.fzf
local json = mangal.json

local mangas = client.search_mangas(Vars.title) -- search with the given title
local volumes = client.manga_volumes(fzf.find_one(mangas, function(manga)
  return manga:info().title
end)) -- select the first manga

local chapters = {}

-- get all chapters of the manga
for _, volume in ipairs(volumes) do
  for _, chapter in ipairs(client.volume_chapters(volume)) do
    table.insert(chapters, chapter)
  end
end

-- chapters encoded in json format for later use, e.g. pipe to jq
json.print(chapters)
```

</details>

## Development

<details>
<summary><b>Build and generate</b></summary>

```sh
just run          # run it without installing
just build        # ./mangal, with the web UI
just test
just generate     # after changing the API, enums or assets
```

`just generate` needs [`oapi-codegen`](https://github.com/oapi-codegen/oapi-codegen) and [`enumer`](https://github.com/dmarkham/enumer):

```sh
go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest
go install github.com/dmarkham/enumer@latest
```

The web UI is only embedded with `-tags webui`, which the `just` recipes use. [GoReleaser](https://goreleaser.com) is set up in `.goreleaser.yaml`; `meta.Version` has to match the tag.

</details>

mangal is a fork of [metafates/mangal@v5](https://github.com/metafates/mangal/tree/v5), built on forks of the [mangalorg](https://github.com/mangalorg) suite:

- [libmangal](https://github.com/luevano/libmangal): the engine (providers, downloads, metadata)
- [mangoprovider](https://github.com/luevano/mangoprovider): the built-in providers, with [mangodex](https://github.com/luevano/mangodex) and [mangoplus](https://github.com/luevano/mangoplus)
- [luaprovider](https://github.com/luevano/luaprovider): the Lua providers, with [gopher-luadoc](https://github.com/luevano/gopher-luadoc)
- [saturno](https://github.com/luevano/saturno): example Lua providers
