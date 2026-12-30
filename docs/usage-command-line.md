---
layout: page
title: Command line
hide_hero: true
show_sidebar: false
menubar: docs-menu
---

# Command line

On each release there's an `achcli` utility released. This tool can display ACH files in a human-readable format which is easier to read than their plaintext format. It also allows masking `DFIAccountNumber` values with the `-mask` flag.

## Options

```
$ achcli -help
achcli is a tool for displaying Nacha formatted ACH files in a human readable format.

USAGE
   achcli [-mask] [-pretty] [-validate opts.json] file.ach|-

EXAMPLES
  achcli -diff first.ach second.ach    Show differing header, batch, entry, addenda and control fields
  achcli -mask file.ach                Print file details with personally identifiable information partially removed
  achcli -mask -diff first.ach second.ach  Diff two files with account numbers and names masked
  achcli -reformat=json first.ach      Convert an incoming ACH file into another format (options: ach, json)
  achcli -reformat=json - < file.ach   Read the input from stdin instead of a file
  achcli -reverse=261215 file.ach      Write a reversal of the file with this Effective Entry Date to stdout
  achcli -diff first.ach - < second.ach  Diff a file against stdin
  achcli -validate opts.json file.ach  Read an ACH File with the provided ValidateOpts
  achcli -validate-totals file.ach     Validate original raw ACH file and batch control totals
  achcli -validate-totals -reformat=json file.ach  Write JSON to stdout if original totals pass
  achcli -validate-totals - < file.ach   Validate original control totals from stdin
  achcli -validate-file -reformat=json file.ach  Write JSON to stdout if File.ValidateWith passes
  achcli -version                      Print the version of achcli (Example: v1.70.1)
  achcli 20060102.ach                  Summarize an ACH file for human readability

FLAGS
  -diff
        Compare two files against each other
  -fix
        Trigger fix tasks
  -flatten
        Flatten batches in each file
  -mask
        Mask/hide full account numbers and individual names
  -mask.accounts
        Mask/hide full account numbers
  -mask.corrections
        Mask/Hide Corrected Data in Addenda98 records
  -mask.names
        Mask/hide full individual names
  -merge
        Merge files before describing
  -pretty
        Display all values in their human readable format
  -pretty.amounts
        Display human readable amounts instead of exact values
  -reformat string
        Reformat an incoming ACH file to another format
  -reverse string
        Write a reversal of an ACH file to stdout with this EffectiveEntryDate (YYMMDD)
  -skip-validation
        Skip all validation checks
  -update-eed string
        Set the EffectiveEntryDate to a new value
  -v    Print verbose details about each ACH file
  -validate string
        Path to config file in json format to enable validation opts
  -validate-file
        Like -validate-totals, but check with File.ValidateWith as the HTTP server's validate endpoint does
  -validate-totals
        Validate original raw ACH control totals; with -reformat write to stdout if they pass
  -version
        Print moov-io/ach cli version
```

## Install and Usage

Install `achcli` with Go:

```
$ go install github.com/moov-io/ach/cmd/achcli@latest
```

