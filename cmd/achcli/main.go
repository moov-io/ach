// Copyright 2019 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/moov-io/ach"
	"github.com/moov-io/ach/cmd/achcli/describe/mask"
	"github.com/moov-io/ach/cmd/achcli/fix"
)

var (
	flagVerbose = flag.Bool("v", false, "Print verbose details about each ACH file")
	flagVersion = flag.Bool("version", false, "Print moov-io/ach cli version")

	flagDiff     = flag.Bool("diff", false, "Compare two files against each other")
	flagFlatten  = flag.Bool("flatten", false, "Flatten batches in each file")
	flagMerge    = flag.Bool("merge", false, "Merge files before describing")
	flagReformat = flag.String("reformat", "", "Reformat an incoming ACH file to another format")
	flagReverse  = flag.String("reverse", "", "Write a reversal of an ACH file to stdout with this EffectiveEntryDate (YYMMDD)")

	flagMask              = flag.Bool("mask", false, "Mask/hide full account numbers and individual names")
	flagMaskAccounts      = flag.Bool("mask.accounts", false, "Mask/hide full account numbers")
	flagMaskCorrectedData = flag.Bool("mask.corrections", false, "Mask/Hide Corrected Data in Addenda98 records")
	flagMaskNames         = flag.Bool("mask.names", false, "Mask/hide full individual names")

	flagPretty        = flag.Bool("pretty", false, "Display all values in their human readable format")
	flagPrettyAmounts = flag.Bool("pretty.amounts", false, "Display human readable amounts instead of exact values")

	flagSkipValidation = flag.Bool("skip-validation", false, "Skip all validation checks")
	flagValidateOpts   = flag.String("validate", "", "Path to config file in json format to enable validation opts")
	flagValidateTotals = flag.Bool("validate-totals", false, "Validate original raw ACH control totals; with -reformat write to stdout if they pass")
	flagSummary        = flag.Bool("summary", false, "Write validated file counts and debit and credit totals to stdout as JSON")
	flagValidateFile   = flag.Bool("validate-file", false, "Like -validate-totals, but check with File.ValidateWith as the HTTP server's validate endpoint does")

	// Fix commands
	flagFix       = flag.Bool("fix", false, "Trigger fix tasks")
	flagUpdateEED = flag.String("update-eed", "", "Set the EffectiveEntryDate to a new value")

	// reversing is true when -reverse was given, also when its value is empty.
	reversing bool
	// messages is where errors and -v output go. With -reverse or -summary stdout holds only the result.
	messages = os.Stdout
)

