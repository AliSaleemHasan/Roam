package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

func runPTY(cfg agentConfig, in io.Reader, out io.Writer) error {
	if _, err := io.WriteString(out, "fake-agent pty: preparing deterministic edit...\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(out, "Apply deterministic edit? Allow? [y/N] "); err != nil {
		return err
	}

	scanner := bufio.NewScanner(in)
	if !scanner.Scan() {
		return scanner.Err()
	}

	answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
	if answer != "y" && answer != "yes" {
		_, err := io.WriteString(out, "fake-agent pty: edit cancelled.\n")
		return err
	}

	if err := applyDeterministicEdits("", "pty"); err != nil {
		return err
	}

	switch cfg.failAfterEdit {
	case failTokenLimit:
		_, _ = io.WriteString(out, "TOKEN_LIMIT: context token limit exceeded\n")
		return &exitCodeError{code: 2, message: "TOKEN_LIMIT: context token limit exceeded"}
	case failCrash:
		return &exitCodeError{code: 137, message: "simulated crash after edit"}
	}

	_, err := fmt.Fprintln(out, "fake-agent pty: edit applied.")
	return err
}
