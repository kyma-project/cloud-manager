package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/edge"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2

	usage = `usage: featurectl <command> [flags]

commands:
  matrix    print the configured feature matrix as JSON

run "featurectl matrix -h" for the flags`

	matrixUsage = `usage: featurectl matrix (--config-dir <dir> | --values-file <path>)

flags:
`
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		say(stderr, "%s\n", usage)
		return exitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		say(stdout, "%s\n", usage)
		return exitOK
	case "matrix":
		return runMatrix(args[1:], stdout, stderr)
	}
	say(stderr, "featurectl: unknown command %q\n\n%s\n", args[0], usage)
	return exitUsage
}

func runMatrix(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("featurectl matrix", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	printUsage := func(w io.Writer) {
		say(w, "%s", matrixUsage)
		fs.SetOutput(w)
		fs.PrintDefaults()
	}
	configDir := fs.String("config-dir", "", "directory holding the features_*.yaml files")
	valuesFile := fs.String("values-file", "", "helm values file whose manager.configFiles holds the features_* files")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(stdout)
			return exitOK
		}
		say(stderr, "featurectl matrix: %v\n", err)
		printUsage(stderr)
		return exitUsage
	}
	if fs.NArg() > 0 {
		say(stderr, "featurectl matrix: unexpected argument %q\n", fs.Arg(0))
		printUsage(stderr)
		return exitUsage
	}
	if (*configDir == "") == (*valuesFile == "") {
		say(stderr, "featurectl matrix: exactly one of --config-dir and --values-file is required\n")
		printUsage(stderr)
		return exitUsage
	}

	in, err := resolveInput(*configDir, *valuesFile)
	if err != nil {
		say(stderr, "featurectl matrix: %v\n", err)
		return exitError
	}
	report, err := feature.BuildMatrixReport(in)
	if err != nil {
		say(stderr, "featurectl matrix: %v\n", err)
		return exitError
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		say(stderr, "featurectl matrix: %v\n", err)
		return exitError
	}
	return exitOK
}

func say(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

func resolveInput(configDir, valuesFile string) (feature.ReportInput, error) {
	if valuesFile != "" {
		return valuesInput(valuesFile)
	}
	return dirInput(configDir)
}

func dirInput(dir string) (feature.ReportInput, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return feature.ReportInput{}, fmt.Errorf("reading config dir: %w", err)
	}
	if !info.IsDir() {
		return feature.ReportInput{}, fmt.Errorf("%s is not a directory", dir)
	}
	if _, err := os.ReadDir(dir); err != nil {
		return feature.ReportInput{}, fmt.Errorf("reading config dir: %w", err)
	}
	return feature.ReportInput{Dir: dir, EdgeEnabled: edge.FeaturesEnabled()}, nil
}
