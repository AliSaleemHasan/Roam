package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AliSaleemHasan/roam/internal/config"
	"gopkg.in/yaml.v3"
)

func runProvider(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	dir, rest, code := parseConfigCommand("provider", args, stderr)
	if code >= 0 {
		return code
	}
	if len(rest) == 0 || isHelpFlag(rest[0]) {
		fmt.Fprintln(stdout, "Usage: roam provider [--config-dir dir] add --id ID --base-url URL [--api-key-env ENV]")
		return 0
	}
	if rest[0] != "add" {
		fmt.Fprintf(stderr, "roam provider: unknown command %q\n", rest[0])
		return 2
	}
	return addProvider(ctx, dir, rest[1:], stdout, stderr)
}

func runAgent(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	dir, rest, code := parseConfigCommand("agent", args, stderr)
	if code >= 0 {
		return code
	}
	if len(rest) == 0 || isHelpFlag(rest[0]) {
		fmt.Fprintln(stdout, "Usage: roam agent [--config-dir dir] add --id ID --protocol pty|acp --command PATH --probe-url URL")
		return 0
	}
	if rest[0] != "add" {
		fmt.Fprintf(stderr, "roam agent: unknown command %q\n", rest[0])
		return 2
	}
	return addAgent(ctx, dir, rest[1:], stdout, stderr)
}

