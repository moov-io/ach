---
layout: page
title: API configuration
hide_hero: true
show_sidebar: false
menubar: docs-menu
---

# Configuration settings

| Environmental Variable | Description | Default |
|-----|-----|-----|
| `ACH_FILE_TTL` | Time to live (TTL) for `*ach.File` objects stored in the in-memory repository. The server compares the `FileCreationDate` of the file header (not the time the file was stored) with the current date minus the TTL. See [File TTL](#file-ttl). | 0 = No TTL / Never delete files (Example: `240m`) |
| `ACH_MAX_BODY_SIZE` | Maximum HTTP request body size accepted by the server. Parsed by [docker/go-units](https://pkg.go.dev/github.com/docker/go-units) (`RAMInBytes`): plain integers are bytes; suffixes like `KB`/`MB`/`GB`/`K`/`M`/`G` are 1024-based. | `10MB` (Example: `25MB`) |
| `LOG_FORMAT` | Format for logging lines to be written as. | Options: `json`, `plain` - Default: `plain` |
| `HTTP_BIND_ADDRESS` | Address for ACH to bind its HTTP server on. This overrides the command-line flag `-http.addr`. | Default: `:8080` |
| `HTTP_ADMIN_BIND_ADDRESS` | Address for ACH to bind its admin HTTP server on. This overrides the command-line flag `-admin.addr`. | Default: `:9090` |
| `HTTP_WRITE_TIMEOUT` | HTTP response write timeout, including request processing time. Parsed as a Go duration (Example: `5m`). Set to `0` to disable. Invalid or negative values are logged and use the default. | `30s` |
| `HTTPS_CERT_FILE` | Filepath containing a certificate (or intermediate chain) to be served by the HTTP server. Requires all traffic be over secure HTTP. | Empty |
| `HTTPS_KEY_FILE`  | Filepath of a private key matching the leaf certificate from `HTTPS_CERT_FILE`. | Empty |

## Command-line flags

The server has the flags `-http.addr`, `-admin.addr` and `-log.format`. They match `HTTP_BIND_ADDRESS`, `HTTP_ADMIN_BIND_ADDRESS` and `LOG_FORMAT`. If both are set, the environmental variable wins. See [Release binary]({{ '/usage-binary/' | relative_url }}).

## File TTL

When `ACH_FILE_TTL` is set, the server checks the stored files every minute. It removes a file when the `FileCreationDate` (`YYMMDD`) in the file header is earlier than the date of the current time minus the TTL. The server compares the dates as text, so a file with a date from 1960 to 1999 is not removed while the cutoff is in the 2000s.

The TTL must be a positive Go duration, such as `240m` or `24h`. Go does not accept `1d`. The server ignores a value that is not valid, without a log message. A value that is invalid, zero or negative turns the cleanup off.

- The server uses the date in the file header. It does not use the time that the file was stored.
- The check compares dates only, in the local time zone of the server. A file with a `FileCreationDate` of today stays, even when the TTL is a few seconds, if the cutoff date is in the 2000s. A very long TTL, such as `262800h`, can move the cutoff to the previous century, and then the text comparison can remove a file that is dated today.
- A file with an empty `FileCreationDate` is removed at the next check.
- The cutoff is the local date after the server subtracts the TTL from the current time. For example, with a TTL of `24h` the server removes files that have a `FileCreationDate` before the local date of 24 hours ago. A daylight saving time change can move this date.

To remove a file at any time, use `DELETE /files/{fileID}`.

## Data persistence
By design ACH **does not persist** (save) any data about the files, batches, or entry details created. The only storage occurs in memory of the process and upon restart ACH will have no files, batches, or data saved. Also, no in memory encryption of the data is performed.
