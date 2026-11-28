package release

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestCIWorkflowRunsVetRaceVitestTypecheckAndSiteBuild(t *testing.T) {
	doc, raw, ok := readYAML(t, ".github/workflows/ci.yml")
	if !ok {
		return
	}
	on := triggerNode(doc)
	if !hasEvent(on, "push") || !hasEvent(on, "pull_request") {
		t.Errorf(".github/workflows/ci.yml must run on push and pull_request")
	}
	steps := workflowSteps(doc)
	if !stepAtRootMatches(steps, reGoVet) {
		t.Errorf("ci steps must include go vet")
	}
	if !stepAtRootMatches(steps, reGoTestRace) {
		t.Errorf("ci steps must include go test -race")
	}
	if !scopedLine(steps, "web", runsVitest) {
		t.Errorf("ci steps must include the web Vitest")
	}
	if !scopedLine(steps, "web", runsTypecheck) {
		t.Errorf("ci steps must include the web typecheck (tsc --noEmit or the typecheck script)")
	}
	if !scopedLine(steps, "site", runsBuild) {
		t.Errorf("ci steps must include the site/ build")
	}
	assertNoHardcodedSecrets(t, ".github/workflows/ci.yml", raw, doc)
}

func TestReleasePipelineBuildsCGOFreeBinariesWithEmbedwebAndSHA256(t *testing.T) {
	gore, goreRaw, goreOK := readYAML(t, ".goreleaser.yaml")
	release, releaseRaw, releaseOK := readYAML(t, ".github/workflows/release.yml")
	if !goreOK || !releaseOK {
		return
	}
	docs := []any{gore, release}
	if !hasCGODisabled(docs) {
		t.Errorf("release must build with CGO_ENABLED=0")
	}
	found := map[string]bool{}
	for _, doc := range docs {
		collectPlatforms(doc, found)
	}
	var missing []string
	for _, pair := range requiredPlatforms {
		if !found[pair] {
			missing = append(missing, pair)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Errorf("release must build %s", strings.Join(missing, ", "))
	}
	if !hasEmbedwebTag(docs) {
		t.Errorf("release must embed the PWA with the embedweb tag")
	}
	if !publishesSHA256(docs) {
		t.Errorf("release must publish a SHA-256 checksum")
	}
	if !releaseInvokesBuild(release) {
		t.Errorf("release workflow must run goreleaser or go build")
	}
	assertNoHardcodedSecrets(t, ".goreleaser.yaml", goreRaw, gore)
	assertNoHardcodedSecrets(t, ".github/workflows/release.yml", releaseRaw, release)
}

func TestSiteDeployWorkflowPublishesStaticSite(t *testing.T) {
	dir := filepath.Join(moduleRoot(), ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			t.Fatalf("site deploy workflow is missing (.github/workflows does not exist)")
		}
		t.Fatalf("read .github/workflows: %v", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("site deploy workflow is missing (.github/workflows has no workflow files)")
	}
	for _, name := range names {
		rel := ".github/workflows/" + name
		doc, raw, ok := readYAML(t, rel)
		if !ok {
			continue
		}
		on := triggerNode(doc)
		if !hasReleaseTagTrigger(on) || !hasMainSiteTrigger(on) || !deploysStaticSite(doc) {
			continue
		}
		assertNoHardcodedSecrets(t, rel, raw, doc)
		return
	}
	t.Fatal("site deploy workflow is missing (no workflow triggers on release tags and on main changes under site/ and deploys the static site/ directory)")
}

func readYAML(t *testing.T, rel string) (map[string]any, []byte, bool) {
	t.Helper()
	path := filepath.Join(moduleRoot(), filepath.FromSlash(rel))
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is missing", rel)
		} else {
			t.Errorf("read %s: %v", rel, err)
		}
		return nil, nil, false
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Errorf("%s is not valid YAML: %v", rel, err)
		return nil, nil, false
	}
	if len(doc) == 0 {
		t.Errorf("%s is not a YAML mapping", rel)
		return nil, nil, false
	}
	return doc, raw, true
}

