# Personal history and optional sources

Open **Journal → Comparisons** and choose **Wszystko** (All) or one
question. Each question has its own readiness and coverage. The first
[weekly digest](weekly-digest.md) can show missing observations. A gap
does not count as zero. Private questions stay in the authenticated report.
Pausing the daily plan does not revoke a source. A spontaneous yawn is
a separate entry with optional sleepiness. Grouping by hour changes only
the display.

## Compatibility

Collection starts off. Grant each purpose under **Settings → Consents**.
For local sync also approve a device and its scopes. Preview files privately.
Only the owner can correct or withdraw a saved device summary. Retry the
same pending batch after an interrupted upload. A retry preserves the counts.
Revoke a client to stop its uploads. Revoke the purpose and reopen comparisons
to exclude that source. Stored history can remain available for export.
Use account deletion for erasure.

| Source                                                                   | Supported input and mode                                                      | Limits and controls                                                                                                                                                |
| ------------------------------------------------------------------------ | ----------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| [Journal](journal.md)                                                    | Signed-in entries and manual travel periods                                   | Confirm and correct returns manually. Sensitive details and text confirmations stay here.                                                                          |
| [Telegram](journal.md#private-telegram-buttons)                          | Verified private chat, Polish 1–5 scores and allowlisted nonsensitive buttons | No sensitive prompts or buttons, free-text collection, parsing, logging or storage. Disconnect or revoke the Telegram grant.                                       |
| [Home Assistant](daily-context.md)                                       | Configured automatic or manual summaries by purpose                           | Separate opt-in for presence. No raw tracker identifiers in the timeline. Revoke each purpose independently.                                                       |
| [Outdoor conditions](journal.md)                                         | Open-Meteo weather and air, manual or scheduled per area                      | No precise track. Stop each schedule or revoke its grant. Check disappearing measures before replacing.                                                            |
| [Work](macos.md)                                                         | Local Mac activity summaries                                                  | Gaps stay partial. Stop the collector and revoke its scope.                                                                                                        |
| [Google Calendar](calendar.md)                                           | Mac preview and explicit upload of selected calendars                         | Busy time merges overlaps. No titles, attendance inference or server credentials.                                                                                  |
| [Reading](reading.md)                                                    | Local KOReader timer CSV                                                      | No book metadata. Elapsed time is partial. Overlapping spans count once.                                                                                           |
| [Adobe Lightroom Classic](photography.md)                                | Plug-in selection and paired Mac uploader                                     | No cloud or mobile catalogs. Measured and inferred time remain separate.                                                                                           |
| [Apple Music](apple-music.md)                                            | Local Apple Music Play Activity CSV                                           | No live service or track names. Unsupported daily lists omit timing.                                                                                               |
| [Jellyfin](jellyfin-movies.md)                                           | Foreground observer and paired upload                                         | Only observed playback and elapsed intervals. Pauses and gaps add no time. A client handoff can count two plays of one film. No titles or distinct-film estimates. |
| [Nutrition](nutrition.md)                                                | Cronometer Servings CSV with nutrients                                        | Partial logged food totals. No supplement inference or daily summary import.                                                                                       |
| [Pressure and pulse](device-sync.md#local-blood-pressure-monitor-export) | Local FHIR R4 Observation NDJSON                                              | Complete pressure panels, optional pulse. No independent pulse files or vendor CSV.                                                                                |
| [HealthKit](healthkit.md)                                                | Paired iOS client and per-type grants                                         | UTC buckets do not establish local offsets. Revoke each stream or client.                                                                                          |
| [Garmin](daily-context.md)                                               | Saved sleep and workout context                                               | Retain source clock and owner links. Missing offsets stay unknown.                                                                                                 |

Use [the comparison definitions](life-comparisons.md) to interpret partial
observations. Correlated days, reporting choices and changes in routine can
explain differences. No comparison triggers a health alert or delivery.

## Upgrade and rollback

Use matching pinned frontend and backend images. Keep the existing PostgreSQL
18 Debian volume and upload mount together. The example Compose database
image uses a different major version. Do not apply that image to this volume.
Quiesce writes and sync before a matched database and uploads backup.
Store both privately. Check the restored database and files in isolation.

The API runs Tern at startup. The target is 031 from 022 or 030. Before
031, check for existing `measurement_samples` rows with `source_id = 'healthkit'`.
Stop if any exist. They lack the client link required by 031. Never invent
a client or discard a row. Check owner and source links, sleep and workout
offsets, grants and file contents after migration. An upgrade checks schema
compatibility. Only restoring a backup tests recovery.

Keep `DATABASE_URL`, `DOCTORINE_UPLOAD_DIR`, admin, signing, secure cookie,
origin and proxy settings consistent with the existing installation. Keep
`DOCTORINE_OUTDOOR_AREAS=[]`, Home Assistant automation and context flags
off, Telegram delivery and journal bot off, demo seed off and optional
credentials unset for an inactive installation. No new service, environment
variable or migration is required by this integration. Check retained
schedules and grants before enabling any worker. Empty outdoor configuration
can retire an earlier definition.

For rollback across schema versions, stop writers and restore the matching
database, uploads, configuration and application images into a clean target.
Verify both accounts before reopening access. A down migration discards
data and cannot recover deleted rows. The operator owns release and activation.
