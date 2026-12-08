---
layout: page
title: Balanced offset
hide_hero: true
show_sidebar: false
menubar: docs-menu
---

# Balanced offsets

ACH files can have "offset records" which are [EntryDetail](https://godoc.org/github.com/moov-io/ach#EntryDetail) records that balance a file's debits and credits. This means if there are debits, there is a credit offset matching the sum of the debits. If there are credits, there is a debit offset matching the sum of the credits. They are mutually exclusive.

Offset files are used to offset transactions from a single account inside of the ODFI. The Offset is the last record which settles the funds into a single ODFI account.

## Setting offset metadata

An ACH [Batch](https://godoc.org/github.com/moov-io/ach#Batch) supports calling [WithOffset](https://godoc.org/github.com/moov-io/ach#Batch.WithOffset) to set offset information such as routing number, account number, account type, and a description.

```go
bh := ach.NewBatchHeader()
// fill in the fields

ed := ach.NewEntryDetail()
// fill in the fields

batch := ach.NewBatch(bh)
batch.AddEntry(ed)
batch.WithOffset(&ach.Offset{
    RoutingNumber: "...",
    AccountNumber: "...",
    AccountType: OffsetSavings,
    Description: "...",
})

// On each batch.Create() call the offset record will be re-tabulated
```

## HTTP API

The [HTTP server](https://moov-io.github.io/ach/usage-docker/) supports [balancing existing batches](https://moov-io.github.io/ach/api/#post-/files/-fileID-/balance) and [adding new batches to be balanced](https://moov-io.github.io/ach/api/#post-/files/-fileID-/batches).

The balance endpoint needs the offset account in the request body. The `routingNumber`, `accountNumber` and `accountType` fields are required. The `accountType` is `checking` or `savings`. The `description` field is optional. The server stores the balanced file as a new file and returns its ID.

```
curl -X POST -d '{"routingNumber":"121042882","accountNumber":"123456789","accountType":"checking","description":"OFFSET"}' http://localhost:8080/files/{fileID}/balance
{"id":"43fe7d0fc2b85396f105d1c383769b6b73c68139","error":null}
```

A request with a missing field, an unknown `accountType` or a body that is not JSON returns a `400` response.