func triggerNode(doc map[string]any) any {
	if v, ok := doc["on"]; ok {
		return v
	}
	// yaml.v1 boolean "on" would surface as the string key "true".
	if v, ok := doc["true"]; ok {
		return v
	}
	return nil
}

func hasEvent(on any, event string) bool {
	switch v := on.(type) {
	case string:
		return v == event
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == event {
				return true
			}
		}
	case map[string]any:
		_, ok := v[event]
		return ok
	}
	return false
}

type step struct {
	run     string
	workdir string
	uses    string
	with    map[string]any
}

func workflowSteps(doc map[string]any) []step {
	var steps []step
	var walk func(any)
	walk = func(n any) {
		switch v := n.(type) {
		case map[string]any:
			if raw, ok := v["steps"]; ok {
				if seq, ok := raw.([]any); ok {
					for _, item := range seq {
						sm, ok := item.(map[string]any)
						if !ok {
							continue
						}
						st := step{with: map[string]any{}}
						if s, ok := sm["run"].(string); ok {
							st.run = s
						}
						if s, ok := sm["working-directory"].(string); ok {
							st.workdir = s
						}
						if s, ok := sm["uses"].(string); ok {
							st.uses = s
						}
						if w, ok := sm["with"].(map[string]any); ok {
							st.with = w
						}
						steps = append(steps, st)
					}
				}
			}
			for _, child := range v {
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(doc)
	return steps
}

func stepAtRootMatches(steps []step, re *regexp.Regexp) bool {
	for _, st := range steps {
		if !atRoot(st.workdir) {
			continue
		}
		if re.MatchString(normalizeRun(st.run)) {
			return true
		}
	}
	return false
}

func atRoot(workdir string) bool {
	wd := strings.Trim(strings.TrimPrefix(strings.TrimSpace(workdir), "./"), "/")
	return wd == "" || wd == "."
}

func scopedLine(steps []step, dir string, match func(string) bool) bool {
	for _, st := range steps {
		if !scopedTo(st, dir) {
			continue
		}
		for _, line := range commandLines(st.run) {
			if match(line) {
				return true
			}
		}
	}
	return false
}

func scopedTo(st step, dir string) bool {
	wd := strings.Trim(strings.TrimPrefix(strings.TrimSpace(st.workdir), "./"), "/")
	if wd == dir || strings.HasPrefix(wd, dir+"/") {
		return true
	}
	run := st.run
	needles := []string{
		"cd " + dir + " ",
		"cd " + dir + "\n",
		"cd " + dir + ";",
		"cd " + dir + "&&",
		"cd " + dir + "/",
		"cd ./" + dir + " ",
		"cd ./" + dir + "\n",
		"cd ./" + dir + ";",
		"cd ./" + dir + "&&",
		"cd ./" + dir + "/",
		"--prefix " + dir,
		"--prefix ./" + dir,
		"--prefix=" + dir,
		"--prefix=./" + dir,
		"--dir " + dir,
		"--dir ./" + dir,
		"--cwd " + dir,
		"--cwd ./" + dir,
	}
	trimmed := strings.TrimSpace(run)
	if strings.HasSuffix(trimmed, "cd "+dir) || strings.HasSuffix(trimmed, "cd ./"+dir) {
		return true
	}
	for _, needle := range needles {
		if strings.Contains(run, needle) {
			return true
		}
	}
	return false
}

func commandLines(run string) []string {
	run = normalizeRun(run)
	run = strings.ReplaceAll(run, "&&", "\n")
	run = strings.ReplaceAll(run, "||", "\n")
	run = strings.ReplaceAll(run, ";", "\n")
	return strings.Split(run, "\n")
}

func normalizeRun(run string) string {
	run = strings.ReplaceAll(run, "\\\r\n", " ")
	return strings.ReplaceAll(run, "\\\n", " ")
}

func runsVitest(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return false
	}
	if reVitest.MatchString(line) {
		return true
	}
	return rePM.MatchString(line) && rePMTest.MatchString(line)
}

func runsTypecheck(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return false
	}
	if reTSC.MatchString(line) && strings.Contains(line, "--noEmit") {
		return true
	}
	return rePM.MatchString(line) && reTypecheck.MatchString(line)
}

func runsBuild(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return false
	}
	if reVite.MatchString(line) && reBuildWord.MatchString(line) {
		return true
	}
	return rePM.MatchString(line) && reBuildWord.MatchString(line)
}

