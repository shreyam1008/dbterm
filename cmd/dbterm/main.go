package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/rivo/uniseg"
	backupcore "github.com/shreyam1008/dbterm/internal/backup"
	"github.com/shreyam1008/dbterm/internal/ui"
)

func main() {
	backupcore.SetDBTermVersion(buildVersion())
	if sudoUser := interactiveSudoInvoker(); sudoUser != "" && shouldUseInvokerProfile(os.Args[1:]) {
		if count, source := legacySudoConnectionCount(sudoUser); count > 0 {
			fmt.Fprintf(os.Stderr, "\n  Found %d connection(s) in the older root-only profile at %s.\n", count, source)
			fmt.Fprintln(os.Stderr, "  To merge them safely, run: sudo dbterm connections recover-sudo")
		}
		fmt.Fprintf(os.Stderr, "\n  Opening dbterm with %s's saved profile...\n", sudoUser)
		if err := relaunchAsSudoInvoker(sudoUser, os.Args); err != nil {
			fmt.Fprintf(os.Stderr, "\n  \033[31mCould not open the invoking user's dbterm profile:\033[0m %s\n\n", err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) > 1 {
		arg := strings.ToLower(strings.TrimSpace(os.Args[1]))

		// Normalize common typos and variations
		switch {
		case arg == "--help" || arg == "-h" || arg == "help":
			printHelp()
		case arg == "--version" || arg == "-v" || arg == "version":
			printVersion()
		case arg == "--info" || arg == "-i" || arg == "info":
			printInfo()
		case arg == "query":
			if err := runQueryCommand(os.Args[2:], os.Stdin, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "dbterm query:", err)
				os.Exit(1)
			}
		case arg == "backup":
			if err := runBackupCommand(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "\n  \033[31mBackup command failed:\033[0m %s\n\n", err)
				os.Exit(1)
			}
		case arg == "connections":
			if err := runConnectionsCommand(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "\n  \033[31mConnections command failed:\033[0m %s\n\n", err)
				os.Exit(1)
			}
		case arg == "mcp":
			if err := runMCPCommand(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "\n  \033[31mMCP command failed:\033[0m %s\n\n", err)
				os.Exit(1)
			}
		case arg == "--update" || arg == "-u" || arg == "update":
			requestedVersion := ""
			if len(os.Args) > 2 {
				requestedVersion = strings.TrimSpace(os.Args[2])
			}
			if err := runUpdate(requestedVersion); err != nil {
				fmt.Fprintf(os.Stderr, "\n  \033[31mUpdate failed:\033[0m %s\n\n", err)
				os.Exit(1)
			}
		case strings.HasPrefix(arg, "--unin") || strings.HasPrefix(arg, "unin") || arg == "remove":
			// Catches: --uninstall, --unintall, uninstall, uninst, remove, etc.
			purge := hasFlag(os.Args[2:], "--purge", "-p", "purge")
			assumeYes := hasFlag(os.Args[2:], "--yes", "-y", "--force", "force")
			if err := runUninstall(purge, assumeYes); err != nil {
				fmt.Fprintf(os.Stderr, "\n  \033[31mUninstall failed:\033[0m %s\n\n", err)
				os.Exit(1)
			}
		default:
			fmt.Printf("\033[31mUnknown command:\033[0m %s\n\n", os.Args[1])
			printHelp()
			os.Exit(1)
		}
		return
	}
	// ── Startup Banner ──
	fmt.Println()
	fmt.Println("  \033[38;2;203;166;247m╔══════════════════════════════════╗\033[0m")
	fmt.Printf("  \033[38;2;203;166;247m║\033[0m  \033[1;38;2;203;166;247mdbterm\033[0m %-25s \033[38;2;203;166;247m║\033[0m\n", "v"+buildVersion())
	fmt.Println("  \033[38;2;203;166;247m║\033[0m  \033[38;2;166;173;200mMulti-database terminal client\033[0m  \033[38;2;203;166;247m║\033[0m")
	fmt.Println("  \033[38;2;203;166;247m╚══════════════════════════════════╝\033[0m")
	fmt.Println()
	fmt.Printf("  \033[38;2;137;180;250m⬢\033[0m PostgreSQL   \033[38;2;249;226;175m⬡\033[0m MySQL   \033[38;2;166;227;161m◆\033[0m SQLite   \033[38;2;148;226;213m◇\033[0m Turso / D1\n")
	fmt.Printf("  \033[38;2;108;112;134mConfig: %s\033[0m\n", configPath())
	fmt.Println()
	fmt.Println("  \033[38;2;166;227;161mStarting...\033[0m Press \033[33mCtrl+P\033[0m for the palette or \033[33mAlt+H\033[0m for the guide.")
	fmt.Println()

	uniseg.VTECellWidths = os.Getenv("VTE_VERSION") != "" && os.Getenv("TMUX") == "" && os.Getenv("STY") == ""
	app := ui.NewAppWithBuildInfo(ui.BuildInfo{
		Version:     buildVersion(),
		ReleaseName: buildReleaseName(buildVersion()),
		Commit:      buildCommit(),
		Repository:  defaultRepo,
	})
	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "\n  \033[31mFatal error:\033[0m %s\n\n", err)
		fmt.Fprintln(os.Stderr, "  If this keeps happening, try:")
		fmt.Fprintln(os.Stderr, "    1. dbterm --info   (check system info)")
		fmt.Fprintln(os.Stderr, "    2. Report at https://github.com/shreyam1008/dbterm/issues")
		fmt.Fprintln(os.Stderr)
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Print(`
  ` + "\033[1;38;2;203;166;247m" + `dbterm` + "\033[0m" + ` — Multi-database terminal client

  ` + "\033[33m" + `USAGE` + "\033[0m" + `
    dbterm                   Launch the TUI
    dbterm --help             Show this help
    dbterm --version          Show version info
    dbterm --info             Config, storage & system info
    dbterm query --help       Run one bounded read-only query as JSON
    dbterm connections list   List saved IDs, names, engines and read-only flags as JSON
    dbterm connections recover-sudo
                              Merge connections saved by older sudo launches
    dbterm backup --help      Backup jobs, agent, inspection & restore
    dbterm mcp serve          Start the local read-only MCP server for agents
    dbterm --update           Update to latest release
    dbterm --update ` + buildVersion() + `     Update to a specific version
    dbterm --uninstall        Uninstall dbterm binary
    dbterm --uninstall --yes  Uninstall without confirmation prompt
    dbterm --uninstall --purge Uninstall binary + dbterm-owned data

  ` + "\033[33m" + `DATABASES` + "\033[0m" + `
    ⬢ PostgreSQL    ⬡ MySQL    ◆ SQLite    ◇ Turso    ◇ Cloudflare D1

  ` + "\033[33m" + `QUICK START` + "\033[0m" + `
    1. Run ` + "\033[32m" + `dbterm` + "\033[0m" + `
    2. Press ` + "\033[32m" + `N` + "\033[0m" + ` for a new connection or ` + "\033[32m" + `O` + "\033[0m" + ` for a SQLite file
    3. Fill in details → Save & Connect
    4. Press ` + "\033[33m" + `Alt+H` + "\033[0m" + ` for the complete offline guide and SQL reference

  ` + "\033[33m" + `KEY BINDINGS` + "\033[0m" + `
    Ctrl+P     Search commands, objects, and recent SQL
    Alt+Q/T/R  Focus Query/Tables/Results
    Ctrl+Space SQL autocomplete; Up/Down choose, Tab inserts
    Enter      Execute query          F5 / Ctrl+F5  Refresh table / database
    Enter      Inspect row (Results)   [ / ]  Page through a large value (Inspector)
    C, V, /    Copy cell / clipboard filter / filter builder (Results)
    F / Bksp   Follow foreign key / return    Alt+E  Scoped CSV export
    PgUp/PgDn  Previous/next page      Home/End  First/last page
    A          Fit columns to the loaded page (Results)
    +/-        Selected column         Ctrl+/-  All-column zoom
    Alt+/-/0   Preview rows            Alt+B  Instant backup
    Alt+K      Backup Center           Alt+H  Guide
    Alt+D      Dashboard
    Ctrl+C     Cancel active work or quit

  ` + "\033[38;2;108;112;134m" + `Docs: https://dbterm.shreyam1008.com.np/guide/
  Open source: https://dbterm.shreyam1008.com.np/open-source/
  Package docs: https://pkg.go.dev/github.com/shreyam1008/dbterm
  Source: https://github.com/shreyam1008/dbterm
  Inspired by pgterm by @nabsk911` + "\033[0m" + `
`)
}

// hasFlag checks if any of the given flags appear in the argument list.
func hasFlag(args []string, flags ...string) bool {
	for _, a := range args {
		normalized := strings.ToLower(strings.TrimSpace(a))
		for _, f := range flags {
			if normalized == f {
				return true
			}
		}
	}
	return false
}
