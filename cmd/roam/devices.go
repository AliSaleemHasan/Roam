package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/store"
)

func runDevices(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	dir, rest, code := parseConfigCommand("devices", args, stderr)
	if code >= 0 {
		return code
	}
	if len(rest) == 0 || isHelpFlag(rest[0]) {
		fmt.Fprintln(stdout, "Usage: roam devices [--config-dir dir] list")
		fmt.Fprintln(stdout, "       roam devices [--config-dir dir] revoke <id>")
		return 0
	}
	switch rest[0] {
	case "list":
		if len(rest) != 1 {
			fmt.Fprintf(stderr, "roam devices list: unexpected argument %q\n", rest[1])
			return 2
		}
		return listDevices(ctx, dir, stdout, stderr)
	case "revoke":
		if len(rest) != 2 || strings.TrimSpace(rest[1]) == "" {
			fmt.Fprintln(stderr, "roam devices revoke: device id required")
			return 2
		}
		return revokeDevice(ctx, dir, rest[1], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "roam devices: unknown command %q\n", rest[0])
		return 2
	}
}

func listDevices(ctx context.Context, configDir string, stdout, stderr io.Writer) int {
	st, _, err := openConfigStore(ctx, configDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam devices list: %v\n", err)
		return 1
	}
	defer st.Close()

	devices, err := st.ListDevices(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "roam devices list: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "ID\tNAME\tUSER\tSTATE")
	for _, device := range devices {
		state := "active"
		if device.RevokedAt != nil {
			state = "revoked"
		}
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", device.ID, device.Name, device.TailscaleUser, state)
	}
	return 0
}

func revokeDevice(ctx context.Context, configDir, id string, stdout, stderr io.Writer) int {
	st, _, err := openConfigStore(ctx, configDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam devices revoke: %v\n", err)
		return 1
	}
	defer st.Close()

	if err := st.RevokeDevice(ctx, id); err != nil {
		fmt.Fprintf(stderr, "roam devices revoke: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "revoked %s\n", id)
	return 0
}

func runStatus(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	dir, rest, code := parseConfigCommand("status", args, stderr)
	if code >= 0 {
		return code
	}
	if len(rest) > 0 {
		if isHelpFlag(rest[0]) {
			fmt.Fprintln(stdout, "Usage: roam status [--config-dir dir]")
			return 0
		}
		fmt.Fprintf(stderr, "roam status: unexpected argument %q\n", rest[0])
		return 2
	}

	cfgDir, err := resolveConfigDir(dir)
	if err != nil {
		fmt.Fprintf(stderr, "roam status: %v\n", err)
		return 1
	}
	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam status: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "config: %s\n", cfgDir)
	fmt.Fprintf(stdout, "providers: %d\n", len(bundle.Providers))
	fmt.Fprintf(stdout, "agents: %d\n", len(bundle.Agents))

	dbPath := databasePath(cfgDir)
	if _, statErr := os.Stat(dbPath); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			fmt.Fprintln(stdout, "database: absent")
			return 0
		}
		fmt.Fprintf(stderr, "roam status: %v\n", statErr)
		return 1
	}

	st, err := store.Open(ctx, dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "roam status: %v\n", err)
		return 1
	}
	defer st.Close()

	owner, err := st.GetOwner(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "roam status: %v\n", err)
		return 1
	}
	devices, err := st.ListDevices(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "roam status: %v\n", err)
		return 1
	}
	projectCount, err := countProjects(ctx, st)
	if err != nil {
		fmt.Fprintf(stderr, "roam status: %v\n", err)
		return 1
	}
	active := 0
	for _, device := range devices {
		if device.RevokedAt == nil {
			active++
		}
	}
	if strings.TrimSpace(owner) == "" {
		owner = "unset"
	}
	fmt.Fprintf(stdout, "database: %s\n", dbPath)
	fmt.Fprintf(stdout, "owner: %s\n", owner)
	fmt.Fprintf(stdout, "devices: %d active, %d revoked\n", active, len(devices)-active)
	fmt.Fprintf(stdout, "projects: %d\n", projectCount)
	return 0
}

func countProjects(ctx context.Context, st *store.SQLiteStore) (int, error) {
	total := 0
	cursor := ""
	for {
		projects, next, err := st.ListProjects(ctx, cursor, 500)
		if err != nil {
			return 0, err
		}
		total += len(projects)
		if next == "" {
			return total, nil
		}
		cursor = next
	}
}

func runProject(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	dir, rest, code := parseConfigCommand("project", args, stderr)
	if code >= 0 {
		return code
	}
	if len(rest) == 0 || isHelpFlag(rest[0]) {
		fmt.Fprintln(stdout, "Usage: roam project [--config-dir dir] move <id> <new-path>")
		return 0
	}
	if rest[0] != "move" || len(rest) != 3 {
		fmt.Fprintln(stderr, "Usage: roam project [--config-dir dir] move <id> <new-path>")
		return 2
	}

	cfgDir, err := resolveConfigDir(dir)
	if err != nil {
		fmt.Fprintf(stderr, "roam project move: %v\n", err)
		return 1
	}
	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		fmt.Fprintf(stderr, "roam project move: %v\n", err)
		return 1
	}
	resolved, err := config.ValidateWorkspacePath(bundle.Config.WorkspaceRoots, rest[2])
	if err != nil {
		fmt.Fprintf(stderr, "roam project move: %v\n", err)
		return 1
	}

	st, err := store.Open(ctx, databasePath(cfgDir))
	if err != nil {
		fmt.Fprintf(stderr, "roam project move: %v\n", err)
		return 1
	}
	defer st.Close()
	if err := st.UpdateProjectPath(ctx, rest[1], resolved); err != nil {
		fmt.Fprintf(stderr, "roam project move: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "moved %s to %s\n", rest[1], resolved)
	return 0
}

func parseConfigCommand(name string, args []string, stderr io.Writer) (string, []string, int) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	configDir := fs.String("config-dir", "", "configuration directory")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: roam %s [--config-dir dir] <command>\n", name)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", nil, 0
		}
		return "", nil, 2
	}
	return *configDir, fs.Args(), -1
}
