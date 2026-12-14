package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: apidocs bundle|bump [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "bundle":
		err = runBundleCommand(os.Args[2:])
	case "bump":
		err = runBumpCommand(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q, expected bundle or bump", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "apidocs:", err)
		os.Exit(1)
	}
}

func runBundleCommand(args []string) error {
	fs := flag.NewFlagSet("bundle", flag.ContinueOnError)
	o := bundleOptions{}
	fs.StringVar(&o.manifest, "manifest", "manifest.yaml", "block manifest")
	fs.StringVar(&o.prefixes, "prefixes", "prefixes.yaml", "error prefix registry")
	fs.StringVar(&o.root, "root", "..", "folder that holds the block sources named in the manifest")
	fs.StringVar(&o.out, "out", ".", "folder where openapi/ and errors/ are written")
	fs.BoolVar(&o.strict, "strict", false, "fail when the release tag of a block is missing instead of reading its working tree")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return runBundle(o)
}

func runBumpCommand(args []string) error {
	fs := flag.NewFlagSet("bump", flag.ContinueOnError)
	manifestPath := fs.String("manifest", "manifest.yaml", "block manifest")
	blockName := fs.String("block", "", "block to bump")
	version := fs.String("version", "", "released version, X.Y.Z")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return bumpVersion(*manifestPath, *blockName, *version)
}