var requiredPlatforms = []string{
	"linux/amd64",
	"linux/arm64",
	"darwin/amd64",
	"darwin/arm64",
	"windows/amd64",
}

func hasCGODisabled(nodes []any) bool {
	var found bool
	var walk func(any)
	walk = func(n any) {
		if found {
			return
		}
		switch v := n.(type) {
		case map[string]any:
			for k, child := range v {
				if strings.EqualFold(k, "CGO_ENABLED") && isZero(child) {
					found = true
					return
				}
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		case string:
			if reCGO.MatchString(v) {
				found = true
			}
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return found
}

func isZero(v any) bool {
	switch n := v.(type) {
	case string:
		return strings.Trim(n, `"'`) == "0"
	case int:
		return n == 0
	case int64:
		return n == 0
	case uint64:
		return n == 0
	case float64:
		return n == 0
	default:
		return false
	}
}

func collectPlatforms(n any, into map[string]bool) {
	switch v := n.(type) {
	case map[string]any:
		if gos, arches, ok := goosGoarch(v); ok {
			ignored := ignoreSet(v["ignore"])
			for _, osName := range gos {
				for _, arch := range arches {
					pair := osName + "/" + arch
					if !ignored[pair] {
						into[pair] = true
					}
				}
			}
		}
		for _, target := range flattenStrings(v["targets"]) {
			if pair, ok := normalizePair(target); ok {
				into[pair] = true
			}
		}
		for key, child := range v {
			if key == "ignore" {
				continue
			}
			collectPlatforms(child, into)
		}
	case []any:
		for _, child := range v {
			collectPlatforms(child, into)
		}
	case string:
		for _, pair := range pairsInText(v) {
			into[pair] = true
		}
	}
}

func goosGoarch(m map[string]any) ([]string, []string, bool) {
	gos := flattenStrings(m["goos"])
	arches := flattenStrings(m["goarch"])
	if len(gos) == 0 || len(arches) == 0 {
		return nil, nil, false
	}
	return gos, arches, true
}

func ignoreSet(v any) map[string]bool {
	out := map[string]bool{}
	seq, ok := v.([]any)
	if !ok {
		return out
	}
	for _, item := range seq {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		gos := flattenStrings(m["goos"])
		arches := flattenStrings(m["goarch"])
		if len(gos) == 1 && len(arches) == 1 {
			out[gos[0]+"/"+arches[0]] = true
		}
	}
	return out
}

func normalizePair(s string) (string, bool) {
	m := rePairExact.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", false
	}
	return m[1] + "/" + m[2], true
}

func pairsInText(s string) []string {
	var out []string
	for _, m := range rePair.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1]+"/"+m[2])
	}
	gos := reGOOS.FindAllStringSubmatch(s, -1)
	arches := reGOARCH.FindAllStringSubmatch(s, -1)
	if len(gos) > 0 && len(gos) == len(arches) {
		for i := range gos {
			out = append(out, gos[i][1]+"/"+arches[i][1])
		}
	}
	return out
}

