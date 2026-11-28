package main

import (
	"context"
	"io"
)

func runDevices(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	return notImplemented("devices", args, stdout, stderr)
}
