# Context

The vocabulary of this repository.

## Card pool

The cards a player can guess and the day can pick: every action, artifact,
creature and upgrade of a player deck in vex's set catalogs, one per name.

## Excluded card

A catalog card the pool leaves out, with its reason: gigantic creatures (both
halves), evil twins, token creatures, archon powers, prophecies, the tide and
the Keyraken adventure deck. `docs/excluded-cards.json` lists them.

## First printing

The set a pool card comes from: the first set in release order that printed
it. Its house, rarity, expansion and image come from that set.

## Day

One calendar date. A day has one card and the totals of the games finished on
it. Every player gets the same card on the same date. The first request of the
day stores the card.

## Today

The player's local date. The page writes the browser's IANA time zone name to
the `tz` cookie, and the server takes today from it. Without a valid cookie,
today is the UTC date. So a new card comes at midnight in the player's zone.
A day opens once it has started somewhere on Earth, at UTC+14. The server
refuses a later day.

## Saved game

One day's game in the browser's `localStorage`, under `keyfordle_<date>`:
the guesses with their hints, and whether the player won, continued or asked
to see the card. It holds the day's card only once the page shows it. The
server never stores it; each request sends the guesses, and the server
replays the game.

## Daily pick

The rule that chooses a new day's card, kept from upstream: the MD5 of the
date as `YYYYMMDD`, read as an integer, modulo the pool size, indexes the pool
in name order.

## Finished game

A game the player won, or lost after six guesses. The guess that ends it adds
it to the day's totals, once: the browser marks the counted game with
`keyfordle_completed_<date>`.

## Rank

The order in which a player finished among the day's finished games. It is the
day's game count right after the player's game is added.

## Config secret

The single JSON object the `cloud-run-app` module mounts at
`/secrets/config.json`. It holds `DATABASE_URL_TRANSACTION` for the app and
`DATABASE_URL_SESSION` for CI's schema apply.
