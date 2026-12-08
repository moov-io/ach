[![Moov Banner Logo](https://user-images.githubusercontent.com/20115216/104214617-885b3c80-53ec-11eb-8ce0-9fc745fb5bfc.png)](https://github.com/moov-io)

<p align="center">
  <a href="https://moov-io.github.io/ach/">Project Documentation</a>
  ·
  <a href="https://moov-io.github.io/ach/api/#get-/files">API Endpoints</a>
  ·
  <a href="https://moov.io/blog/education/ach-api-guide/">API Guide</a>
  ·
  <a href="https://slack.moov.io/">Community</a>
  ·
  <a href="https://moov.io/blog/">Blog</a>
  <br>
  <br>
</p>

[![GoDoc](https://godoc.org/github.com/moov-io/ach?status.svg)](https://godoc.org/github.com/moov-io/ach)
[![Build Status](https://github.com/moov-io/ach/workflows/Go/badge.svg)](https://github.com/moov-io/ach/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/moov-io/ach)](https://goreportcard.com/report/github.com/moov-io/ach)
[![Repo Size](https://img.shields.io/github/languages/code-size/moov-io/ach?label=project%20size)](https://github.com/moov-io/ach)
[![Apache 2 License](https://img.shields.io/badge/license-Apache2-blue.svg)](https://raw.githubusercontent.com/moov-io/ach/master/LICENSE)
[![Slack Channel](https://img.shields.io/badge/slack-moov--io-e01563.svg?logo=slack)](https://slack.moov.io/)
[![Docker Pulls](https://img.shields.io/docker/pulls/moov/ach)](https://hub.docker.com/r/moov/ach)
[![GitHub Stars](https://img.shields.io/github/stars/moov-io/ach)](https://github.com/moov-io/ach)
[![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/moov-io/ach)

# moov-io/ach
Moov's mission is to give developers an easy way to create and integrate bank processing into their own software products. Our open source projects are each focused on solving a single responsibility in financial services and designed around performance, scalability, and ease of use.

ACH implements a reader, writer, and validator for Automated Clearing House ([ACH](https://en.wikipedia.org/wiki/Automated_Clearing_House)) files following the Nacha standards. ACH is the primary method of electronic money movement throughout the United States. The HTTP server is available in a [Docker image](#docker) and the Go package `github.com/moov-io/ach` is available.

If you're looking for an event driven ACH engine for uploading/downloading files and operations we have built [moov-io/achgateway](https://github.com/moov-io/achgateway) and run it in production. Our article [How and When to use the Moov ACH Library](https://moov.io/blog/education/how-and-when-to-use-the-moov-ach-library/) will help to generate ACH files for upload to your ODFI.

## Table of contents

- [Project status](#project-status)
- [Usage](#usage)
  - As an API
    - [Docker](#docker) ([Config](#configuration-settings))
    - [Release binary](#release-binary) ([Config](#configuration-settings))
    - [Google Cloud](#google-cloud-run-button) ([Config](#configuration-settings))
    - [HTTP API](#http-api) ([Config](#configuration-settings))
    - [Data persistence](#data-persistence)
  - [As a Go module](#go-library)
  - [As a command line tool](#command-line)
  - [As an in-browser parser](#in-browser-ach-file-parser)
- [OpenAPI SDKs](#sdks)
- [Learn about ACH](#learn-about-ach)
- [FAQ](#faq)
- [Getting help](#getting-help)
- [Supported and tested platforms](#supported-and-tested-platforms)
- [Contributing](#contributing)
- [Related projects](#related-projects)

## Project status

Moov ACH is actively used in multiple production environments. Please star the project if you are interested in its progress. The project supports generating and parsing all Standard Entry Class (SEC) codes and validating files according to the Nacha standards. If you have layers above ACH to simplify tasks, perform business operations, or found bugs we would appreciate an issue or pull request. Thanks!

## Usage

The ACH project implements an HTTP server and Go library for creating and modifying ACH files. There are client libraries available for both [Go](https://pkg.go.dev/github.com/moov-io/ach) and [Node/JavaScript](https://github.com/moov-io/ach-node-sdk). We also have an extensive list of [examples](https://pkg.go.dev/github.com/moov-io/ach/examples) of the reader and writer applied to various ACH transaction types.

### Docker

We publish a [public Docker image `moov/ach`](https://hub.docker.com/r/moov/ach/) from Docker Hub or use this repository. No configuration is required to serve on `:8080` and metrics at `:9090/metrics` in Prometheus format.

Pull & start the Docker image:
```
docker pull moov/ach:latest
docker run -p 8080:8080 -p 9090:9090 moov/ach:latest
```

Or save the [`docker-compose.yml`](https://github.com/moov-io/ach/blob/master/docker-compose.yml) file from this repository and run `docker compose up` in the same folder. It publishes the HTTP port `8080` and the admin and metrics port `9090`:
```
docker compose up
```

List files stored in-memory:
```
curl localhost:8080/files
```
```
{"files":[],"error":null}
```

Download an example ACH file. You can also use the file `test/testdata/ppd-debit.ach` in a [clone of this repository](https://github.com/moov-io/ach).
```
curl -sSLO https://raw.githubusercontent.com/moov-io/ach/master/test/testdata/ppd-debit.ach
```

Create a file on the HTTP server:
```
curl -X POST --data-binary "@./ppd-debit.ach" http://localhost:8080/files/create
```
```
{"id":"<YOUR-UNIQUE-FILE-ID>","file":{"id":"<YOUR-UNIQUE-FILE-ID>","fileHeader":{"id":"","immediateDestination":"231380104","immediateOrigin":"121042882", ...}, ...},"error":null}
```

The response has the `id` and the `file` as JSON. If the file fails validation, the response has the `error`, and most validation errors return status `400`. With the default validation, a body with no file header or no file control record, such as an empty body, returns status `500`. The options `allowMissingFileHeader` and `allowMissingFileControl` can allow these records to be absent. The server still stores the file when its `id` is new. If the `id` already exists, the server keeps the earlier file and does not store the new one. See the [API reference](https://moov-io.github.io/ach/api/#post-/files/-fileID-).

Read the ACH file (in JSON form):
```
curl http://localhost:8080/files/<YOUR-UNIQUE-FILE-ID>
```
```
{"file":{"id":"<YOUR-UNIQUE-FILE-ID>","fileHeader":{"id":"","immediateDestination":"231380104","immediateOrigin":"121042882", ...
```

### Release binary

Each [release](https://github.com/moov-io/ach/releases/latest) has a tarball for the ACH HTTP server and the `achcli` tool. You do not need Go or Docker. Assets are named `ach_<version>_<os>_<arch>.tar.gz` (for example `ach_1.70.1_linux_amd64.tar.gz`, `ach_1.70.1_linux_arm64.tar.gz`, `ach_1.70.1_darwin_arm64.tar.gz`, `ach_1.70.1_darwin_amd64.tar.gz`, or `ach_1.70.1_windows_amd64.tar.gz`). Each release also has a `ach_<version>_checksums.txt` file with the SHA-256 checksum of each tarball.

The tarball has two programs: `ach` (the HTTP server) and `achcli` (the [command line tool](https://moov-io.github.io/ach/usage-command-line/)). On Windows they are `ach.exe` and `achcli.exe`.

Download the tarball, extract the server, and start it:

```
# Linux amd64 example - replace the version and os/arch to match your platform
$ curl -sSL "https://github.com/moov-io/ach/releases/download/v1.70.1/ach_1.70.1_linux_amd64.tar.gz" | tar -xz ach
$ ./ach
```

The server serves on `:8080` and the admin and metrics port on `:9090`. Use the same requests as in the [Docker section](#docker):

```
$ curl localhost:8080/ping
PONG
```

```
$ curl localhost:9090/version
v1.70.1
```

The server does not have a `-version` flag. Use the `/version` endpoint on the admin port to get the version.

### Server flags

| Flag | Environmental Variable | Description | Default |
|-----|-----|-----|-----|
| `-http.addr` | `HTTP_BIND_ADDRESS` | Address to bind the HTTP server on. The environmental variable overrides the flag. | `:8080` |
| `-admin.addr` | `HTTP_ADMIN_BIND_ADDRESS` | Address to bind the admin HTTP server (metrics and version) on. The environmental variable overrides the flag. | `:9090` |
| `-log.format` | `LOG_FORMAT` | Format of the log lines. The environmental variable overrides the flag. Options: `json`, `plain` | `plain` |

The server has more settings, which are only environmental variables. See [Configuration settings](#configuration-settings).

Example with flags:

```
$ ./ach -http.addr=:8081 -admin.addr=:9091 -log.format=json
{"level":"info","msg":"Starting ach server version v1.70.1","ts":"2026-12-08T16:12:48Z"}
{"level":"info","msg":"startup binding to :8081 for HTTP server","ts":"2026-12-08T16:12:48Z"}
{"level":"info","msg":"admin listening on [::]:9091","ts":"2026-12-08T16:12:48Z"}
```

### Google Cloud Run button

To get started in a hosted environment you can deploy this project to the Google Cloud Platform.

From your [Google Cloud dashboard](https://console.cloud.google.com/home/dashboard) create a new project and call it:
```
moov-ach-demo
```

Click the button below to deploy this project to Google Cloud.

[![Run on Google Cloud](https://deploy.cloud.run/button.svg)](https://deploy.cloud.run/?git_repo=https://github.com/moov-io/ach&revision=master)

> **Note**: If you get an error about the image being marked as "Do Not Trust" follow the below steps.

<details>
<summary>Error: You launched this custom Cloud Shell image as "Do not trust"</summary>

```
$ cloudshell_open --repo_url "https://github.com/moov-io/ach" --page "shell" --git_branch "master"
Error: You launched this custom Cloud Shell image as "Do not trust".
In this mode, your credentials are not available and this experience
cannot deploy to Cloud Run. Start over and "Trust" the image.
Error: aborting due to untrusted cloud shell environment
```

This error occurs when some security settings on your account / cloud shell are locked down. To run ACH you need to trust the image, so in the top-right click to restart this image as Trusted.

![](./docs/images/gcp-run-button/1-image-trust-settings.png)

Click to "Return to default"

![](./docs/images/gcp-run-button/2-confirm-prompt.png)

Then you'll need to clone down and launch ACH. Pick option #3 to clone this project.

```
cloudshell_open --repo_url "https://github.com/moov-io/ach" --page "shell" --git_branch "master"
```

Start the ACH server inside the cloned repository.
```
go run ./cmd/server
```

Connect to the web preview (e.g. `https://YOUR-ACH-APP-URL.a.run.app:8080/files`)
![](./docs/images/gcp-run-button/3-web-preview.png)

<hr /> <!-- end the details section -->

</details>


In the cloud shell you should be prompted with:
```
Choose a project to deploy this application:
```

Using the arrow keys select:
```
moov-ach-demo
```


You'll then be prompted to choose a region, use the arrow keys to select the region closest to you and hit enter.
```
Choose a region to deploy this application:
```



Upon a successful build you will be given a URL where the API has been deployed:
```
https://YOUR-ACH-APP-URL.a.run.app
```

From the cloud shell you need to cd into the `ach` folder:
```
cd ach
```

Now you can list files stored in-memory:
```
curl https://YOUR-ACH-APP-URL.a.run.app/files
```
You should get this response:
```
{"files":[],"error":null}
```


Create a file on the server:
```
curl -X POST --data-binary "@./test/testdata/ppd-debit.ach" https://YOUR-ACH-APP-URL.a.run.app/files/create
```
You should get this response:
```
{"id":"<YOUR-UNIQUE-FILE-ID>","error":null}
```


Finally, read the contents of the file you've just posted:
```
curl https://YOUR-ACH-APP-URL.a.run.app/files/<YOUR-UNIQUE-FILE-ID>
```

You should get this response:
```
{"file":{"id":"<YOUR-UNIQUE-FILE-ID>","fileHeader":{"id":"...","immediateDestination":"231380104","immediateOrigin":"121042882", ...
```

### HTTP API

The package [`github.com/moov-io/ach/server`](https://pkg.go.dev/github.com/moov-io/ach/server) offers an HTTP and JSON API for creating and editing files. If you're using Go the `ach.File` type can be used, otherwise you can send properly formatted JSON. We have an [example JSON file](test/testdata/ppd-valid.json), but each SEC type will generate different JSON.

Use `POST /files/create` to create a file. The server makes a random ID only when the request body does not have an ID. A nonempty `id` in the body is kept when the server can read the body. If the server cannot read the body, it stores an empty file with a random ID and returns the parse error. Use `POST /files/{fileID}` to create a file with your own ID. The path value `create` is reserved: `POST /files/create` and `POST /files/create/new` do not use it as the ID of the file. The endpoint `POST /files/{fileID}/new` does the same as `POST /files/{fileID}`. It exists because some generated clients need an endpoint that accepts a string body.

Examples: [Go](examples/http/main.go) | [Ruby](https://github.com/moov-io/ruby-ach-demo)

- [Create an ACH file for a payment and get the raw file](https://github.com/moov-io/ruby-ach-demo)


### Configuration settings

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

### File TTL

When `ACH_FILE_TTL` is set, the server checks the stored files every minute. It removes a file when the `FileCreationDate` (`YYMMDD`) in the file header is earlier than the date of the current time minus the TTL. The server compares the dates as text, so a file with a date from 1960 to 1999 is not removed while the cutoff is in the 2000s.

The TTL must be a positive Go duration, such as `240m` or `24h`. Go does not accept `1d`. The server ignores a value that is not valid, without a log message. A value that is invalid, zero or negative turns the cleanup off.

- The server uses the date in the file header. It does not use the time that the file was stored.
- The check compares dates only, in the local time zone of the server. A file with a `FileCreationDate` of today stays, even when the TTL is a few seconds, if the cutoff date is in the 2000s. A very long TTL, such as `262800h`, can move the cutoff to the previous century, and then the text comparison can remove a file that is dated today.
- A file with an empty `FileCreationDate` is removed at the next check.
- The cutoff is the local date after the server subtracts the TTL from the current time. For example, with a TTL of `24h` the server removes files that have a `FileCreationDate` before the local date of 24 hours ago. A daylight saving time change can move this date.

To remove a file at any time, use `DELETE /files/{fileID}`.

### Data persistence
By design ACH **does not persist** (save) any data about the files, batches, or entry details created. The only storage occurs in memory of the process and upon restart ACH will have no files, batches, or data saved. Also, no in memory encryption of the data is performed.


### Go library

This project uses [Go Modules](https://go.dev/blog/using-go-modules) and Go v1.26 or newer. See [Golang's install instructions](https://golang.org/doc/install) for help in setting up Go. You can download the source code and we offer [tagged and released versions](https://github.com/moov-io/ach/releases/latest) as well. We highly recommend you use a tagged release for production.

```
# Pull down into the Go Module cache
$ go get -u github.com/moov-io/ach

# Show the documentation for the BatchHeader package
$ go doc github.com/moov-io/ach BatchHeader
```

The package [`github.com/moov-io/ach`](https://pkg.go.dev/github.com/moov-io/ach) offers a Go-based ACH file reader and writer. To get started, check out a specific example:

<details>
<summary>Supported Standard Entry Class (SEC) codes</summary>

| SEC Code | Description                                  | Example                                  | Read                | Write                                            |
|----------|---------------------------------------|------------------------------------------|-----------------------------------|------------------------------------|
| ACK      | Acknowledgment Entry for CCD          | [Credit](examples/testdata/ack-read.ach) | [ACK Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-AckRead) | [ACK Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-AckWrite) |
| ADV      | Automated Accounting Advice           | [Accounting Advice](test/ach-adv-read/adv-read.ach) | [ADV Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-AdvRead) | [ADV Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-AdvWrite) |
| ARC      | Accounts Receivable Entry             | [Debit](test/ach-arc-read/arc-debit.ach) | [ARC Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-ArcReadDebit) | [ARC Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-ArcWriteDebit) |
| ATX      | Acknowledgment Entry for CTX          | [Credit](test/ach-atx-read/atx-read.ach)  | [ATX Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-AtxRead) | [ATX Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-AtxWrite) |
| BOC      | Back Office Conversion                | [Debit](test/ach-boc-read/boc-debit.ach) | [BOC Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-BocReadDebit) | [BOC Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-BocWriteDebit) |
| CCD      | Corporate credit or debit             | [Debit](test/ach-ccd-read/ccd-debit.ach) | [CCD Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-CcdReadDebit) | [CCD Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-CcdWriteDebit) |
| CIE      | Customer-Initiated Entry              | [Credit](test/ach-cie-read/cie-credit.ach) | [CIE Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-CieRead) | [CIE Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-CieWrite) |
| COR      | Automated Notification of Change(NOC) | [NOC](test/ach-cor-read/cor-read.ach)   | [COR Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-CorReadCredit) | [COR Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-CorWriteCredit) |
| CTX      | Corporate Trade Exchange              | [Debit](test/ach-ctx-read/ctx-debit.ach) | [CTX Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-CtxReadDebit) | [CTX Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-CtxWriteDebit) |
| DNE      | Death Notification Entry              | [DNE](test/ach-dne-read/dne-read.ach)   | [DNE Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-DneRead) | [DNE Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-DneWrite) |
| ENR      | Automatic Enrollment Entry            | [ENR](test/ach-enr-read/enr-read.ach)   | [ENR Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-EnrRead) | [ENR Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-EnrWrite) |
| IAT      | International ACH Transactions        | [Credit](test/ach-iat-read/iat-credit.ach) | [IAT Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-IatReadMixedCreditDebit) | [IAT Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-IatWriteMixedCreditDebit) |
| MTE      | Machine Transfer Entry                | [Credit](test/ach-mte-read/mte-read.ach)   | [MTE Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-MteReadDebit) | [MTE Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-MteWriteDebit) |
| POP      | Point of Purchase                     | [Debit](test/ach-pop-read/pop-debit.ach) | [POP Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-PopReadDebit) | [POP Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-PopWriteDebit) |
| POS      | Point of Sale                         | [Debit](test/ach-pos-read/pos-debit.ach) | [POS Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-PosReadDebit) | [POS Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-PosWriteDebit) |
| PPD      | Prearranged payment and deposits      | [Debit](test/ach-ppd-read/ppd-debit.ach) [Credit](test/ach-ppd-read/ppd-credit.ach) | [PPD Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-PpdReadCredit) | [PPD Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-PpdWriteCredit) |
| RCK      | Represented Check Entries             | [Debit](test/ach-rck-read/rck-debit.ach) | [RCK Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-RckReadDebit) | [RCK Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-RckWriteDebit) |
| SHR      | Shared Network Entry                  | [Debit](test/ach-shr-read/shr-debit.ach) | [SHR Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-ShrReadDebit) | [SHR Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-ShrWrite) |
| TEL      | Telephone-Initiated Entry             | [Debit](test/ach-tel-read/tel-debit.ach) | [TEL Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-TelReadDebit) | [TEL Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-TelWriteDebit) |
| TRC      | Truncated Check Entry                 | [Debit](test/ach-trc-read/trc-debit.ach) | [TRC Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-TrcReadDebit) | [TRC Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-TrcWriteDebit) |
| TRX      | Check Truncation Entries Exchange     | [Debit](test/ach-trx-read/trx-debit.ach) | [TRX Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-TrxReadDebit) | [TRX Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-TrxWriteDebit) |
| WEB      | Internet-initiated Entries            | [Credit](test/ach-web-read/web-credit.ach) | [WEB Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-WebReadCredit) | [WEB Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-WebWriteCredit) |
| XCK      | Destroyed Check Entry                 | [Debit](test/ach-xck-read/xck-debit.ach)  | [XCK Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-XckReadDebit) | [XCK Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-XckWriteDebit) |

</details>

<details>
<summary>Segment Files</summary>

| SEC Code | Name                                  | Example                                  | Read                | Write                                            |
|----------|---------------------------------------|------------------------------------------|-----------------------------------|------------------------------------|
| IAT      | International ACH Transactions        | [Credit](test/ach-iat-read/iat-credit.ach) | [IAT Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-IatReadMixedCreditDebit) | [IAT Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-IatWriteMixedCreditDebit) |
| PPD      | Prearranged payment and deposits      | [Debit](test/ach-ppd-read/ppd-debit.ach) [Credit](test/ach-ppd-read/ppd-credit.ach) | [PPD Read](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-PpdReadSegmentFile) | [PPD Write](https://pkg.go.dev/github.com/moov-io/ach/examples#example-package-PpdWriteSegmentFile) |

</details>

### Command line

On each release there's an `achcli` utility released. This tool can display ACH files in a human-readable format which is easier to read than their plaintext format. It also allows masking `DFIAccountNumber` values with the `-mask` flag.

Download the [latest release for your computer](https://github.com/moov-io/ach/releases/latest)

```
$ achcli test/testdata/ppd-debit.ach
Describing ACH file 'test/testdata/ppd-debit.ach'

  Origin     OriginName    Destination  DestinationName       FileCreationDate  FileCreationTime
  121042882  My Bank Name  231380104    Federal Reserve Bank  190624            0000

  BatchNumber  SECCode  ServiceClassCode  CompanyName      DiscretionaryData  Identification  EntryDescription  DescriptiveDate
  1            PPD      225 (Debits Only)  Name on Account                     121042882       REG.SALARY

    TransactionCode   RDFIIdentification  AccountNumber      Amount     Name                    TraceNumber      Category
    27 (Checking Debit)  23138010            12345678           100000000  Receiver Account Name   121042880000001

  ServiceClassCode  EntryAddendaCount  EntryHash  TotalDebits  TotalCredits  MACCode  ODFIIdentification  BatchNumber
  225 (Debits Only)  1                  23138010   100000000    0                      12104288            1

  BatchCount  BlockCount  EntryAddendaCount  TotalDebitAmount  TotalCreditAmount
  1           1           1                  100000000         0
```

### In-browser ACH file parser
Using our [in-browser utility](https://moov-io.github.io/ach/webui/), you can instantly convert ACH files into JSON. Either paste in ACH file content directly or choose a file from your local machine. This tool is particularly useful if you're handling sensitive PII or want perform some quick tests, as operations are fully client-side with nothing stored in memory.

### SDKs

Below are some SDKs generated from the API documentation:

- [Node SDK](https://www.npmjs.com/package/ach-node-sdk) | [GitHub](https://github.com/moov-io/ach-node-sdk)

### OpenAPI Guide

This project includes an [OpenAPI 3.0.2 specification](openapi.yaml) that describes the HTTP API for creating, parsing, and validating ACH files. The OpenAPI spec can be used to:

- **Generate client SDKs** in various programming languages
- **Integrate with API documentation tools** like Swagger UI or Redoc
- **Automate API testing** and validation
- **Design and mock APIs** before implementation

#### Using the OpenAPI Specification

The OpenAPI specification is available in the repository root as `openapi.yaml`. You can use it with various tools:

**Generate Client SDKs:**
```bash
# Using OpenAPI Generator
openapi-generator-cli generate -i openapi.yaml -g go -o ./client/go

# Using Swagger Codegen
swagger-codegen generate -i openapi.yaml -l java -o ./client/java

# Using AutoRest (for .NET)
autorest --input-file=openapi.yaml --csharp --output-folder=./client/csharp
```

**Interactive Documentation:**
- View the spec in [Swagger Editor](https://editor.swagger.io/) by uploading the `openapi.yaml` file
- Use [Redoc](https://redocly.github.io/redoc/) for beautiful API documentation
- Run a local Swagger UI server with the spec

**API Testing:**
- Use tools like [Postman](https://www.postman.com/) or [Insomnia](https://insomnia.rest/) to import the OpenAPI spec
- Generate test cases based on the API definition
- Validate API responses against the schema

#### Key API Endpoints

The ACH API provides the following main endpoints (see the [OpenAPI specification](openapi.yaml) for full request and response schemas):

- `GET /ping` - Health check
- `GET /files` - List all ACH files
- `POST /files/create` - Create an ACH file (generated ID) from JSON or plaintext
- `POST /files/{fileID}` - Create an ACH file with a specific ID from JSON or plaintext
- `POST /files/{fileID}/new` - Create a new ACH file
- `GET /files/{fileID}` - Retrieve a specific ACH file
- `GET /files/{fileID}/build` - Build an ACH file (calculate control records)
- `GET /files/{fileID}/contents` - Get Nacha-formatted file contents
- `GET /files/{fileID}/validate` - Validate an ACH file
- `POST /files/{fileID}/validate` - Validate an ACH file with custom options
- `DELETE /files/{fileID}` - Delete an ACH file
- `GET /files/{fileID}/batches` - List batches in a file
- `POST /files/{fileID}/batches` - Append a batch to a file
- `GET /files/{fileID}/batches/{batchID}` - Retrieve a batch
- `DELETE /files/{fileID}/batches/{batchID}` - Delete a batch
- `POST /files/{fileID}/segment` - Segment an ACH file into credit and debit files
- `POST /segment` - Segment an ACH file provided in the request body
- `POST /files/{fileID}/flatten` - Flatten batches in an ACH file
- `POST /files/{fileID}/reverse` - Reverse an ACH file
- `POST /files/{fileID}/balance` - Add an offsetting entry to balance an ACH file
- `POST /merge` - Merge ACH files

#### Validation Options

The API supports extensive validation options that can be passed as query parameters to customize validation behavior:

- `skipAll` - Skip all validation
- `allowEmptyIndividualName` - Allow empty individual name fields
- `allowInvalidAmounts` - Allow invalid amounts
- `customTraceNumbers` - Allow custom trace numbers
- `bypassBatchValidation` - Skip batch validation
- And many more...

See the OpenAPI specification for the complete list of validation options.

#### Example Usage

Here's an example of creating an ACH file using the API:

```bash
curl -X POST "http://localhost:8080/files/my-file-id" \
  -H "Content-Type: application/json" \
  -d '{
    "fileHeader": {
      "immediateDestination": "231380104",
      "immediateOrigin": "121042882",
      "fileCreationDate": "190625",
      "immediateDestinationName": "Federal Reserve Bank",
      "immediateOriginName": "My Bank Name"
    },
    "batches": [
      {
        "batchHeader": {
          "serviceClassCode": 220,
          "companyName": "Name on Account",
          "companyIdentification": "121042882",
          "standardEntryClassCode": "PPD",
          "companyEntryDescription": "REG.SALARY",
          "effectiveEntryDate": "190625",
          "ODFIIdentification": "12104288"
        },
        "entryDetails": [
          {
            "transactionCode": 22,
            "RDFIIdentification": "23138010",
            "checkDigit": "4",
            "DFIAccountNumber": "12345678",
            "amount": 100000000,
            "identificationNumber": "012104288000001",
            "individualName": "Receiver Account Name",
            "traceNumber": "121042880000001"
          }
        ]
      }
    ]
  }'
```

For more details on the API structure and available endpoints, refer to the [OpenAPI specification](openapi.yaml).

## Learn about ACH

- [Official Nacha ACH Guide for Developers](https://dev-ach-guide.pantheonsite.io/)
- [Intro to ACH](https://moov-io.github.io/ach/intro/)
- [Create an ACH File](https://moov-io.github.io/ach/create-file/)
- [ACH File Structure](https://moov-io.github.io/ach/file-structure/)
- [Balanced Offset Files](https://moov-io.github.io/ach/balanced-offset/)
- [Merging Files](https://moov-io.github.io/ach/merging-files/)

## FAQ
<details open="true">
<summary ><b>Is there an in-browser tool for converting ACH files into JSON?</b></summary>
Yes! You can find our browser utility at <a href="https://moov-io.github.io/ach/webui/">https://moov-io.github.io/ach/webui/</a>.
</details>
<details open="true">
<summary><b>Is my data being saved somewhere?</b></summary>
No, we do not save any data related to files, batch, or entry details. All processing is done in-memory.
</details>
<details open="true">
<summary><b>What ACH transaction types are supported?</b></summary>
We support generating and parsing all Standard Entry Class (SEC) codes.
</details>
<details open="true">
<summary><b>Where can I find the official Nacha Operating Rules?</b></summary>
You can purchase the most recent Nacha Operating Rules and Guidelines resource directly from their <a href="https://www.nacha.org/store">webstore</a>. Additionally, Nacha has published a <a href="https://dev-ach-guide.pantheonsite.io/">free ACH guide for developers</a>.
</details>

## Getting help

If you have ACH-specific questions, NACHA (National Automated Clearing House Association) has their [complete specification](docs/2013-Corporate-Rules-and-Guidelines.pdf) for all file formats and message types.

 channel | info
 ------- | -------
 [Project Documentation](https://moov-io.github.io/ach/) | Our project documentation available online.
Twitter [@moov](https://twitter.com/moov)	| You can follow Moov.io's Twitter feed to get updates on our project(s). You can also tweet us questions or just share blogs or stories.
[GitHub Issue](https://github.com/moov-io/ach/issues/new) | If you are able to reproduce a problem please open a GitHub Issue under the specific project that caused the error.
[moov-io slack](https://slack.moov.io/) | Join our slack channel to have an interactive discussion about the development of the project.

## Supported and tested platforms

- 64-bit Linux (Ubuntu, Debian), macOS, and Windows
- Raspberry Pi

Note: 32-bit platforms have known issues and are not supported.

## Contributing

Yes please! Please review our [Contributing guide](CONTRIBUTING.md) and [Code of Conduct](CODE_OF_CONDUCT.md) to get started! Check out our [issues for first time contributors](https://github.com/moov-io/ach/contribute) for something to help out with.

This project uses [Go Modules](https://go.dev/blog/using-go-modules) and Go v1.26 or newer. See [Golang's install instructions](https://golang.org/doc/install) for help setting up Go. You can download the source code and we offer [tagged and released versions](https://github.com/moov-io/ach/releases/latest) as well. We highly recommend you use a tagged release for production.

### Releasing

To make a release of ach simply open a pull request with `CHANGELOG.md` and `version.go` updated with the next version number and details. You'll also need to push the tag (i.e. `git push origin v1.0.0`) to origin in order for CI to make the release.

### Testing

We maintain a comprehensive suite of unit tests and recommend table-driven testing when a particular function warrants several very similar test cases. To run all test files in the current directory, use `go test`.

### Fuzzing

We currently run fuzzing over ACH in the form of a [Github Action](https://github.com/moov-io/ach/actions/workflows/fuzz.yml). Please report crashes examples to [`oss@moov.io`](mailto:oss@moov.io). Thanks!

## Related projects
As part of Moov's initiative to offer open source fintech infrastructure, we have a large collection of active projects you may find useful:

- [Moov Watchman](https://github.com/moov-io/watchman) offers search functions over numerous trade sanction lists from the United States and European Union.

- [Moov Fed](https://github.com/moov-io/fed) implements utility services for searching the United States Federal Reserve System such as ABA routing numbers, financial institution name lookup, and FedACH and Fedwire routing information.

- [Moov Wire](https://github.com/moov-io/wire) implements an interface to write files for the Fedwire Funds Service, a real-time gross settlement funds transfer system operated by the United States Federal Reserve Banks.

- [Moov Image Cash Letter](https://github.com/moov-io/imagecashletter) implements Image Cash Letter (ICL) files used for Check21, X.9 or check truncation files for exchange and remote deposit in the U.S.

- [Moov Metro 2](https://github.com/moov-io/metro2) provides a way to easily read, create, and validate Metro 2 format, which is used for consumer credit history reporting by the United States credit bureaus.


## License

Apache License 2.0 - See [LICENSE](LICENSE) for details.
