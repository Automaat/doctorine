# Withings blood pressure

## Server setup

1. Register a Withings application for the [OAuth web flow](https://developer.withings.com/developer-guide/v3/integration-guide/public-health-data-api/get-access/oauth-web-flow/).
   Set its callback to the public frontend origin plus `/api/withings/callback`,
   for example `https://doctorine.example/api/withings/callback`.
   Use HTTPS in production. Keep callback query strings out of proxy logs.
2. Set all four variables on the API server. Both Compose configurations
   forward them to the backend. Leave all four unset to disable the integration.
   A partial configuration prevents startup.

   | Variable                           | Value                                                                                       |
   | ---------------------------------- | ------------------------------------------------------------------------------------------- |
   | `DOCTORINE_WITHINGS_CLIENT_ID`     | Withings application client ID                                                              |
   | `DOCTORINE_WITHINGS_CLIENT_SECRET` | Matching client secret                                                                      |
   | `DOCTORINE_WITHINGS_REDIRECT_URL`  | Exact callback URL from step 1                                                              |
   | `DOCTORINE_WITHINGS_KEY`           | Base64-encoded random 32-byte encryption key, generated once with `openssl rand -base64 32` |

3. Store the key separately from the database, use the same values on every
   replica and restart the API. Doctorine encrypts the provider user ID and
   both tokens with AES-256-GCM. The profile identifier depends on the client
   secret. Disconnect existing accounts before rotating these values.

## Import

1. Sign in, open **Settings → Connections → Withings** and connect the account. Approve
   `user.metrics` for the correct Withings user. One Withings profile can
   belong to only one Doctorine account. The authorization expires after
   ten minutes and can be used once. Personal tokens cannot manage connections.
2. Select **Sync blood pressure** to import history. Repeat to fetch changes.
   There is no background polling. See **Blood pressure** for complete readings.
   Settings shows how many incomplete, ambiguous or invalid groups the last
   sync skipped. Doctorine leaves the last complete pair in place when an
   update lacks a valid replacement.
3. On throttling, retry after the time shown in Settings. Other transient
   failures allow a retry after five seconds. A failed page keeps the previous
   cursor. Doctorine refreshes expiring tokens and retries an unauthorized
   read once. If authorization is denied, disconnect and reconnect.

The [Measure Getmeas API](https://developer.withings.com/api-reference/#operation/measure-getmeas)
is queried for real measurements of types 10 and 9. Both components must
occur exactly once within the same group. Doctorine applies the decimal
exponent (`value × 10^unit`, supported exponents −6 to 2) and requires each
value to be positive and below 1000 mmHg. It uses the group's observation
time, response timezone and modification time as the revision. Device
averages appear separately. Ambiguous assignments and manual Withings
entries are excluded.

The first sync starts at Unix time zero. Later requests overlap the previous
first page's server time by one second. Repeated pages and retries use stable
component identities. Replays retain the first timezone recorded for that
revision. Doctorine saves progress after 100 pages or when the remaining
request time is too short for another page. Select **Continue sync** to
resume at the saved offset. The next incremental sync uses the original
first page's timestamp only after all pages commit.

## Remove a source

In **Settings**, select **Disconnect Withings**, then **Disconnect and
remove readings**. This waits for active imports, removes local credentials,
revisions and health for this profile, and requests [revocation at Withings](https://developer.withings.com/api-reference/#operation/oauth2-revoke).
Other sources and manual readings remain. If server configuration is disabled
or revocation fails, local removal still works. Remove Doctorine from connected
apps in Withings as well. Removing access at Withings alone leaves local history
in Doctorine.

## Local verification

Use synthetic users and a disposable local PostgreSQL database. Set
`DOCTORINE_TEST_DATABASE_URL` to that database. From `backend-go`, run
`go test -race -count=1 ./internal/withings`. From the project root, run
`npx vitest run src/lib/WithingsSettings.test.ts src/routes/api`. The tests
use a local fake provider and require no hardware or Withings credentials.
