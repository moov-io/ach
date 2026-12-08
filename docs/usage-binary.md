---
layout: page
title: Release binary
hide_hero: true
show_sidebar: false
menubar: docs-menu
---

# Release binary

Each [release](https://github.com/moov-io/ach/releases/latest) has a tarball for the ACH HTTP server and the `achcli` tool. You do not need Go or Docker. Assets are named `ach_<version>_<os>_<arch>.tar.gz` (for example `ach_1.70.1_linux_amd64.tar.gz`, `ach_1.70.1_linux_arm64.tar.gz`, `ach_1.70.1_darwin_arm64.tar.gz`, `ach_1.70.1_darwin_amd64.tar.gz`, or `ach_1.70.1_windows_amd64.tar.gz`). Each release also has a `ach_<version>_checksums.txt` file with the SHA-256 checksum of each tarball.

The tarball has two programs: `ach` (the HTTP server) and `achcli` (the [command line tool](https://moov-io.github.io/ach/usage-command-line/)). On Windows they are `ach.exe` and `achcli.exe`.

Download the tarball, extract the server, and start it:

```
# Linux amd64 example - replace the version and os/arch to match your platform
$ curl -sSL "https://github.com/moov-io/ach/releases/download/v1.70.1/ach_1.70.1_linux_amd64.tar.gz" | tar -xz ach
$ ./ach
```

The server serves on `:8080` and the admin and metrics port on `:9090`. Use the same requests as in the [Docker page]({{ '/usage-docker/' | relative_url }}):

```
$ curl localhost:8080/ping
PONG
```

```
$ curl localhost:9090/version
v1.70.1
```

The server does not have a `-version` flag. Use the `/version` endpoint on the admin port to get the version.

## Server flags

| Flag | Environmental Variable | Description | Default |
|-----|-----|-----|-----|
| `-http.addr` | `HTTP_BIND_ADDRESS` | Address to bind the HTTP server on. The environmental variable overrides the flag. | `:8080` |
| `-admin.addr` | `HTTP_ADMIN_BIND_ADDRESS` | Address to bind the admin HTTP server (metrics and version) on. The environmental variable overrides the flag. | `:9090` |
| `-log.format` | `LOG_FORMAT` | Format of the log lines. The environmental variable overrides the flag. Options: `json`, `plain` | `plain` |

The server has more settings, which are only environmental variables. See [server configuration]({{ '/server-config/' | relative_url }}).

Example with flags:

```
$ ./ach -http.addr=:8081 -admin.addr=:9091 -log.format=json
{"level":"info","msg":"Starting ach server version v1.70.1","ts":"2026-12-08T16:12:48Z"}
{"level":"info","msg":"startup binding to :8081 for HTTP server","ts":"2026-12-08T16:12:48Z"}
{"level":"info","msg":"admin listening on [::]:9091","ts":"2026-12-08T16:12:48Z"}
```
