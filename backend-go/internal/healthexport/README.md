# Health Auto Export from iPhone

Use only a phone with your own Apple Health data. The export does not identify
an authenticated Apple account. The token determines which Doctorine account
receives the data.

## Set up HTTPS

- Terminate TLS at a trusted reverse proxy. Reject plain HTTP uploads at the
  edge without redirecting them. Disable request body and authorization header
  logging.
- Allow only the proxy to reach the frontend. Compose binds the frontend to
  `127.0.0.1:3001` for a proxy on the same host. Keep the Go backend private.
- Overwrite any client-supplied `X-Forwarded-Proto` with the actual connection
  scheme (for example, `proxy_set_header X-Forwarded-Proto $scheme;` in nginx).
  Never append to the incoming header.
- Once the proxy is in place, set `ORIGIN` to the public HTTPS origin and
  `PROTOCOL_HEADER=x-forwarded-proto` on the frontend. Restart the frontend.
  The origin alone does not establish TLS. Uploads return 403 unless the
  configured proxy reports a single `https` value and the URL is HTTPS.

## Connect

1. Sign in and open **Settings → Health Auto Export**. Check the timezone
   against the phone, select the metrics and create a token. Copy the full
   Authorization value now. Only its hash is stored. The token expires after
   90 days. Replacing it immediately invalidates the previous one.
2. In [Health Auto Export REST API](https://help.healthyapps.dev/en/health-auto-export/automations/rest-api/)
   choose **Health Metrics**, **JSON**, **Version 2**, **Yesterday**. Add the
   HTTP header `Authorization` with the copied `Bearer …` value. Keep the
   token out of URLs. Grant Apple Health read access only for the selected
   metrics. Use one or both automations below.
3. Copy the matching URL from Settings. For **daily**, turn **Summarize Data**
   on and group by day. For **individual**, turn it off. Averages of weight
   or pressure can look like individual readings in JSON. Check this setting
   before enabling the automation.
4. Unlock the phone and run the automation manually. Check **Last phone sync**
   in Settings. It records the last accepted nonempty phone batch. Use
   [measurement health](../measurements/README.md) to check each metric.
   iOS requires the device to be unlocked to read health data and can delay
   or skip background runs. A scheduled time does not guarantee delivery.

| POST path under `/api/health-export` | Health Auto Export name | Accepted units |
| ------------------------------------ | ----------------------- | -------------- |
| `/daily`                             | `step_count`            | `count`        |
| `/daily`                             | `active_energy`         | `kcal` or `kJ` |
| `/daily`                             | `apple_exercise_time`   | `min`          |
| `/daily`                             | `sleep_analysis`        | `hr`           |
| `/individual`                        | `weight_body_mass`      | `kg` or `lb`   |
| `/individual`                        | `blood_pressure`        | `mmHg`         |

The [JSON envelope](https://help.healthyapps.dev/en/health-auto-export/export-format/)
contains `data.metrics` with [metric records](https://help.healthyapps.dev/en/health-auto-export/export-format/health-metrics/).
Send uncompressed `application/json` without a `Content-Encoding` header.
Each request can contain up to 256 KiB and 1,000 data points.
Use Batch Requests or split large ranges. Each batch succeeds or fails as a
unit. Workouts, raw sleep stages, standalone pressure components and
unknown fields are rejected. An empty metric array of readings reports
missing data. No zero values are filled in.

- Use dates like `2024-01-03 00:00:00 +0100`. Offsets must match the configured
  IANA timezone at each instant. Daily `date` is the first local instant of a
  completed day, usually midnight. Sleep uses `sleepStart`, `sleepEnd` and
  `totalSleep` on the wake date.
  Exercise minutes and energy are separate from workout sessions.
- Individual weight uses `qty`. Each pressure record must contain both
  `systolic` and `diastolic`. Optional `start` and `end` must both equal
  `date`. The adapter fingerprints the source, instant and values together
  to identify individual readings across retries. The raw device label is
  discarded. Identical individual readings count once, including repeats
  within a single batch. Each daily metric must have at most one total per date.
- The [measurement store](../measurements/README.md) retains the phone source
  (`health-auto-export`, profile `personal`, priority 20). Daily selection
  uses manual entries first, then Garmin Personal or Withings (10), then the phone for
  comparable series. Use the daily view or pressure summary for totals.
  The all-readings view retains source history.

## Retry, correct or disconnect

- A successful batch returns 204. To fill a gap, select missed dates in
  the automation and run a manual export while unlocked. Identical retries
  do not duplicate readings. Check the token on 401, metric selection on
  403, size on 413, format on 415 and grouping, units and times on 422.
- A changed daily total returns 409. Review the corrected daily JSON on your
  own device. In **Repair daily totals**, select a file containing only the
  affected days and metrics, then import. Later stale phone retries cannot
  overwrite the correction. A changed individual value is a distinct reading
  because the format supplies no stable sample ID. To rebuild individual
  history or change timezones, delete the phone source and reimport the
  verified history.
- **Revoke phone token** stops uploads and keeps history. **Delete phone
  source** waits for active imports, revokes the token and deletes all
  phone measurements, revisions and sync state. Other sources are preserved.
  These actions and repair require an interactive session.
- For synthetic verification, point `DOCTORINE_TEST_DATABASE_URL` to an
  isolated local PostgreSQL database and run
  `go test -race -count=1 ./internal/healthexport` from `backend-go`.
