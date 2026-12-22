# Private account upgrade and recovery

Keep this deployment private. No registration or invitation flow is enabled.
OIDC requires a trusted issuer with stable, unique, non-reassignable usernames
matching pre-provisioned accounts. Never recycle account IDs. Administrators
read only their own records. Keep demo seeding off for real installations.

## Before Tern 019

Use PostgreSQL 15 or later. A fresh empty database needs no owner override.
For a private upgrade from version 18, plan downtime. The migration locks the
user and legacy tables. It fails if unowned data exists without one explicitly
verified administrator. Already owned rows keep their original owners.

1. Stop the API, all writers, scheduled imports and delivery jobs. Disable
   outbound access. Back up the database and upload volume together to an
   encrypted, access-restricted location outside this checkout. For example,
   with libpq configured for the stopped installation's database, run
   `pg_dump -Fc -f "$BACKUP/doctorine.dump"` and
   `tar -cf "$BACKUP/uploads.tar" -C "$UPLOAD_DIR" .`. Keep the prior image,
   configuration and encryption keys separately. Verify checksums and test
   the complete restore in isolation before changing anything.
2. On that offline copy verify schema version 18, the account inventory,
   the administrator ID, file hashes and the provenance of **all** historical
   records, including unlinked files, weights and order history. A single
   remaining account alone proves nothing about earlier accounts. Stop on
   missing files, shared use, multiple owners, contradictory links or any
   uncertainty. Never remove accounts to make the check pass. Reconcile from
   verified records separately before another attempt.
3. Dry run on the isolated copy. From the matching checkout start
   `psql -X -v ON_ERROR_STOP=1 -v owner_id="$VERIFIED_ID"` and run

   ```sql
   BEGIN;
   SELECT set_config('doctorine.legacy_owner_id', :'owner_id', true);
   \i backend-go/internal/db/migrations/019_account_ownership.sql
   SELECT owner_id,count(*) FROM documents GROUP BY owner_id;
   SELECT owner_id,count(*) FROM examinations GROUP BY owner_id;
   SELECT owner_id,count(*) FROM test_orders GROUP BY owner_id;
   SELECT owner_id,count(*) FROM weight_entries GROUP BY owner_id;
   ROLLBACK;
   ```

   Compare counts, order revisions and document associations to the backup.
   Disconnect on failure. Never commit this manual rehearsal or edit Tern's
   version table. Rehearse normal startup on the copy with outbound jobs off.

4. Only for a separately approved upgrade, provide the verified numeric
   `DOCTORINE_LEGACY_OWNER_ID` for one API startup. Let Tern apply 019.
   Remove the setting immediately. Verify version 19, counts, links, download
   checksums and a session export before resuming private use. Keep the
   adapter private behind a trusted TLS proxy. Phone uploads require the proxy
   to replace the forwarded protocol header. Keep integration owner IDs pinned.
   A configured examination webhook now requires `DOCTORINE_WEBHOOK_OWNER_ID`.
   Telegram remains limited to one administrator and a verified private chat.

## Rollback, retention and restore

There is no safe in-place downgrade to shared data. Keep writes stopped through
verification. On failure stop the new API and restore the paired snapshot to
a fresh isolated database and empty uploads directory with
`pg_restore --exit-on-error -d "$RESTORE_DB" "$BACKUP/doctorine.dump"` and
`tar -xf "$BACKUP/uploads.tar" -C "$RESTORE_UPLOADS"`. Verify counts, permissions
and hashes before connecting the matching prior image. Never run old binaries
against owner-scoped data or discard post-upgrade changes. If writes resumed,
keep both copies offline and reconcile changes under the new schema.

Define and record a finite retention period for encrypted backups before
deployment. Restrict access to recovery operators, expire every replica on
schedule and remove rehearsal copies after verification. Live erasure cannot
edit existing backups. Keep a restricted erasure ledger of account IDs and
times until the last affected backup expires. Before any restore goes online,
reapply subsequent erasures including file cleanup, invalidate restored
sessions, personal tokens and integration grants, and review outstanding jobs
and destinations. Keep networking disabled until this is verified.

## Export and removal

- A signed-in session can request `GET /api/account/export`. The ZIP contains
  JSON Lines by dataset and original bytes under `files/<document id>`.
  Join to `documents.jsonl` by ID. Secrets and session credentials are excluded.
  Verify ZIP integrity and document hashes before relying on an export.
- In Settings type the displayed deletion phrase. The browser sends
  `DELETE /api/account` with JSON containing the signed-in numeric `id` and
  `confirm` equal to `DELETE <username>`. Personal tokens cannot do either
  operation. Stop and drain scheduled importers before erasing an account.
- Deletion revokes local access, drops the user's connections, jobs, records,
  revisions and derived data, and queues upload removal transactionally.
  HTTP 204 confirms cleanup. HTTP 202 means the account is gone with cleanup
  pending. Restore volume access and restart the API to retry. Check that
  `pending_file_deletions` is empty. A deleted administrator is not
  automatically recreated on restart. Arrange operator recovery before
  deleting the last administrator.
- Remove any operator-held integration secrets and revoke provider grants at
  the provider. Erasure does not recall received messages, external copies,
  previously downloaded files or exported reports. Clear those separately.

## Optional health profile

Tern 020 adds an empty table. Existing accounts have no preferences until a
user saves them in Settings. The profile only records explicit choices.
Conditions, treatment events and confirmed history stay in their existing
records. The app does not infer preferences from results or device imports.

- A session can read `GET /api/account/profile` and replace all answers with
  `POST /api/account/profile` using JSON `{"id":1,"profile":{"alcohol":"abstinent","devices":[]}}`.
  The ID must match the signed-in user. Send an empty profile object to clear
  the row. Personal access tokens cannot read or change these settings.
- For server-side habit filtering, call `profile.Load(ctx, pool)` with the
  authenticated request context. No row returns a zero-value `Preferences`.
  Propagate errors. An empty string or a null list means unspecified. An
  empty array means the person explicitly selected none. Exclusions apply
  independently of diet. Movement needs are self-reported constraints.
- Account exports include `health_profiles.jsonl`. Deleting the account
  cascades to its profile. Clearing the profile leaves medical and experiment
  history intact.
