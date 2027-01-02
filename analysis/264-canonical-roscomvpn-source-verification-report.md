# Task 264 — Canonical RoscomVPN HAPP source verification and Task 263 evidence correction

Date: 2027-01-02. Branch: `work`. Baseline `work` `0073271a54173f6114b45a33a47464b307c21ca7`; `main` remains `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged). This task is documentary only: no production or test code change, no router access or router operation, no Test Build build/install, no change to `AGENTS.md` or build/install/remove scripts, and no change to `main`.

## Status

- **Implemented:** documentary evidence correction only; no product code change.
- **Host-tested:** not applicable (no product code change); deterministic hashing, Base64 and JSON validation were run on the upstream files and Task 263 saved artifacts.
- **Built:** no new build.
- **Independently audited:** NO.
- **Hardware-tested:** no new router, browser or traffic test; Task 263 evidence is referenced as historical evidence only.
- **Owner-accepted:** NO. Phase 6 remains **NOT ACCEPTED**.

## Upstream canonical source

- Repository: `https://github.com/hydraponique/roscomvpn-routing`
- Commit: `7246e852ac217c318c2ea1ff7cd0ebdaedac1b2b` (`2027-01-01 10:58:04 +0000`, message `202701011058`)
- `HAPP/DEFAULT.DEEPLINK` blob: `823214b389c7f19c684031a84fc40b2f9734af72`
- `HAPP/DEFAULT.JSON` blob: `f7e10e3cad425a52c48da93b990773801f240c78`

### Canonical artifact verification

1. `DEFAULT.DEEPLINK` contains one complete `happ://routing/onadd/...` URI and one terminal LF. No whitespace or line breaks occur inside the URI.
2. The terminal LF was excluded from the recorded URI hash only (raw file 1630 bytes -> URI 1629 bytes). No other normalization or rewriting was done.
3. The Base64 payload is 1608 standard Base64 characters (with `=` padding) and decodes successfully to 1205 bytes.
4. The decoded bytes are valid UTF-8 JSON ending with LF. They are semantically equal to `DEFAULT.JSON`: 24 top-level keys in the same order, all values equal, and all groups and array order preserved.
5. `DirectSites` contains exactly `geosite:escapefromtarkov`; the misspelling `geosite:escapefrotarkov` is absent.
6. `Geoipurl` is `https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geoip@202701011057/release/geoip.dat`; `Geositeurl` is `https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geosite@202612050717/release/geosite.dat`. Both match the URLs used in Task 263.

### File lengths and SHA-256 values

| Artifact | Bytes | SHA-256 |
|---|---:|---|
| Upstream `DEFAULT.DEEPLINK` raw file (includes terminal LF) | 1630 | `46dac2f7672a486e87d5539df0d67efb8ce56f3be71796179984c45c1c1be1a4` |
| Upstream canonical URI (raw file minus terminal LF) | 1629 | `4487588f9923836532092c6c3ac3f7d2c9f1b2674ce94f262e4eda300b531c4b` |
| Upstream decoded HAPP payload (compact JSON plus LF) | 1205 | `f14e2fc5cea5ce7a2e13e47de85b736fc2a81d4734ea1aaecd2a85834428d4e2` |
| Upstream decoded payload without trailing LF (compact JSON) | 1204 | `b258f92cfd05f5b1f08b72f258880a2302808302fb70b93ae298d2d7405fffa3` |
| Upstream `DEFAULT.JSON` raw file (includes terminal LF) | 1439 | `2c5f6b2b3b183dd197f628bd492dfb9d423fc7347998a2c3e562129ae9dbf861` |

`DEFAULT.JSON` is byte-for-byte identical to Task 263 `authoritative.json` (1439 bytes, same SHA-256). The decoded unsupported/deferred fields remain preserved in the semantic comparison; no HAPP field was dropped for this verification.

## Comparison with Task 263 evidence

