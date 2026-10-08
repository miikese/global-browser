# Personal workspace and login repair — 8 October 2026

The existing Global Browser repository was extended in place. Previously staged runtime, browser and deployment work is retained alongside the new personal preferences feature.

## Settings

Signed-in users can open `/settings` from Browser, Account, Notifications, Pricing or Administration navigation. The page provides:

- Device, light and dark themes, with immediate appearance preview.
- Comfortable or compact spacing and reduced motion.
- A preferred enabled region or automatic suggestion.
- Independent NGN/USD pricing display preference.
- Up to eight named website/region destinations, editable and removable.
- Account email, role, status and creation date, with a link to account/access details.
- Explicit Save changes and reviewable Restore defaults controls.

All preference data belongs to the authenticated user. Authentication, CSRF, exact origins, bounded request bodies, enabled-region checks and server-side validation protect updates. Clients cannot submit another user's ID or alter roles, plans, limits or subscription status through these endpoints. Saved destinations are plain text in the interface; selecting one prepares the existing browser form and consumes no session. The normal destination and access checks still apply when opening a browser.

Migration `002_preferences.sql` adds the account-scoped JSON preference table in the existing SQLite transaction. Earlier user records and business tables are preserved. Preferences survive server restarts. Only the visual theme is cached in local browser storage; saved destination lists are fetched after login.

## Local administrator access

The local server initially had an empty account table. Its protected owner account was created in private runtime storage at the user's request. Login, authenticated account retrieval and logout were checked against the running server. Passwords are passed to owner setup through stdin and stored as bcrypt hashes; no administrator password or runtime database is included in Git.

For a separate fresh checkout, run `./scripts/create-owner.sh` privately in your terminal before logging in. The server deliberately provides no default administrator or bundled password. Runtime accounts remain local to each installation.

## Verification commands

```sh
GOMAXPROCS=2 GOMEMLIMIT=128MiB go test -p 1 ./...
go vet ./...
python3 -m unittest discover -s scripts -p 'test_*.py'
GLOBAL_BROWSER_INTEGRATION=1 BROWSER_PATH=/usr/bin/google-chrome \
  go test ./internal/api \
  -run 'TestReal(SettingsPreferencesAndLaunchpad|AccountUIAdminFormsAndMobileLayout|ViewerControlsAndFailedSiteRecovery)$' \
  -count=1 -v
```

New tests cover persistence/reopening, account isolation, invalid input without mutation, enabled-region enforcement, unknown-field rejection, CSRF and request size limits. Actual Chrome tests cover settings saving/reloading, launchpad preparation/removal, preferred currency, reduced motion, compact spacing and mobile layout. The existing Chrome account/admin and browser-control tests were rerun to check compatibility.

These checks use temporary test accounts and do not certify live regional proxy egress. The current local runtime uses local routing; its geographic IP is unchanged by a region preference.