func hasEmbedwebTag(nodes []any) bool {
	var found bool
	var walk func(any)
	walk = func(n any) {
		if found {
			return
		}
		switch v := n.(type) {
		case map[string]any:
			for _, tag := range flattenStrings(v["tags"]) {
				if tag == "embedweb" {
					found = true
					return
				}
			}
			for _, child := range v {
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		case string:
			if v == "embedweb" || reTags.MatchString(v) {
				found = true
			}
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return found
}

func publishesSHA256(nodes []any) bool {
	var b strings.Builder
	alg := ""
	algSet := false
	var walk func(any)
	walk = func(n any) {
		switch v := n.(type) {
		case map[string]any:
			if checksum, ok := v["checksum"].(map[string]any); ok {
				if raw, ok := checksum["algorithm"].(string); ok {
					alg = raw
					algSet = true
				}
			}
			for k, child := range v {
				b.WriteString(k)
				b.WriteByte('\n')
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		case string:
			b.WriteString(v)
			b.WriteByte('\n')
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	if algSet && !isSHA256(alg) {
		return false
	}
	text := strings.ToLower(b.String())
	return strings.Contains(text, "checksum") &&
		(strings.Contains(text, "sha256") || strings.Contains(text, "sha-256"))
}

func isSHA256(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "sha256", "sha-256":
		return true
	default:
		return false
	}
}

func releaseInvokesBuild(doc map[string]any) bool {
	for _, st := range workflowSteps(doc) {
		blob := st.uses + "\n" + st.run
		if strings.Contains(strings.ToLower(blob), "goreleaser") {
			return true
		}
		if reGoBuild.MatchString(st.run) {
			return true
		}
	}
	return false
}

func hasReleaseTagTrigger(on any) bool {
	m, ok := on.(map[string]any)
	if !ok {
		return false
	}
	if _, ok := m["release"]; ok {
		return true
	}
	push, ok := m["push"].(map[string]any)
	if !ok {
		return false
	}
	return len(flattenStrings(push["tags"])) > 0
}

func hasMainSiteTrigger(on any) bool {
	m, ok := on.(map[string]any)
	if !ok {
		return false
	}
	push, ok := m["push"].(map[string]any)
	if !ok {
		return false
	}
	if !listHas(push["branches"], "main") {
		return false
	}
	for _, path := range flattenStrings(push["paths"]) {
		if isSiteChangePath(path) {
			return true
		}
	}
	return false
}

func listHas(v any, want string) bool {
	if s, ok := v.(string); ok {
		return s == want
	}
	for _, s := range flattenStrings(v) {
		if s == want {
			return true
		}
	}
	return false
}

func isSiteChangePath(s string) bool {
	s = strings.TrimSpace(strings.Trim(s, `"'`))
	s = strings.TrimPrefix(s, "./")
	return s == "site" || strings.HasPrefix(s, "site/") || strings.Contains(s, "site/**")
}

func deploysStaticSite(doc map[string]any) bool {
	deploy := false
	sitePath := false
	for _, st := range workflowSteps(doc) {
		blob := st.uses + "\n" + st.run + "\n" + st.workdir
		for _, v := range st.with {
			blob += "\n" + scalarString(v)
		}
		lower := strings.ToLower(blob)
		if strings.Contains(lower, "actions/deploy-pages") ||
			strings.Contains(lower, "peaceiris/actions-gh-pages") ||
			strings.Contains(lower, "jamesives/github-pages-deploy-action") ||
			strings.Contains(lower, "cloudflare/pages-action") ||
			strings.Contains(lower, "pages deploy") ||
			strings.Contains(lower, "pages-deploy") {
			deploy = true
		}
		if reSitePath.MatchString(blob) {
			sitePath = true
		}
	}
	return deploy && sitePath
}

func scalarString(v any) string {
	s, ok := v.(string)
	if ok {
		return s
	}
	return ""
}

func flattenStrings(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, item := range t {
			out = append(out, flattenStrings(item)...)
		}
		return out
	default:
		return nil
	}
}

func assertNoHardcodedSecrets(t *testing.T, rel string, raw []byte, doc any) {
	t.Helper()
	text := string(raw)
	for _, re := range secretPatterns {
		if m := re.FindString(text); m != "" {
			t.Errorf("%s contains a hardcoded secret %q", rel, m)
		}
	}
	stripped := reGHExpr.ReplaceAllString(text, "")
	if m := reInlineSecret.FindString(stripped); m != "" {
		t.Errorf("%s contains a hardcoded secret %q", rel, m)
	}
	var walk func(any)
	walk = func(n any) {
		switch v := n.(type) {
		case map[string]any:
			for k, child := range v {
				if isSensitiveKey(k) {
					if s, ok := child.(string); ok && hardcodedSecretValue(s) {
						t.Errorf("%s contains a hardcoded secret in %s", rel, k)
					}
				}
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(doc)
}

func isSensitiveKey(k string) bool {
	switch strings.ToLower(strings.ReplaceAll(k, "-", "_")) {
	case "password", "passwd", "secret", "token", "api_key", "apikey",
		"private_key", "access_key", "client_secret", "auth_token":
		return true
	default:
		return false
	}
}

func hardcodedSecretValue(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, "${{") || strings.HasPrefix(s, "$") {
		return false
	}
	return true
}

func moduleRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("module root")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

var (
	reGoVet        = regexp.MustCompile(`\bgo\s+vet\b`)
	reGoTestRace   = regexp.MustCompile(`\bgo\s+test\b[\s\S]*-race\b|-race\b[\s\S]*\bgo\s+test\b`)
	reGoBuild      = regexp.MustCompile(`\bgo\s+build\b`)
	reVitest       = regexp.MustCompile(`\bvitest\b`)
	rePM           = regexp.MustCompile(`\b(?:npm|pnpm|yarn)\b`)
	rePMTest       = regexp.MustCompile(`(?:^|\s)(?:run\s+)?test(?:\s|$)`)
	reTSC          = regexp.MustCompile(`\btsc\b`)
	reTypecheck    = regexp.MustCompile(`\btypecheck\b`)
	reVite         = regexp.MustCompile(`\bvite\b`)
	reBuildWord    = regexp.MustCompile(`(?:^|\s)(?:run\s+)?build(?:\s|$)`)
	reCGO          = regexp.MustCompile(`\bCGO_ENABLED=["']?0["']?\b`)
	reTags         = regexp.MustCompile(`-tags(?:=|\s+)\S*embedweb\b`)
	rePair         = regexp.MustCompile(`\b(linux|darwin|windows)[_/](amd64|arm64)\b`)
	rePairExact    = regexp.MustCompile(`^(linux|darwin|windows)[_/](amd64|arm64)$`)
	reGOOS         = regexp.MustCompile(`\bGOOS=(linux|darwin|windows)\b`)
	reGOARCH       = regexp.MustCompile(`\bGOARCH=(amd64|arm64)\b`)
	reSitePath     = regexp.MustCompile(`(?:^|[^\w.])(?:\./)?site(?:/dist)?(?:/[^\s'"]*|[^\w./]|$)`)
	reGHExpr       = regexp.MustCompile(`\$\{\{[^}]*\}\}`)
	rePrivateKey   = regexp.MustCompile(`-----BEGIN (?:RSA |OPENSSH |EC |DSA |PGP )?PRIVATE KEY-----`)
	reGitHubToken  = regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b`)
	reGitHubPAT    = regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`)
	reGitLab       = regexp.MustCompile(`\bglpat-[A-Za-z0-9\-_]{20,}\b`)
	reOpenAI       = regexp.MustCompile(`\bsk-(?:proj-|ant-|live-|test-)?[A-Za-z0-9]{20,}\b`)
	reAWS          = regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)
	reSlack        = regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`)
	reInlineSecret = regexp.MustCompile(`(?i)\b(?:password|passwd|api[_-]?key|private[_-]?key|client[_-]?secret)\b\s*[:=]\s*['"]?[A-Za-z0-9/+_.=-]{8,}`)
)

var secretPatterns = []*regexp.Regexp{
	rePrivateKey,
	reGitHubToken,
	reGitHubPAT,
	reGitLab,
	reOpenAI,
	reAWS,
	reSlack,
}
