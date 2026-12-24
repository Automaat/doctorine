# Dietary totals

## Supported export

Use the **Servings** CSV from [Cronometer Account Settings → Export Data](https://support.cronometer.com/hc/en-us/articles/360018760151-Account-Settings).
Choose a single export covering the selected day. This adapter supports the
[nutrient-bearing Servings layout](https://www.reddit.com/r/cronometer/comments/1s69g2d/).
Some versions omit all nutrients. Those files give no usable totals.
Daily Nutrition summaries combine categories and cannot isolate supplements.

Use UTF-8, comma separators, English headings and at most 2 MiB. The required
columns are `Day` (YYYY-MM-DD), `Food Name`, `Amount` and `Category`.
Order is immaterial. Include any of the nutrient columns below. The exported
nutrient values already reflect serving size. A half portion contributes
exactly the amounts in its nutrient cells.

| Servings column | Daily sync field | Conversion                                                                |
| --------------- | ---------------- | ------------------------------------------------------------------------- |
| Energy (kcal)   | `energy_kcal`    | kcal                                                                      |
| Protein (g)     | `protein_mg`     | g × 1,000                                                                 |
| Iron (mg)       | `iron_ug`        | mg × 1,000                                                                |
| Calcium (mg)    | `calcium_mg`     | mg                                                                        |
| Vitamin D (IU)  | `vitamin_d_ug`   | [IU ÷ 40](https://ods.od.nih.gov/factsheets/VitaminD-HealthProfessional/) |

Use nonnegative decimal amounts with a decimal point and up to six fractional
digits. The adapter sums exact decimals for each field and rounds the converted
daily total once to the nearest integer, halves up. Two 0.25 kcal servings
give 1 kcal. A lone 0.25 kcal is below the rounding threshold and is omitted.
An explicit 0 stays 0. A missing column, unsupported unit, blank or invalid
value on any included row or total outside the [sync limits](device-sync.md#daily-totals)
omits that field. If the source itself substitutes zero for missing data, the
adapter cannot distinguish the two. A day without usable values sends nothing.

Only recognized food categories such as Snacks, Beverages and Dairy and Egg
Products count. Supplements, unrecognized categories and unclassified items
are excluded. Check category assignments in the source before importing.
Each row counts as a serving, including identical rows. Never concatenate
overlapping exports. The export has no reliable serving identity or proof
that the whole day was logged, so coverage is always **partial**.

## Preview and sync

Doctorine starts in Polish. Choose English under **Ustawienia → Ogólne**
(Settings → General). The CSV headings and decimal point stay the same
in both languages. The preview uses the display language for dates and
numbers.

1. Use trusted HTTPS. Collection starts off. Under **Ustawienia → Zgody**
   (Settings → Consents), enable **Dieta** (Diet) in **Komputer i aplikacje**
   (Computer and apps).
2. Go to **Ustawienia → Połączenia → Telefon i komputer** (Settings →
   Connections → Phone and computer). Choose **Połącz urządzenie** (Connect
   a device) and select Diet alone. Store the [device key](device-sync.md#pair-and-disconnect)
   securely. It appears once. Before opening the preview, check the device
   position (`cursor`, initially 0) on this page.
3. In **Dziennik** (Journal), finish or skip the check-in and select a day.
   Choose **Pokaż dane o diecie** (Show dietary totals) to read the saved day.
   Use the diary's time zone on this device. The adapter uses the CSV day
   as written and the UTC offset at local day start, including clock changes.
   The export cannot reconstruct travel or time zone changes within a day.
4. Choose a file under **Podgląd porcji** (Preview servings). The browser
   reads it locally. Compare the counts, offset and omitted fields with
   the saved totals. Choosing a new file replaces the preview. Clear it to
   discard local values. Changing the account, day or consent also clears it.
5. Select **Przejdź do zapisu** (Review import). Enter the device key and
   position. Select **Zapisz dane o diecie** (Save dietary totals) to send
   one reviewed day. The upload contains only the
   account guard, cursor, family, day, offset, coverage, revision and available
   integers. The key travels in the authorization header. Labels, portions,
   diary text, file names and source account details stay local. The server
   retains client attribution. The original exporter is visible only during
   preview. Manual meals and supplement tracking stay separate.
6. To correct servings, export the corrected day again. An unchanged day
   needs no upload. **Zastąp dane o diecie** (Replace dietary totals) sends a complete replacement
   at the next revision, including removal of omitted fields. Only the
   original client can replace a day until an owner edit or withdrawal.

## Recovery and rollback

There is no background sync, persistent browser queue or automatic retry.
For an upload at position N, only a receipt showing N+1 confirms the save.
After a conflict, interruption or missing receipt, keep the original export
and any rejected correction in separate local files. Reload the day and
check the same device under **Telefon i komputer** (Phone and computer).

- At N with the original day still unsaved, review the original file at N.
  If a correction sent at a guessed N+1 was rejected, set it aside until
  you have verified the original day.
- At N+1 with the expected day saved, do not resend it. Review a correction
  separately against the saved revision at N+1.
- For any other position or unexpected day, stop and reconcile the device
  and history. Never move an uncertain upload to another device.

A withdrawn day cannot be imported again. See [owner recovery](device-sync.md#owner-recovery-after-expiry-or-revocation)
for session corrections or withdrawals using family `nutrition`.

To stop importing, clear the preview, revoke the client and remove dietary
consent. Erase the local key and copies of exports separately. Revocation
preserves prior revisions for the owner. Account export and erasure follow
the [device sync lifecycle](device-sync.md#extension-and-lifecycle).
The adapter needs no migration. Roll back the frontend independently and
leave aggregate history in place.
