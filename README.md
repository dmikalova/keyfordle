# keyforge-wordle

KeyFordle, the daily KeyForge card-guessing game, at
[keyfordle.keyforge.cards](https://keyfordle.keyforge.cards).

KeyFordle was created by the KFStats contributors
([Valnor280/KFStats](https://github.com/Valnor280/KFStats)). This repository
serves the game from Go, templ and Datastar. The rules and the wording are
upstream's. See [NOTICE](NOTICE).

## How it works

1. The first request of a day picks the day's card from the card pool and
   stores it in Postgres. The day changes at midnight in the player's time
   zone: the page writes the zone to the `tz` cookie, and the server reads it.
   Without the cookie, the day is the UTC date.
2. The search box asks the server for the cards whose names match.
3. The server checks each guess and answers with the hints. The page gets the
   day's card only when the player finds it or asks to see it.
4. The browser keeps each day's guesses in `localStorage`, under
   `keyfordle_<date>`. Each request sends them, and the server replays the
   game from them. A game saved by the old React page still loads.
5. A finished game adds to the day's totals once. The page shows the totals
   and the player's finishing rank.

The card pool is `internal/cards/cards.json`, embedded in the binary. Card
images come from the public keyforge.cards image bucket.

## Cards left out

The pool holds the actions, artifacts, creatures and upgrades of player decks.
`mage cards` records every other card in
[docs/excluded-cards.json](docs/excluded-cards.json), with the reason.
[docs/excluded-cards.md](docs/excluded-cards.md) gives each reason, its card
count, and what it takes to add those cards.

## Routes

| Route                                               | Purpose                                     |
| --------------------------------------------------- | ------------------------------------------- |
| `GET /`                                             | Today's game                                |
| `GET /d/YYYY-MM-DD`                                 | The game of a day                           |
| `GET /?date=YYYY-MM-DD`                             | An old day link: 301 to `/`                 |
| `POST /guess`                                       | Check a guess, or replay a game (SSE)       |
| `GET /search`                                       | The search results (SSE)                    |
| `GET /calendar?month=YYYY-MM`                       | One month of the day picker (HTML)          |
| `POST /stats`                                       | The player's own results (SSE)              |
| `POST /random`                                      | Go to a past day not played (SSE)           |
| `GET /random`                                       | Go to a random past day, without the script |
| `POST /api/feedback`                                | Post the feedback form to Discord           |
| `GET /api/decks/public/card_search/?search=&limit=` | Cards whose name matches, as upstream's API |
| `GET /api/decks/public/keyfordle_days/`             | The most played days, as upstream's API     |
| `GET /static/*`                                     | Embedded CSS, JS, fonts and images          |
| `GET /health`                                       | Liveness, no database                       |

The React page's `daily_card`, `keyfordle_stats` and
`record_keyfordle_completion` routes are gone: they sent the day's card to the
browser, or let any client count a game.

## Developing

```sh
mage ci:fix && mage ci:check # must print ALL GREEN
mage templ                   # after editing a .templ file
```

The page frame (the header, the menu, the dialogs and the date controls) and
the themes come from mklv-ui and keyforge-ui.

Run it against a local Postgres. Apply `db/schema.hcl` with Atlas first, then
write a config file:

```sh
echo '{"DATABASE_URL_TRANSACTION": "postgres://..."}' > tmp/config.json
go run ./cmd/keyforge-wordle -secrets tmp/config.json
```

The `internal/store` tests run against that database when
`KEYFORDLE_TEST_DATABASE_URL` names it, and skip otherwise.

`mage ui:check` plays a won game and a lost game in headless Chrome, at a desk
width, at 390px and at 360px, against that database. It needs Chrome:

```sh
KEYFORDLE_TEST_DATABASE_URL='postgres://...' mage ui:check
```

To check the deployed site, run the module without a database. It makes one
guess, so it adds no finished game to the totals:

```sh
go run -C uicheck . -base https://keyfordle.keyforge.cards -out "$PWD/tmp/ui"
```

Regenerate the card pool after a keyforge-data dataset publish. The command
reads vex's catalogs only for the sets that the dataset does not have yet:

```sh
mage cards -vex=../vex
```

## License

Apache-2.0, with portions under the MIT License. See [LICENSE](LICENSE) and
[NOTICE](NOTICE).