| Artifact | Bytes | SHA-256 | Comparison with upstream canonical source |
|---|---:|---|---|
| Task 263 prompt URI saved as `original_uri.txt` | 1628 | `83b7bde5cbe8240de43e6a0fb89a6bcbfe21dc4b9278392a8d142fc3b7042186` | Not canonical. Contains 3 space characters (padding/formatting) and no line break. |
| Task 263 decoded original payload | 1203 | `ee49bb943e950d46e6c1a5fc45efff9d5e23f96466d47a14170a13ac6e1e3eb4` | Semantically differs from upstream only at `DirectSites`: `geosite:escapefrotarkov` instead of `geosite:escapefromtarkov`; also has no trailing LF. |
| Task 263 reconstructed URI (`happ_uri_reconstructed.txt`) | 1629 | `7d80d1864d16f39ba806a5861a3da00531da67aa3af649325a16d6bf0cb8c023` | Not byte-identical to upstream canonical URI. Same length, but different Base64 tail. |
| Task 263 reconstructed payload (compact JSON) | 1204 | `b258f92cfd05f5b1f08b72f258880a2302808302fb70b93ae298d2d7405fffa3` | Byte-identical to upstream decoded payload without its trailing LF. |
| Task 263 `authoritative.json` | 1439 | `2c5f6b2b3b183dd197f628bd492dfb9d423fc7347998a2c3e562129ae9dbf861` | Byte-identical to upstream `DEFAULT.JSON`. |

### Exact difference between canonical URI and Task 263 reconstructed URI

Both URIs are 1629 bytes, but their Base64 payloads differ at the final characters:

- Upstream canonical URI ends `...fQo=`; its decoded payload ends with byte `0x0a` (LF), so the decoded payload is 1205 bytes.
- Task 263 reconstructed URI ends `...fQ==`; its decoded payload ends with `}` and has no trailing LF, so the decoded payload is 1204 bytes.

The decoded JSON objects are semantically identical: same 24 fields, same values, same arrays and same array order. The only byte difference is the trailing LF in the upstream decoded JSON. There is no field, value, category or order difference. `DEFAULT.JSON` itself matches the Task 263 authoritative JSON exactly.

### Original URI and attribution

The available original-message evidence is the Task 263 saved artifact `original_uri.txt`; the owner's exact original chat message is not available for independent comparison. The saved 1628-byte URI has three spaces, no line breaks, and decodes (after removing spaces) to 1203 bytes with the `geosite:escapefrotarkov` misspelling. It is not equal to the upstream canonical URI, even after space removal (1625 bytes, SHA-256 `96282e75c248411b5d1bb2e00159a66c4ffa64d4f78a329bc7b366b5c2900589`). The user-visible effect of the misspelling would be a direct rule for a non-existent category and the absence of the canonical `escapefromtarkov` direct rule; that URI was rejected as spaced input in Task 263 and was not used for the tested import.

Distinguish the evidence layers:

1. **Owner's original message:** not available; no claim is made that the owner supplied a malformed URI.
2. **URI transcribed into the Task 263 prompt / received by Codex:** saved as `original_uri.txt`; 1628 bytes, three spaces and the misspelling. This is the artifact Task 263 correctly rejected as spaced input.
3. **Upstream canonical URI:** `HAPP/DEFAULT.DEEPLINK` at commit `7246e852ac217c318c2ea1ff7cd0ebdaedac1b2b`, 1629 bytes after removing only its terminal file LF.
4. **Reconstructed URI actually tested in Task 263:** 1629 bytes, built from `authoritative.json`; decodes to the same compact JSON without trailing LF.
5. **Stored product profile and generated configuration:** `prf_7d036f5ad7b29793` and the router-tested configuration came from the reconstructed URI, not from the exact canonical URI bytes.

The upstream canonical data and the saved prompt artifact support the Task 264 statement that the Task 263 prompt was affected by an assistant-side URI transcription error. No evidence attributes that error to the owner. The Task 263 report wording that called the saved artifact the "supplied" or "original supplied" URI is corrected to state its actual provenance as the Task 263 prompt/Codex-saved artifact.