Or download a release tarball from the [latest release](https://github.com/moov-io/ach/releases/latest). Assets are named `ach_<version>_<os>_<arch>.tar.gz` (for example `ach_1.70.1_linux_amd64.tar.gz`, `ach_1.70.1_linux_arm64.tar.gz`, `ach_1.70.1_darwin_arm64.tar.gz`, `ach_1.70.1_darwin_amd64.tar.gz`, or `ach_1.70.1_windows_amd64.tar.gz`):

```
# Linux amd64 example — replace the version and os/arch to match your platform
$ curl -sSL "https://github.com/moov-io/ach/releases/download/v1.70.1/ach_1.70.1_linux_amd64.tar.gz" | tar -xz achcli
$ chmod +x achcli
```

```
$ achcli test/testdata/ppd-debit.ach
Describing ACH file 'test/testdata/ppd-debit.ach'

  Origin      OriginName               Destination  DestinationName          FileCreationDate  FileCreationTime
   121042882  My Bank Name              231380104   Federal Reserve Bank     190624            0000

  BatchNumber  SECCode  ServiceClassCode    CompanyName       DiscretionaryData     Identification  EntryDescription  EffectiveEntryDate  DescriptiveDate
  0000001      PPD      225 (Debits  Only)  Name on Account                         121042882       REG.SALARY        190625

    TransactionCode       RDFIIdentification  AccountNumber      Amount     Name                    IdentificationNumber  TraceNumber      Category
    27 (Checking Debit)   23138010            12345678           100000000  Receiver Account Name                         121042880000001  Forward

  ServiceClassCode    EntryAddendaCount  EntryHash   TotalDebits  TotalCredits  MACCode              ODFIIdentification  BatchNumber
  225 (Debits  Only)  000001             0023138010  100000000    0                                  12104288            0000001

  BatchCount  BlockCount  EntryAddendaCount  TotalDebitAmount  TotalCreditAmount
  000001      000001      00000001           100000000         0
```

## Validation options

Use the `-validate` flag to read an ACH file with custom validation options. The flag takes the path to a JSON file. The keys are the [validation options](https://moov-io.github.io/ach/custom-validation/) in camelCase, such as `skipAll`, `requireABAOrigin`, `customTraceNumbers` and `allowZeroBatches`. Keys that `achcli` does not know are ignored. Set a key to `true` to turn the option on.

Example `opts.json`:

```json
{"skipAll":true}
```

```
$ achcli -validate opts.json file.ach
```

The server accepts the same keys as [query parameters and in the request body](https://moov-io.github.io/ach/create-file/#validate-options).

## Read a file from stdin

Use `-` as the file name to read the file from stdin. This works when you describe a file, and with `-diff`, `-reformat`, `-reverse`, `-validate-totals` and `-validate-file`. The `-fix` flag writes a file next to the input file, so it does not read stdin.

```
$ achcli -reformat=json - < test/testdata/ppd-debit.ach
```

## Check control totals and the whole file

The `-validate-totals` flag checks the file and batch counts, entry hashes, and debit and credit totals in a raw ACH file. The `-validate-file` flag runs the same checks, and also checks the file with the validation that the HTTP server uses for `/files/{fileID}/validate`. Both flags exit with status `0` when every file passes, and with status `1` when a file fails. They are quiet when the files pass.

```
$ achcli -validate-totals first.ach second.ach
$ achcli -validate-file first.ach
```

With `-reformat`, they write the file to stdout in the new format when the checks pass.

```
$ achcli -validate-totals -reformat=json first.ach
```

## Reverse a file

The `-reverse` flag writes a [reversal](https://moov-io.github.io/ach/reversals/) of one file to stdout. The value is the Effective Entry Date of the reversal, in the Nacha date format `YYMMDD`. The input file is not changed.

```
$ achcli -reverse=261215 input.ach > reversal.ach
```

The output is a Nacha file. Add `-reformat=json` to get JSON. Like `File.Reversal`, the command sets the File Creation Date to the Effective Entry Date, and it reverses every entry in the file.

The command checks the input file and its reversal. If one of them is not valid, or if the file has IAT or ADV batches, it exits with status `1` and writes nothing to stdout. Errors and the output of `-v` go to stderr.

- You can set validation options with `-validate` or in JSON input. The command refuses `skipAll`, `unequalAddendaCounts` and `bypassBatchValidation`, and also the `-skip-validation` flag.
- Control records in JSON input must match the batch headers and the entries. Other commands calculate them again when they read JSON, so a file with old control records can fail here. Update the control records, or remove them. The command does not check control records that are not in the JSON.
- A batch in JSON input that has entries must have a batch header. Other commands skip a batch when its `batchHeader` is `null`.
- The command does not check the block count, in Nacha or JSON input. The reversal gets a new one.
- You cannot use `-mask` or `-pretty` flags with `-reverse`.

## Fix a file

The `-fix` flag changes a file. The `-update-eed` flag sets a new `EffectiveEntryDate` in each batch header. It does not change the header of an IAT batch. Use the Nacha date format `YYMMDD`. When writing a Nacha file, the command returns an error if the value is not a valid date. A blank value (only spaces) is accepted. These options skip the date check: `-skip-validation`, `skipAll` and `bypassBatchValidation` in the `-validate` file. If the date check is skipped, the command cuts a longer value to 6 characters. The command writes the changed file next to the input file and prints its path.

```
$ achcli -fix -update-eed=261215 input.ach
Fixed file: input.ach.fix
```
