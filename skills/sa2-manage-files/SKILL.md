---
name: sa2-manage-files
description: Upload or download SuperAcademy S3 files through sa2-cli using ordinary API upload or automatic direct S3 upload, which switches to multipart above 200 MiB. Use when a user asks to transfer a file to or from SA2 storage.
---

<!-- Generated from sa2-files. Update the business guide and run go run ./tools/skillcheck -sync-legacy. -->

# SA2 file transfer

Use the installed `sa2` binary. Run `sa2 files --help` for current syntax. Do not read or copy `sa2-api` AWS credentials: the API signs or performs S3 requests.

## Upload

Choose ordinary or direct upload, using the user's requested mode when provided:

- Ordinary: `sa2 files upload --file PATH --folder FOLDER --out PLAN`. File bytes pass through `/api/files/upload`. The default folder is `uploads`; the API's ordinary file size limit applies.
- Direct: `sa2 files direct-upload --file PATH --out PLAN`. CLI requests `/api/files/direct-upload/plan`. At 200 MiB or less it PUTs the file directly to S3 once; above 200 MiB it gets per-part signed URLs, PUTs parts directly to S3, then calls the API's multipart completion endpoint.

Login to the chosen API origin before uploading. Direct upload requires that origin to have the generic direct-upload endpoints deployed. Do not use the mentor onboarding invitation routes or AWS credentials for generic uploads. If the user does not specify a mode, prefer ordinary within the API size limit and direct upload for larger files.

Both modes use the same bucket and default `uploads/<UUID>.<extension>` key layout. Only ordinary upload accepts a custom `--folder`.

Preview returns the file name, size, SHA-256 and a private plan path. Show the preview to the user. Once the user has authorized that exact transfer, run the corresponding command with `--plan PLAN --confirm` and the same `--dev` or `--api-url` origin. The plan expires after 15 minutes and confirmation rejects a changed file. Use a new plan path for each preview.

Read `data.submitted`, `data.verified`, `data.s3Key` and `data.downloadUrl`. After a verified upload, return both the stable S3 file key (`s3Key`) and a clickable preview link using the temporary `downloadUrl`; state that the link expires. Do not leave the user with only the key or only the link. None of the modes writes the `files` table or attaches the object to a business record.

If `UPLOAD_OUTCOME_UNKNOWN` appears, inspect the destination before retrying. A retry may create a duplicate object. `DIRECT_UPLOAD_API_NOT_DEPLOYED` means the selected environment needs the generic direct-upload API deployed; do not silently switch upload modes.

## Download

Run `sa2 files download --key S3_KEY --out PATH` after logging in. This requests a signed URL from the API and writes the file privately at a new path. Never overwrite an existing local file. Report `data.bytes` and `data.out` on success.

Use `--dev` before `files` for the local API, or `--api-url ORIGIN` before `files` for another environment. Business output is one JSON object on stdout; failures have `error.code` and `error.message`. Exit codes follow the CLI conventions: 0 success, 1 execution failure, 2 invalid arguments or plan, 3 login or authorization failure, 130 cancellation.
