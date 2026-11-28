package main

import (
	"context"
	"io"
)

func runProvider(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	return notImplemented("provider", args, stdout, stderr)
}

func runAgent(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	return notImplemented("agent", args, stdout, stderr)
}
