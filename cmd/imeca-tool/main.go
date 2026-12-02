// Package main provides the entry point for the IMECA CLI application.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"imeca/pkg/cli"
	"imeca/pkg/controller"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (err error) {
	if errVT := enableVirtualTerminal(os.Stdout, os.Stderr); errVT != nil {
		fmt.Fprintln(os.Stderr, errVT)
	}

	ctrl, err := controller.NewController()
	if err != nil {
		return err
	}
	defer func() {
		if errClose := ctrl.Close(); errClose != nil {
			err = errors.Join(err, errClose)
		}
	}()

	cliApp, errCLI := cli.NewCLI(ctrl, version)
	if errCLI != nil {
		return errCLI
	}

	return cliApp.Run(context.Background())
}
