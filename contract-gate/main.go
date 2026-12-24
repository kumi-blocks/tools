// Command contract-gate refuses a breaking change of an OpenAPI contract that no commit gives a reason for. It runs
// from make pre-push of the services:
//
//	contract-gate api/openapi/kura.v1.yaml
//
// It compares the contract of the working tree with the one develop had where this branch left it. When the change
// breaks a client, every commit that breaks the contract must say why, in a trailer that stays in the history:
//
//	Api-Breaking: the balance goes away, because the statement already has it
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "contract-gate:", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("contract-gate", flag.ContinueOnError)
	flags.SetOutput(out)
	base := flags.String("base", "origin/develop", "ref that the change goes to")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: contract-gate [-base origin/develop] <contract.yaml>")
	}
	return gate{repo: ".", base: *base, contract: flags.Arg(0), out: out}.check(ctx)
}
