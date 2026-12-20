---
layout: page
title: Docker
hide_hero: true
show_sidebar: false
menubar: docs-menu
---

# Docker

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

## Virtual Sandbox

Want to try the Moov ACH API without installing Docker or pulling an image? Beeceptor uses the [Moov ACH OpenAPI (Swagger) specification](https://github.com/moov-io/ach/blob/master/openapi.yaml) to create a virtual sandbox in a few minutes. No download or sign-up is required.

<a href="https://beeceptor.com/openapi-mock-server/?url=https%3A%2F%2Fraw.githubusercontent.com%2Fmoov-io%2Fach%2Fmaster%2Fopenapi.yaml"><img src="https://cdn.beeceptor.com/assets/images/buttons/mock-openapi-with-beeceptor.png" alt="Launch virtual sandbox on Beeceptor" width="376" /></a>

Set `SANDBOX_URL` to the base URL Beeceptor gives you, then request a simulated list of ACH files:

```sh
curl "$SANDBOX_URL/files"
```

Use only synthetic data in the sandbox. To create and validate ACH files, run the Docker image as described above.
