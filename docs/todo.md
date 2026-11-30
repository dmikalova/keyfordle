# Todo

## Card pool from keyforge-data

KeyFordle imports the `card` and `derive` packages of keyforge-data, but
`mage cards` still makes the card pool (`internal/cards/cards.json`) from the
set catalogs of vex.

- Replace `internal/cards` and the catalog build with the keyforge-data
  dataset.
- Keep the `card_name` column. Add a test: every name in the old pool
  resolves in keyforge-data.
