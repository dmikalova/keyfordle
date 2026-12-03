# Todo

The open work for keyfordle.keyforge.cards. The done work is in the git
history.

## Card pool from keyforge-data

KeyFordle imports the `card` and `derive` packages of keyforge-data, but
`mage cards` still makes the card pool (`internal/cards/cards.json`) from the
set catalogs of vex.

- Replace `internal/cards` and the catalog build with the keyforge-data
  dataset.
- Keep the `card_name` column. Add a test: every name in the old pool
  resolves in keyforge-data.

## Shared UI

- Move to the shared header from keyforge-ui. Remove the footer. The KFStats
  MIT credit moves to the About dialog.
- Use the shared date navigation: previous, calendar, next, Today, and Random.
  Today is always shown, and it is off on the current day.
- Move the day URL from `/?date=YYYY-MM-DD` to `/d/YYYY-MM-DD`. Send old day
  links to the home page.
- Use the mklv-ui packages in place of the local copies: `static`, `robots`,
  `ratelimit`, `localday` with `tz.js`, `feedback`, and `icons`.
- Replace the hard-coded won and lost colors with theme roles, so light mode
  looks right.
- Make the link preview image with the shared preview generator.

## After login

- Upload the saved days of the browser to the account after sign-in. Do not
  count a day twice in the global statistics.
