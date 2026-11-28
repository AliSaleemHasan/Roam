package main

import (
	"context"
	"fmt"
	"io"
)

var version = "0.1.0-dev"

type command struct {
	name    string
	summary string
	run     func(ctx context.Context, args []string, stdout, stderr io.Writer) int
}

func commands() []command {
	return []command{
		{
			name:    "up",
			summary: "Start the local Roam daemon",
			run:     runUp,
		},
		{
			name:    "devices",
			summary: "List or revoke paired devices",
			run:     runDevices,
		},
		{
			name:    "provider",
			summary: "Manage LLM providers",
			run:     runProvider,
		},
		{
			name:    "agent",
			summary: "Manage local coding agents",
			run:     runAgent,
		},
		{
			name:    "status",
			summary: "Show daemon and session status",
			run:     stubCommand("status"),
		},
		{
			name:    "version",
			summary: "Print the Roam version",
			run: func(_ context.Context, _ []string, stdout, _ io.Writer) int {
				fmt.Fprintf(stdout, "roam %s\n", version)
				return 0
			},
		},
	}
}

func stubCommand(name string) func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return func(_ context.Context, args []string, stdout, stderr io.Writer) int {
		return notImplemented(name, args, stdout, stderr)
	}
}

func notImplemented(name string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelpFlag(args[0]) {
		fmt.Fprintf(stdout, "Usage: roam %s [flags]\n", name)
		return 0
	}
	fmt.Fprintf(stderr, "roam %s: not implemented yet\n", name)
	return 1
}

func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "help"
}

func printUsage(w io.Writer, cmds []command) {
	fmt.Fprintln(w, "Usage: roam <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	for _, c := range cmds {
		fmt.Fprintf(w, "  %-10s %s\n", c.name, c.summary)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	cmds := commands()
	if len(args) == 0 || isHelpFlag(args[0]) {
		printUsage(stdout, cmds)
		return 0
	}

	name := args[0]
	for _, c := range cmds {
		if c.name == name {
			return c.run(ctx, args[1:], stdout, stderr)
		}
	}

	fmt.Fprintf(stderr, "roam: unknown subcommand %q\nRun 'roam --help' for usage.\n", name)
	return 2
}