func main() {
	// Parsing stops at -h, so -summary after it is not parsed yet; check the raw arguments too.
	summaryArg := summaryRequested(os.Args[1:])
	flag.Usage = func() {
		out := os.Stdout
		if *flagSummary || summaryArg {
			out = os.Stderr
		}
		help(out)
	}
	flag.CommandLine.Init(os.Args[0], flag.ContinueOnError)
	if err := flag.CommandLine.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			if v, ok := selectedValidation(); ok {
				if *flagSummary || summaryArg {
					messages = os.Stderr
				}
				exitOnError(fmt.Errorf("%s cannot be combined with help", v.flag))
			}
			return
		}
		os.Exit(2)
	}
	if isFlagSet("reverse") {
		reversing = true
		messages = os.Stderr
	}

	if *flagSummary {
		messages = os.Stderr
		if _, ok := selectedValidation(); !ok {
			exitOnError(errors.New("-summary requires -validate-totals or -validate-file"))
		}
	}
	if v, ok := selectedValidation(); ok {
		exitOnError(validateTotalsFlags(v))
		exitOnError(validateTotalsFiles(v, flag.Args(), readValidationOpts(*flagValidateOpts), *flagReformat, *flagSummary))
		if *flagVerbose && *flagReformat == "" && !*flagSummary {
			fmt.Printf("Validated %d ACH file(s)\n", len(flag.Args()))
		}
		return
	}

	if *flagVersion {
		fmt.Printf("moov-io/ach:%s cli tool\n", ach.Version)
		return
	}
	printVerbose("moov-io/ach:%s cli tool\n", ach.Version)

	args := flag.Args()

	if reversing {
		exitOnError(reverseFile(*flagReverse, *flagReformat, args, readValidationOpts(*flagValidateOpts)))
		return
	}

	// error conditions, verify we're okay for whatever the task at hand is
	switch {
	case *flagDiff && len(args) != 2:
		fmt.Printf("with -diff exactly two files are expected, found %d files\n", len(args))
		os.Exit(1)
	}

	// minor debugging
	printVerbose("found %d ACH files to describe: %s\n", len(args), strings.Join(args, ", "))

	// checking input files
	if len(args) == 0 {
		flag.Usage()
		os.Exit(1)
	}

	// Read validation options from the command
	validateOpts := readValidationOpts(*flagValidateOpts)

	// pick our command to do
	switch {
	case *flagDiff:
		if err := diffFiles(args, validateOpts, maskOptions()); err != nil {
			fmt.Printf("ERROR: %v\n", err)
			os.Exit(1)
		}

	case *flagFix:
		if len(args) != 1 {
			fmt.Printf("ERROR: unexpected %d arguments: %#v\n", len(args), args)
			os.Exit(1)
		}
		if err := rejectStdinFix(args[0]); err != nil {
			fmt.Printf("ERROR: %v\n", err)
			os.Exit(1)
		}
		conf := fix.Config{
			UpdateEED: *flagUpdateEED,
		}
		newpath, err := fix.Perform(args[0], flagValidateOpts, flagSkipValidation, conf)
		if err != nil {
			fmt.Printf("ERROR: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Fixed file: %s\n", newpath)

	case *flagReformat != "":
		if len(args) != 1 {
			fmt.Printf("ERROR: -reformat requires exactly one file, found %d\n", len(args))
			os.Exit(1)
		}
		// The reformatted file carries every value in full, so don't let it pass as masked.
		if maskOptions() != (mask.Options{}) {
			fmt.Println("ERROR: -reformat cannot be combined with -mask flags")
			os.Exit(1)
		}
		if *flagMerge || *flagFlatten {
			fmt.Println("ERROR: -reformat cannot be combined with -merge or -flatten")
			os.Exit(1)
		}
		exitOnError(reformat(*flagReformat, args[0], validateOpts))

	default:
		if err := dumpFiles(args, validateOpts); err != nil {
			fmt.Printf("ERROR: %v\n", err)
			os.Exit(1)
		}
	}
}

// isFlagSet returns true when the flag was given, also when its value is empty.
func isFlagSet(name string) bool {
	found := false
	flag.Visit(func(f *flag.Flag) {
		found = found || f.Name == name
	})
	return found
}

func printVerbose(format string, args ...any) {
	if *flagVerbose {
		fmt.Fprintf(messages, format, args...)
	}
}

func exitOnError(err error) {
	if err != nil {
		fmt.Fprintf(messages, "ERROR: %v\n", err)
		os.Exit(1)
	}
}

// maskOptions returns which values -mask and the -mask.* flags hide.
func maskOptions() mask.Options {
	return mask.Options{
		MaskAccountNumbers: *flagMask || *flagMaskAccounts,
		MaskCorrectedData:  *flagMask || *flagMaskCorrectedData,
		MaskNames:          *flagMask || *flagMaskNames,
	}
}

func readValidationOpts(path string) *ach.ValidateOpts {
	var opts ach.ValidateOpts

	if *flagSkipValidation {
		opts.SkipAll = true
		return &opts
	}

	if path != "" {
		// read config file
		bs, err := os.ReadFile(path)
		if err != nil {
			exitOnError(fmt.Errorf("reading validate opts failed: %w", err))
		}
		if err := json.Unmarshal(bs, &opts); err != nil {
			exitOnError(fmt.Errorf("unmarshal of validate opts failed: %w", err))
		}
		return &opts
	}
	return nil
}