func addProvider(ctx context.Context, configDir string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("provider add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	id := fs.String("id", "", "provider id")
	baseURL := fs.String("base-url", "", "OpenAI-compatible base URL")
	apiKeyEnv := fs.String("api-key-env", "", "environment variable holding the API key")
	keychainKey := fs.String("keychain-key", "", "keychain entry name")
	supportsAudio := fs.Bool("supports-audio", false, "provider accepts audio input")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: roam provider add --id ID --base-url URL [--api-key-env ENV] [--keychain-key NAME] [--supports-audio]")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(stderr, "roam provider add: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	spec := config.ProviderSpec{
		ID:            strings.TrimSpace(*id),
		BaseURL:       strings.TrimRight(strings.TrimSpace(*baseURL), "/"),
		APIKeyEnv:     strings.TrimSpace(*apiKeyEnv),
		KeychainKey:   strings.TrimSpace(*keychainKey),
		SupportsAudio: *supportsAudio,
	}
	if spec.ID == "" || spec.BaseURL == "" {
		fmt.Fprintln(stderr, "roam provider add: --id and --base-url are required")
		return 2
	}

	models, err := probeProviderModels(ctx, spec.BaseURL, spec.APIKeyEnv)
	if err != nil {
		fmt.Fprintf(stderr, "roam provider add: %v\n", err)
		return 1
	}
	spec.Models = models

	cfgDir, err := resolveConfigDir(configDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam provider add: %v\n", err)
		return 1
	}
	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam provider add: %v\n", err)
		return 1
	}
	providers := upsertProvider(bundle.Providers, spec)
	if err := writeValidatedYAML(cfgDir, "providers.yaml", providersDocument{Providers: providers}); err != nil {
		fmt.Fprintf(stderr, "roam provider add: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "added provider %s\n", spec.ID)
	return 0
}

func addAgent(ctx context.Context, configDir string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("agent add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	id := fs.String("id", "", "agent id")
	protocol := fs.String("protocol", "", "agent protocol (acp or pty)")
	command := fs.String("command", "", "agent executable")
	probeURL := fs.String("probe-url", "", "connectivity check URL")
	promptRegex := fs.String("prompt-regex", "", "PTY prompt regular expression")
	var agentArgs []string
	var envAllow []string
	fs.Func("arg", "repeatable argument passed to the agent", func(value string) error {
		agentArgs = append(agentArgs, value)
		return nil
	})
	fs.Func("env", "repeatable environment variable name to forward", func(value string) error {
		envAllow = append(envAllow, value)
		return nil
	})
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: roam agent add --id ID --protocol pty|acp --command PATH --probe-url URL")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(stderr, "roam agent add: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	spec := config.AgentSpec{
		ID:           strings.TrimSpace(*id),
		Protocol:     config.Protocol(strings.TrimSpace(*protocol)),
		Command:      strings.TrimSpace(*command),
		Args:         agentArgs,
		EnvAllowlist: envAllow,
		PromptRegex:  *promptRegex,
	}
	if spec.ID == "" || strings.TrimSpace(*probeURL) == "" || !spec.Protocol.Valid() || spec.Command == "" {
		fmt.Fprintln(stderr, "roam agent add: --id, --protocol, --command, and --probe-url are required")
		return 2
	}
	if err := probeEndpoint(ctx, strings.TrimSpace(*probeURL)); err != nil {
		fmt.Fprintf(stderr, "roam agent add: %v\n", err)
		return 1
	}

	cfgDir, err := resolveConfigDir(configDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam agent add: %v\n", err)
		return 1
	}
	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam agent add: %v\n", err)
		return 1
	}
	agents := upsertAgent(bundle.Agents, spec)
	if err := writeValidatedYAML(cfgDir, "agents.yaml", agentsDocument{Agents: agents}); err != nil {
		fmt.Fprintf(stderr, "roam agent add: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "added agent %s\n", spec.ID)
	return 0
}

type providersDocument struct {
	Providers []config.ProviderSpec `yaml:"providers"`
}

type agentsDocument struct {
	Agents []config.AgentSpec `yaml:"agents"`
}

func probeProviderModels(ctx context.Context, baseURL, apiKeyEnv string) ([]string, error) {
	endpoint := strings.TrimRight(baseURL, "/") + "/models"
	if err := validateProbeURL(endpoint); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if envName := strings.TrimSpace(apiKeyEnv); envName != "" {
		if key, ok := os.LookupEnv(envName); ok && key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}
	resp, err := doProbe(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil, fmt.Errorf("connectivity check %s returned %s", endpoint, resp.Status)
	}

	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("connectivity check %s: %w", endpoint, err)
	}
	models := make([]string, 0, len(payload.Data))
	seen := make(map[string]struct{}, len(payload.Data))
	for _, entry := range payload.Data {
		id := strings.TrimSpace(entry.ID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("connectivity check %s returned no models", endpoint)
	}
	return models, nil
}

func probeEndpoint(ctx context.Context, rawURL string) error {
	if err := validateProbeURL(rawURL); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := doProbe(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("connectivity check %s returned %s", rawURL, resp.Status)
	}
	return nil
}

func validateProbeURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.User != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("connectivity check URL must be http or https without userinfo")
	}
	return nil
}

func doProbe(req *http.Request) (*http.Response, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connectivity check %s: %w", req.URL.Redacted(), err)
	}
	return resp, nil
}

func upsertProvider(list []config.ProviderSpec, spec config.ProviderSpec) []config.ProviderSpec {
	for i := range list {
		if list[i].ID == spec.ID {
			list[i] = spec
			return list
		}
	}
	return append(list, spec)
}

func upsertAgent(list []config.AgentSpec, spec config.AgentSpec) []config.AgentSpec {
	for i := range list {
		if list[i].ID == spec.ID {
			list[i] = spec
			return list
		}
	}
	return append(list, spec)
}

func writeValidatedYAML(configDir, filename string, document any) error {
	data, err := yaml.Marshal(document)
	if err != nil {
		return err
	}
	if err := validateYAMLBytes(configDir, filename, data); err != nil {
		return err
	}
	return writeYAMLBytes(filepath.Join(configDir, filename), data)
}

func validateYAMLBytes(configDir, filename string, data []byte) error {
	dir, err := os.MkdirTemp(configDir, ".check-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, filename), data, 0o600); err != nil {
		return err
	}
	_, err = config.LoadDir(dir)
	return err
}

func writeYAMLBytes(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".roam-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}
