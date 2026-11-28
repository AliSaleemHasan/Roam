package main

import (
	"context"
	"io"
)

func runUp(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	return notImplemented("up", args, stdout, stderr)
}
