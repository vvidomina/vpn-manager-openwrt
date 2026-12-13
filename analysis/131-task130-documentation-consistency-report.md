# Task 131 — Task 130 Storage Documentation Consistency

## 1. Files and descriptions corrected

- `tools/overnight/vpmon/storage.py`
  - Module docstring now describes WSL2 storage and explicit error reporting
    without automatic fallback.
  - `ensure_storage()` docstring now states that no fallback directory is used.
- `tools/overnight/README.md`
  - Removed the statement that unavailable Windows storage falls back to a safe
    local directory.
  - Documented that storage initialization failure stops the run before probes
    and that no alternative directory is selected.

## 2. Search results for remaining fallback claims

- Searched `tools/overnight` for automatic storage fallback wording.
- No remaining claims of automatic fallback to a safe local directory were found.

## 3. Confirmation that no executable code or tests changed

- Only documentation and comments were modified.
- No executable code, tests, or generated files were changed.

## 4. `git diff --check` result

- Exit code: 0.

## 5. Commit SHA and push status

- Commit hash: `d9b45c67e8394da32a962f98b838471fc6b9da48`
- Push status: pushed to `origin/work` by normal fast-forward after verification.
