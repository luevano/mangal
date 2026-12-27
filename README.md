# mangal

A manga downloader, library manager and reader that you run on your own server or computer and open in the browser.

It downloads from many sites and checks them for new chapters on a schedule. You can read downloaded chapters, or read online without downloading, and it keeps your place across devices. It tracks what you read on AniList, Kitsu, MyAnimeList and MangaUpdates.

It also keeps the library in order. It groups chapters into volumes, gets covers and metadata, finds missing chapters, and can upscale or convert pages. Each person can have their own user, and the files work with Komga, Kavita and other readers.

> [!WARNING]
> **Work in progress.** Settings and data can change between versions. mangal migrates your data when a new version starts, so back up its data folder (`mangal path` prints it) before updating.

> [!NOTE]
> **Use the web UI.** New features are built there first. The terminal UI (TUI) works but is missing features such as volumes, covers and Komga/Kavita.

> [!IMPORTANT]
> **Coming from v4?** Delete your old config, usually `~/.config/mangal/mangal.toml`. v5 ignores its settings.

[Install](#install) · [Features](#features) · [Server](#server) · [Library](#library) · [Providers](#providers) · [Accounts](#accounts) · [Settings](#settings) · [Command line](#command-line) · [Development](#development)

## Install

You need [Go](https://go.dev/dl/) 1.27 or newer, [Node](https://nodejs.org) 22.18+ or 24.12+, and [just](https://github.com/casey/just). There are no ready-made builds yet.

**1. Build and install mangal with the web UI:**

```sh
git clone https://github.com/luevano/mangal.git
cd mangal
just install
```

This puts `mangal` in `~/go/bin`. Make sure that folder is in your `PATH`.

**2. Choose where the manga goes and set a password:**

```sh
mangal config set download.path ~/manga
mangal user passwd mangal
```

`mangal` is the first user, an admin. To use another name, run `mangal user rename mangal <name>`.

**3. Start it:**

```sh
mangal serve
```

Open <http://127.0.0.1:6977> and log in. To open it from other devices, run `mangal config set serve.host 0.0.0.0` and restart.

To keep it running after a reboot, see [Run it as a service](#run-it-as-a-service).

**Update:**

```sh
git pull
just install
```

Then restart `mangal serve`.

**Without the web UI:** `go install github.com/luevano/mangal/v5@latest` needs only Go. You get the TUI, the commands and the API.

## Features

- **Search and download** from one provider or several at once, as CBZ, PDF, EPUB, ZIP, TAR or plain images. `ComicInfo.xml` and `series.json` are included for other readers.
- **Watch** a manga to download its new chapters on a schedule, with Discord notifications.
- **Read** in the browser, page by page or as a webtoon. mangal can download the next chapters while you read.
- **Organize** the library: merge, rename, change provider, fix titles. Deleted files go to the trash, and changes can be undone.
- **Volumes and covers:** group chapters in a folder or a file per volume, and pick a cover for each one.
- **Process pages:** upscale, split double pages, convert to WebP. The original is kept.
- **Sync progress** with AniList, Kitsu, MyAnimeList and MangaUpdates, and import it from Komga and Kavita.
- **Health checks** list what's wrong in the library and how to fix it.
- **Share it:** users with their own permissions, an API, and OPDS for reading apps.

### Screenshots

> [!NOTE]
> The mangas in these screenshots are made up.

<table>
  <tr>
    <td><img src="docs/screenshots/manga.webp" alt="A manga's page"><br>A manga</td>
    <td><img src="docs/screenshots/reader.webp" alt="The reader"><br>Reader</td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/volumes.webp" alt="Chapters by volume"><br>Volumes</td>
    <td><img src="docs/screenshots/covers.webp" alt="The covers of a manga"><br>Covers</td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/watches.webp" alt="Watched mangas"><br>Watches</td>
    <td><img src="docs/screenshots/health.webp" alt="Health findings"><br>Health</td>
  </tr>
</table>

## Server

`mangal serve` runs the web UI, the API and OPDS on port 6977, checks the watches and runs the other scheduled jobs. `mangal web` runs only the web UI, without the schedule.

### Run it as a service

On Linux with systemd, copy the program and [`mangal.service`](mangal.service):

```sh
sudo cp ~/go/bin/mangal /usr/local/bin/
sudo cp mangal.service /etc/systemd/system/
```

Edit `/etc/systemd/system/mangal.service`:

- `User`: the user that runs mangal
- `BindPaths`: that user's home
- `ReadWritePaths`: your manga folder

Then start it:

```sh
sudo systemctl enable --now mangal
journalctl -u mangal
```

The service uses the settings and data of the user it runs as, so do step 2 of the install as that user.

Behind a reverse proxy, start from [`nginx.conf.example`](nginx.conf.example). Set `serve.trusted_proxies` to the proxy's address so the logs and the login limit see each visitor's own address.

### Users and permissions

Each user has their own reading history, progress and tracker accounts. The library, watches and settings are shared.

| Role | Can |
|---|---|
| `reader` | read the library |
| `downloader` | also search the sites, read online and download |
| `manager` | also manage watches, the library and jobs |
| `admin` | everything, including users and settings |

Add users in the web UI under Users, or with `mangal user add <name> --role downloader`. You can also pick permissions one by one. For example, take `online` away from someone who should download but not read online.

Reading online makes your server fetch pages from the sites, so it has limits:

| Setting | Default | |
|---|---|---|
| `serve.online.chapters_per_hour` | 30 | chapters each user can open per hour |
| `serve.online.per_user` | 3 | pages fetched at once for each user |
| `serve.online.total` | 10 | pages fetched at once for everyone |
| `serve.reader_ahead` | `library` | load the next chapter early: `off`, `library` (downloaded chapters only) or `all` |

### Download ahead

mangal can download the next chapters of a library manga while someone reads it in the browser. It's off by default. Set how many chapters for every manga, or for one:

```sh
mangal config set download.ahead 3
mangal library ahead 12 5         # this manga's own number, 0 for none
mangal library ahead 12 default   # back to download.ahead
```

They are normal downloads from the manga's current provider, so its processing and volumes apply. Any user who can read the library starts them, even without the download permission.

### Watches and jobs

A watch downloads a manga's new chapters. mangal checks every 4 hours; change it with `watch.schedule`, or per watch.

```sh
mangal watch add mango-mangapill "One-Punch Man" --from 240   # treat chapters up to 240 as read
mangal watch ls
mangal watch check --dry-run                                  # show what it would download
mangal notify webhook                                         # Discord messages
```

`mangal jobs` lists the other scheduled work, such as library scans and progress sync. You can run, pause or reschedule each job there or in the web UI.

### API and OPDS

The API is at `/api/v1`, described in [`web/openapi.yaml`](web/openapi.yaml). Make a token with `mangal token add <name>`:

```sh
curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:6977/api/v1/watches
```

For reading apps, OPDS is at `/opds`. Log in with your mangal user and password.

### Control a server from another machine

The TUI and the commands can work on a remote server:

```sh
mangal connection add https://mangal.example.com --name home
mangal connection login home --user david
mangal connection use home
```

Add `--local` to a command to run it on this machine.

## Library

Everything here is also in the web UI, on the library page and each manga's page.

Commands that change your files only show the plan. Add `--apply` to do it, and `mangal library undo` to revert it.

```sh
mangal library ls
mangal library scan                           # find files you moved, added or deleted yourself
mangal library merge <keep> <other>           # join two folders of the same manga
mangal library move <id> <provider> <title>   # download from another provider from now on
mangal library rename --chapters              # apply the current name templates
mangal library rm <id>                        # move to the trash
mangal health                                 # list problems and their fixes
```

`scan` updates mangal's records right away and never changes your files.

### Volumes

mangal gets each chapter's volume from the download or a site, or you can set it. Then it can group the files:

```sh
mangal library volume lookup 12                    # ask a site for the volumes
mangal library volume layout 12 --layout folders   # a folder per volume
mangal library volume layout 12 --layout files     # a file per complete volume
```

`download.volume.layout` sets the default for every manga.

> [!IMPORTANT]
> Komga shows each volume folder as a separate series. Komga and Kavita treat a new volume file as an unread book.

### Chapters a provider can't give

Some chapters are listed but can't be downloaded, because they were removed, cost money or are on another site. Get them from another provider:

```sh
mangal library fill 12 --from mango-mangapill,mango-weebcentral
```

If a provider has bad chapter titles, such as "Chapter 3", take them from another one with `mangal library retitle 12 --from mango-mangadex`.

### Upscale, split and convert

`mangal library version repack` makes a new version of a chapter and keeps the old one in `.versions/`. Set `download.process` to do it to every download. Upscaling needs waifu2x or Real-ESRGAN installed.

## Providers

A provider is a site mangal can download from. `mangal providers ls` lists the built-in ones, which come from [mangoprovider](https://github.com/luevano/mangoprovider).

If a provider was renamed, its old id still works but shows a warning. Run `mangal migrate` to see what uses the old id, and `mangal migrate --apply` to update it.

<details>
<summary>Write your own provider in Lua</summary>

A Lua provider is a folder in `~/.config/mangal/providers` with a `main.lua` (the scraper) and a `mangal.toml` (its details). Create one with:

```sh
mangal providers new --id mysite --website https://example.com
```

Optional keys in its `mangal.toml`:

| Key | |
|---|---|
| `rate_limits = [{ rate = "1/2s", match = "site.com", burst = 1 }]` | how fast it can send requests |
| `[[settings]]` | settings of its own |
| `[[history]]` | old ids, if you rename it |
| `icon = "https://..."` | its icon, if the site's `/favicon.ico` is wrong |

See [saturno](https://github.com/luevano/saturno) for examples.

</details>

## Accounts

You don't need an account to download or to get metadata. Log in to sync what you read. In the web UI, go to Accounts.

| Site | Command | You need |
|---|---|---|
| AniList | `mangal anilist` | an API client |
| Kitsu | `mangal kitsu` | your name and password |
| MyAnimeList | `mangal myanimelist` | an API client |
| MangaUpdates | `mangal mangaupdates` | your name and password |

On a server, an admin sets up the AniList and MyAnimeList API clients once. After that, each user logs in from the web UI.

<details>
<summary>Create the API clients</summary>

**MyAnimeList:** register one at <https://myanimelist.net/apiconfig> with App Type "other" and redirect URL `http://localhost:6969/oauth/mal/callback`. Then run `mangal myanimelist client`.

**AniList:** register one at <https://anilist.co/settings/developer>. If the machine has no browser, use the redirect URL `https://anilist.co/api/v2/oauth/pin` and run `mangal anilist login --pin`.

Without a browser, `mangal anilist login` and `mangal myanimelist login` print an address. Open it on any device, then paste back the address you end on.

</details>

Only manga you track is synced. Turn tracking on in the manga's page, or with `mangal library track`.

To import what you read in Komga or Kavita, connect it in the web UI or run:

```sh
mangal reader connect komga http://192.168.1.10:25600
```

mangal never writes to them.

**Wrong metadata?** Give the right id with `mangal library bind 12 --anilist 74347`, or click the site's badge on the manga's page.

## Settings

Change them in the web UI (the gear at the top right) or with:

```sh
mangal config info                      # every setting, explained
mangal config set download.path ~/manga
```

Settings about the machine, such as paths and the server's address, are in `mangal.toml`. The others are in mangal's database.

You can also use environment variables. `MANGAL_DOWNLOAD_PATH` sets `download.path`, and `MANGAL_<SETTING>_FILE` reads the value from a file, for secrets. A command's flag wins over a variable, and a variable wins over a saved setting.

Folder and file names are [Go templates](https://pkg.go.dev/text/template), set in `download.*.name_template`. The web UI shows a preview while you edit one. To rename what you already have, run `mangal library rename --chapters`.

## Command line

`mangal` alone opens the TUI. Press `?` for the keys. Every command has help with `-h`.

```sh
mangal search dark gathering     # search every provider
mangal inline download -p mango-mangapill -q "One-Punch Man" -m exact -c 1-10
mangal inline json -p mango-mangapill -q "One-Punch Man" -m exact -c 1-10
```

`inline` is for scripts and asks no questions. `json` prints what `download` would get. `-c` takes `all`, `first`, `last`, `new`, `unread`, a number, a range (`10-15`, `30-`) or several separated by commas.

<details>
<summary>Lua scripts</summary>

Run one with `mangal script -f run.lua -p mango-mangapill -V "title=tengoku"`. This one searches, asks you to pick a manga and prints its chapters as JSON:

```lua
local mangal = require('mangal')
local client = mangal.client
local fzf = mangal.prompt.fzf
local json = mangal.json

local mangas = client.search_mangas(Vars.title)
local manga = fzf.find_one(mangas, function(manga)
  return manga:info().title
end)

local chapters = {}
for _, volume in ipairs(client.manga_volumes(manga)) do
  for _, chapter in ipairs(client.volume_chapters(volume)) do
    table.insert(chapters, chapter)
  end
end

json.print(chapters)
```

</details>

## Development

```sh
just run        # build the web UI if needed and run mangal
just build      # build ./mangal with the web UI
just test
just generate   # after changing the API, enums or assets
```

`just generate` needs two more tools:

```sh
go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest
go install github.com/dmarkham/enumer@latest
```

The web UI is only included with the build tag `webui`, which the `just` commands set.

mangal is a fork of [metafates/mangal](https://github.com/metafates/mangal/tree/v5). It uses these projects, forks of the [mangalorg](https://github.com/mangalorg) ones where they existed:

- [libmangal](https://github.com/luevano/libmangal): downloads, formats and metadata
- [mangoprovider](https://github.com/luevano/mangoprovider): the built-in providers, with [mangodex](https://github.com/luevano/mangodex) and [mangoplus](https://github.com/luevano/mangoplus)
- [luaprovider](https://github.com/luevano/luaprovider): the Lua providers, with [gopher-luadoc](https://github.com/luevano/gopher-luadoc)
- [saturno](https://github.com/luevano/saturno): example Lua providers
