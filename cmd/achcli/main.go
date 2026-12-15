// Copyright 2019 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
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
	flagValidateFile   = flag.Bool("validate-file", false, "Like -validate-totals, but check with File.ValidateWith as the HTTP server's validate endpoint does")

	// Fix commands
	flagFix       = flag.Bool("fix", false, "Trigger fix tasks")
	flagUpdateEED = flag.String("update-eed", "", "Set the EffectiveEntryDate to a new value")
)

func main() {
	flag.Usage = help
	flag.CommandLine.Init(os.Args[0], flag.ContinueOnError)
	if err := flag.CommandLine.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			if v, ok := selectedValidation(); ok {
				fmt.Printf("ERROR: %s cannot be combined with help\n", v.flag)
				os.Exit(1)
			}
			return
		}
		os.Exit(2)
	}

	if v, ok := selectedValidation(); ok {
		if err := validateTotalsFlags(v); err != nil {
			fmt.Printf("ERROR: %v\n", err)
			os.Exit(1)
		}
		if err := validateTotalsFiles(v, flag.Args(), readValidationOpts(*flagValidateOpts), *flagReformat); err != nil {
			fmt.Printf("ERROR: %v\n", err)
			os.Exit(1)
		}
		if *flagVerbose && *flagReformat == "" {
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
	case isFlagSet("reverse"):
		exitOnError(reverseFile(*flagReverse, *flagReformat, args, validateOpts))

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

	case *flagReformat != "" && len(args) == 1:
		// The reformatted file carries every value in full, so don't let it pass as masked.
		if maskOptions() != (mask.Options{}) {
			fmt.Println("ERROR: -reformat cannot be combined with -mask flags")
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

// printVerbose prints when -v is set. With -reverse stdout is the new file, so it prints to stderr.
func printVerbose(format string, args ...any) {
	if !*flagVerbose {
		return
	}
	out := os.Stdout
	if isFlagSet("reverse") {
		out = os.Stderr
	}
	fmt.Fprintf(out, format, args...)
}

func exitOnError(err error) {
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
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
		bs, readErr := os.ReadFile(path)
		if readErr != nil {
			fmt.Printf("ERROR: reading validate opts failed: %v\n", readErr)
			os.Exit(1)
		}

		if err := json.Unmarshal(bs, &opts); err != nil {
			fmt.Printf("ERROR: unmarshal of validate opts failed: %v\n", err)
			os.Exit(1)
		}
		return &opts
	}
	return nil
}
