package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
)

var (
	ErrSecretNotFound = errors.New("secret not found")

	envVarNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	inlineSecretPrefixes = []string{
		"sk-",
		"pk-",
		"rk-",
		"ghp_",
		"gho_",
		"ghu_",
		"ghs_",
		"ghr_",
		"github_pat_",
		"glpat-",
		"xoxb-",
		"xoxp-",
		"xoxa-",
		"xoxr-",
		"aiza",
		"akia",
		"asia",
		"bearer ",
		"-----begin ",
	}
)

type Keychain interface {
	Get(key string) (string, error)
}

type SecretVault struct {
	keychain Keychain
	mu       sync.RWMutex
	active   map[string]struct{}
}

func NewSecretVault(keychain Keychain) *SecretVault {
	return &SecretVault{
		keychain: keychain,
		active:   make(map[string]struct{}),
	}
}

func (v *SecretVault) ResolveProviderKey(spec ProviderSpec) (string, error) {
	if v.keychain != nil {
		if kcKey := strings.TrimSpace(spec.KeychainKey); kcKey != "" {
			val, err := v.keychain.Get(kcKey)
			if err == nil && val != "" {
				v.recordActive(val)
				return val, nil
			}
			if err != nil && !errors.Is(err, ErrSecretNotFound) {
				return "", fmt.Errorf("keychain lookup for provider %q: %w", spec.ID, err)
			}
		}
	}

	if envName := strings.TrimSpace(spec.APIKeyEnv); envName != "" {
		if val, ok := os.LookupEnv(envName); ok && val != "" {
			v.recordActive(val)
			return val, nil
		}
	}

	return "", fmt.Errorf("provider %q: %w", spec.ID, ErrSecretNotFound)
}

func (v *SecretVault) ActiveSecrets() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()

	secrets := make([]string, 0, len(v.active))
	for s := range v.active {
		secrets = append(secrets, s)
	}
	return secrets
}

func (v *SecretVault) recordActive(secret string) {
	v.mu.Lock()
	v.active[secret] = struct{}{}
	v.mu.Unlock()
}

// ValidateEnvVarName reports whether name is a valid environment variable
// identifier and does not resemble an inline secret.
func ValidateEnvVarName(name string) bool {
	return isValidEnvVarName(name) && !looksLikeInlineSecret(name)
}

func isValidEnvVarName(name string) bool {
	return envVarNamePattern.MatchString(name)
}

func looksLikeInlineSecret(val string) bool {
	lower := strings.ToLower(strings.TrimSpace(val))
	for _, prefix := range inlineSecretPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
