# mario-maker

The OpenPak course site for Super Mario Maker (Wii U) and Super Mario Maker 2 (Switch): browse,
search and share the courses players upload to OpenPak. Unofficial; not affiliated with Nintendo.

Licence: AGPL-3.0-only. Go, standard library plus `pgx/v5` (and a pure-Go SQLite reader for the archive import). Server-rendered, no JavaScript needed.

- It keeps its own Postgres and copies courses and makers from each title's read API every 60 s
  ([docs/api-contract.md](docs/api-contract.md)).
- Pages: home shelves with a tab per game, `/browse` (search, sort, pagination), `/course/{game}/{id}`,
  `/maker/{game}/{id}`, `/preview/{game}/{id}`, `/healthz`.
- Course pages offer a selectable Community message, an inbox link and optional share and copy buttons.
  The text includes the game, public course ID, title, maker and canonical URL
  without query parameters. The title and credit are bounded plain text even
  when link previews are unavailable. Descriptions stay out of chat. Archive messages lead with a playability warning. Open Graph
  descriptions preserve attribution before optional course text. Sharing makes
  no Community API calls. The device picker receives only the same text via
  `navigator.share`. Players choose the destination and send in that app.
  Run `node --test tools/share.test.mjs` to check the picker and fallbacks.
- Browse supports game, style, theme and difficulty filters, full or compact IDs, and
  `sort=weekly` for the latest seven days of uploads or `sort=trending` for observed play growth.
  Delayed feeds show a warning while the last catalogue remains readable.
- Signed-in players can report a listing. Staff review reports at `/admin/courses`.
  Hiding a listing on the site does not remove its game data.
- `/history`: archived Wii U courses (2015 to 2018) as credited, browse-only history, with takedown and claim paths ([docs/history.md](docs/history.md)).
- Optional OpenPak sign-in enables a private `/library` of favourites across both games.
  Favourites belong to the signed-in account and do not rate courses or send them to a console.
  Library links to existing maker pages for verified Wii U and active Switch identities.
  Wii U bookmarks use the title service separately. Account erasure removes saved favourites.

Docs: [architecture](docs/architecture.md), [deploy](docs/deploy.md), [API contract](docs/api-contract.md), [history](docs/history.md).

## Run

```sh
cp example.env .env   # set MARIO_MAKER_DATABASE_URL and the SMM1_/SMM2_ API URLs and keys
go run ./cmd/mario-maker
```

Default listen address `:20161` (`MARIO_MAKER_HTTP_ADDR`). With no upstream configured the site runs and
shows empty states. `examples/fake-upstream` serves generated courses for local work.

## Test

```sh
MARIO_MAKER_TEST_DATABASE_URL=postgres://user:pw@host/db go test ./...
```

Database tests skip when the variable is unset.

## Release

Tag `vX.Y.Z`; the workflow in `.github/workflows/release.yml` tests, builds and pushes
`ghcr.io/openpak/mario-maker`. Nothing builds without a tag.
