# keyforge-wordle

Conventions for this repository.

## Validation

Run `mage ci:fix && mage ci:check` before calling work done. It must print
`ALL GREEN`. The build step also fails when a `.templ` file changed without
`mage templ`. Run `mage ui:check` before you push a change to the page, the
CSS or the JS (README: Developing).

## Package layout

| Path                  | Role                                                   |
| --------------------- | ------------------------------------------------------ |
| `cmd/keyforge-wordle` | The Cloud Run entrypoint: load, connect, serve         |
| `internal/cards`      | The embedded card pool: lookup, search, the daily pick |
| `internal/catalog`    | Building the pool from keyforge-data (`mage cards`)    |
| `internal/config`     | Reading `/secrets/config.json` and validating it       |
| `internal/game`       | The rules: compare, replay, share text, player stats   |
| `internal/server`     | The routes, the guess check and the cross-origin check |
| `internal/store`      | The Postgres queries                                   |
| `internal/web`        | templ pages, view models and the embedded static files |
| `uicheck`             | The browser checks of `mage ui:check` (own Go module)  |
| `db/schema.hcl`       | The Atlas schema that CI applies to Supabase           |

## Rules

- **The page never gets the day's card early.** The server checks each guess
  and sends the card only after a win or Show answer. Do not add a route or a
  signal that sends it sooner.
- **The game stays upstream's.** The rules in `internal/game` and the wording
  in `internal/web` follow KFStats' KeyFordle. A change to the game goes in its
  own commit and names the upstream behavior it changes.
- **Saved games stay compatible.** The browser keeps a game under
  `keyfordle_<date>` in upstream's GameState shape (`game.Saved`), and marks a
  counted game with `keyfordle_completed_<date>`. Do not rename a key or a
  field without a migration in `static/js/keyfordle.js`.
- **Commit the generated templ code.** Run `mage templ` after editing a
  `.templ` file.
- **The frame and the themes come from keyforge-ui and mklv-ui.** Do not
  add a header, a footer, a dialog, a theme file or a calendar here.
  `web.Site` gets them from `kfui.NewSite`. The date controls are
  `layout.DateNavBar`. `keyfordle.js` sets the status hook of the calendar.
  The feedback, the tz cookie (`tz.js` and `localday`), the static files and
  the request limits are mklv-ui packages.
- **Keep the KFStats credit.** The MIT License asks for it. It is in the
  About dialog (`web.CreditKFStats`).
- **The database decides who wins.** The day's card is claimed with an insert
  that does nothing on conflict, then read back. A finished game is one
  `UPDATE ... RETURNING`. Do not replace either with a read followed by a write.
- **`/health` never touches the database.**
- **Never hand-edit `internal/cards/cards.json` or `docs/excluded-cards.*`.**
  Run `mage cards`. It writes the pool and the excluded list from the
  keyforge-data dataset, in Go's indented JSON. It reads vex's
  catalogs only for the sets that the dataset does not have yet. Run it again
  after a dataset publish adds a set. Every card lands in exactly one of the
  two; a new kind of card to leave out gets a `Reason`, a
  section in `internal/catalog/doc.go`, and a case in the catalog tests.
  Card names keep Master Vault's spelling, typos included, so the spell check
  skips the generated `internal/cards/cards.json` and `docs/excluded-cards.json`
  (`tools.misspell.exclude` in `mklv.config.json`).
- **Image paths follow vex's importer:** `<set-slug>/<number><ext>`, or
  `<number>-<name-slug><ext>` when two cards in one set share a number, under
  `images/cards/` in the `mklv-keyforge-cards-public` bucket. The base URL and
  the extension are `ImageBaseURL` and `ImageExt` in `internal/catalog`;
  change them there and run `mage cards`. `mage images <dir>` converts
  the importer's PNGs to WebP at quality 85 and uploads them; the PNG
  originals go to the private `mklv-keyforge-cards` bucket. A card whose
  image fails to load shows `internal/web/static/img/image-missing.svg`.

## Search engines

- `robots.txt` is the public policy of mklv-ui `robots`. It ends with the
  `Sitemap:` line of this host.
- `/sitemap.xml` comes from mklv-ui `sitemap`. It lists `/` only. It has no
  `lastmod`, because the site knows no real content date. Do not add a fake
  date.
- Every game page has a canonical link: `web.Origin` and the routed path
  (`PageView.Path`), with no query. Do not use `r.Host`: a Cloud Run host
  must not leak into a page.
- A day is `/d/YYYY-MM-DD`, and it is its own canonical page. `/` stays `/`.
  An old `/?date=` link gets 301 to `/`. A day page has the date in its
  title and description.
- `og:url` uses the canonical value. A 404 page has no canonical link.

## Talking to Supabase

The connection string is the transaction pooler on port 6543. That pooler
hands a different backend to each statement, so prepared statements do not
survive. `internal/store` sets `pgx.QueryExecModeSimpleProtocol` and zeroes
both caches. Do not remove those lines.

Migrations run in CI, not at boot. CI finds `db/schema.hcl`, reads
`DATABASE_URL_SESSION` from the `keyforge-wordle-config` secret and runs
`atlas schema apply` against the `keyforge_wordle` schema. It refuses to drop.
