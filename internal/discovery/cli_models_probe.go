package discovery

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
)

const (
	maxCLIModelsProbeBytes = 1 << 20
	cliProbeGraceTimeout   = 100 * time.Millisecond
)

func probeAgentModels(ctx context.Context, timeout time.Duration, spec config.AgentSpec) []string {
	if strings.TrimSpace(spec.Command) == "" || ctx.Err() != nil {
		return nil
	}
	if spec.Protocol == config.ProtocolACP {
		if models := probeACPAgentModels(ctx, timeout, spec); len(models) > 0 {
			return models
		}
	}
	return probeCLIModels(ctx, timeout, spec)
}

func probeCLIModels(ctx context.Context, timeout time.Duration, spec config.AgentSpec) []string {
	if strings.TrimSpace(spec.Command) == "" || ctx.Err() != nil {
		return nil
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.Command(spec.Command, "models")
	cmd.Stdin = nil
	cmd.Stderr = io.Discard
	cmd.Env = append(os.Environ(), "NO_COLOR=1")

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		return nil
	}

	stopWatch := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-probeCtx.Done():
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		case <-stopWatch:
		}
	}()

	out, readErr := io.ReadAll(io.LimitReader(stdout, maxCLIModelsProbeBytes))
	_ = stdout.Close()

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var waitErr error
	select {
	case waitErr = <-waitCh:
	case <-time.After(cliProbeGraceTimeout):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		waitErr = <-waitCh
	}

	close(stopWatch)
	<-watchDone

	if probeCtx.Err() != nil || readErr != nil || waitErr != nil {
		return nil
	}
	return ParseCLIModelIDs(bytes.NewReader(out))
}

func ParseCLIModelIDs(r io.Reader) []string {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxCLIModelsProbeBytes)

	var models []string
	seen := make(map[string]struct{})

	for scanner.Scan() {
		candidate, ok := parseCLIModelLine(scanner.Text())
		if !ok {
			continue
		}
		if _, dup := seen[candidate]; dup {
			continue
		}
		seen[candidate] = struct{}{}
		models = append(models, candidate)
	}
	if len(models) == 0 {
		return nil
	}
	return models
}

func parseCLIModelLine(raw string) (string, bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasSuffix(line, ":") || strings.HasSuffix(line, "...") {
		return "", false
	}

	if tabIdx := strings.IndexByte(line, '\t'); tabIdx >= 0 {
		candidate := strings.TrimSpace(line[:tabIdx])
		if isValidCLIModelID(candidate) {
			return candidate, true
		}
		return "", false
	}

	for _, prefix := range []string{"* ", "- ", "• "} {
		if strings.HasPrefix(line, prefix) {
			rest := strings.TrimSpace(line[len(prefix):])
			fields := strings.Fields(rest)
			if len(fields) == 0 {
				return "", false
			}
			if len(fields) > 1 && (!strings.HasPrefix(fields[1], "(") || !strings.HasSuffix(rest, ")")) {
				return "", false
			}
			if isValidCLIModelID(fields[0]) {
				return fields[0], true
			}
			return "", false
		}
	}

	fields := strings.Fields(line)
	if len(fields) != 1 {
		return "", false
	}
	if isValidCLIModelID(fields[0]) {
		return fields[0], true
	}
	return "", false
}

func isValidCLIModelID(s string) bool {
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "*") || strings.HasPrefix(s, "-") {
		return false
	}
	if strings.HasSuffix(s, ":") || strings.HasSuffix(s, ".") || strings.HasSuffix(s, ",") || strings.HasSuffix(s, ";") || strings.HasSuffix(s, "?") || strings.HasSuffix(s, "!") {
		return false
	}
	hasAlphaNum := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9'):
			hasAlphaNum = true
		case c == '-' || c == '_' || c == '.' || c == '/' || c == ':' || c == '@' || c == '+':
		default:
			return false
		}
	}
	return hasAlphaNum
}