## Coverage of existing Task 263 browser and router evidence

The byte-for-byte hash criterion is **not met**: canonical URI `4487588f...` is not equal to reconstructed URI `7d80d186...`, and canonical decoded JSON `f14e2f...` is not equal to reconstructed compact JSON `b258f9...`. Therefore, under the Task 264 acceptance rule, canonical-source provenance is **NOT RESOLVED at byte level** by the existing Task 263 hardware evidence, even though the payloads are semantically identical.

- Existing Task 263 browser preview/import/save/reopen, compiled-config validation, router Apply and Samsung-only routing tests cover the reconstructed payload's exact 24 fields, 22 ordered rules and profile behavior.
- They do not cover the exact canonical URI bytes. The only difference is the trailing LF in the canonical Base64-decoded JSON. Read-only source inspection of `internal/happ/import.go` shows Base64 decoding and JSON decoding accept trailing JSON whitespace (the JSON decoder checks for trailing data with `io.EOF` after the object), so no product behavior difference is expected. This is source inspection, not a new runtime test.
- Minimum additional verification if the owner requires byte-level closure: validate/import the exact canonical `DEFAULT.DEEPLINK` URI string (file with only the terminal file LF removed) through the existing HAPP preview/import path in an isolated browser/API check, and confirm acceptance with the same 24-field classification and 22-rule profile. No router traffic re-test or production code change is indicated by the difference; no router operation was performed in Task 264.

## Service-restart authorization finding

- Operation recorded in Task 263: `/etc/init.d/vpnmanager restart` during final restoration (`/home/user/work/task263-work/restore.py` step 6; result `RC:0` in `results/restore.json`; Task 263 report restoration section). The report's constraints section states "service start/stop/restart".
- Repository record inspected: `AGENTS.md` section 6 requires explicit owner approval for service restart and says approval covers only the named operations and scope. The Task 263 ROADMAP entry does not state restart authorization. The Task 263 report statement is implementer-authored, not an independent owner approval. The condensed prior-session summary repeats "service start/stop/restart", but no verbatim owner-approved Task 263 task instruction or owner decision explicitly authorizing this exact restart operation is preserved in the repository or available evidence.
- Task 264 rule applied: authorization for service start/stop is not authorization for restart. No retrospective permission is inferred.
- **Owner disposition (2027-01-02): confirmed unauthorized.** No owner authorization existed for the Task 263 step-6 `/etc/init.d/vpnmanager restart`. The restart is recorded as an unauthorized historical permission deviation; no retroactive authorization is granted for this operation or for future restarts. This disposition does not rewrite history or make the operation authorized. No router operation was performed in Task 264.

## Changed files and commit

- Added: `analysis/264-canonical-roscomvpn-source-verification-report.md` (this report).
- Corrected minimally: `analysis/263-happ-router-verification-report.md` (canonical-source comparison, provenance attribution, and restart-authorization correction note).
- Updated minimally: `ROADMAP.md` (Task 264 evidence-status entry appended).
- No production source, test, build, router configuration, or `main` change.
- Correction commit SHA: `1c13bd60e440c24c817f84748688fda9a144082a` (documentation correction on `work`; a follow-up commit only records this SHA).

## Final status

Canonical upstream artifacts are independently verified and internally consistent. Upstream `DEFAULT.JSON` matches the Task 263 authoritative JSON. The canonical deeplink encodes the same JSON object as the Task 263 reconstructed deeplink plus a trailing LF in the decoded payload; byte hashes do not match, so canonical-source provenance is unresolved at byte level with a non-material whitespace-only difference and a defined minimum additional verification. The service-restart operation is confirmed unauthorized by owner disposition dated 2027-01-02; no owner authorization existed and no retroactive authorization is granted. No new implementation, build, independent audit, hardware reproduction or owner acceptance is claimed. Phase 6 remains NOT ACCEPTED.
