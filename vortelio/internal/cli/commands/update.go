package commands

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/vortelio/vortelio/internal/config"
	"github.com/vortelio/vortelio/internal/updater"
)

type UpdateCommand struct{}

func NewUpdateCommand() *UpdateCommand { return &UpdateCommand{} }
func (c *UpdateCommand) Name() string  { return "update" }

func (c *UpdateCommand) Run(args []string) error {
	checkOnly := hasArg(args, "--check")
	force := hasArg(args, "--force")

	// vortelio update --auto on|off — toggle automatic updates (server side).
	for i, arg := range args {
		if !strings.EqualFold(arg, "--auto") {
			continue
		}
		cfg := config.Get()
		if i+1 < len(args) {
			switch strings.ToLower(args[i+1]) {
			case "on", "true", "1":
				cfg.AutoUpdate = true
			case "off", "false", "0":
				cfg.AutoUpdate = false
			default:
				return fmt.Errorf("usage: vortelio update --auto on|off")
			}
			if err := config.Save(); err != nil {
				return fmt.Errorf("could not save the configuration: %w", err)
			}
		}
		if cfg.AutoUpdate {
			fmt.Println("Automatic updates: ON (the server installs new versions while idle).")
		} else {
			fmt.Println("Automatic updates: OFF. Turn them on with: vortelio update --auto on")
		}
		return nil
	}

	info, err := updater.CheckWithTimeout(10 * time.Second)
	if err != nil {
		if !force {
			return fmt.Errorf("update check failed: %w", err)
		}
		fmt.Printf("Update check failed: %s\n", err)
		fmt.Println("Reinstalling anyway (--force).")
	}

	if info.Current != "" {
		fmt.Printf("Installed version: %s\n", info.Current)
	}
	if info.Latest != "" {
		fmt.Printf("Latest version:    %s\n", info.Latest)
	}
	if checkOnly {
		if info.Available {
			fmt.Println("Update available. Run: vortelio update")
		} else {
			fmt.Println("Vortelio is up to date.")
		}
		return nil
	}
	if !force && !info.Available {
		fmt.Println("Vortelio is up to date. Use --force to reinstall.")
		return nil
	}

	// On Windows a foreground `uv tool install` always self-destructs: this
	// process is launched by the uv-venv python.exe (in ...\uv\tools\vortelio\
	// Scripts), which stays alive holding that dir open while we run. uv then
	// can't remove the old Scripts and aborts with "Access denied", leaving a
	// half-removed, corrupt install. Hand off to a detached updater that first
	// waits for this whole process tree to exit, then reinstalls with nothing
	// locking the venv. The caller exits right after, releasing the lock.
	if runtime.GOOS == "windows" {
		res, err := updater.StartDetached(false)
		if err != nil {
			return fmt.Errorf("update failed: %w", err)
		}
		fmt.Println(res.Message)
		if res.LogPath != "" {
			fmt.Printf("Log: %s\n", res.LogPath)
		}
		fmt.Println("Vortelio is closing now. Open it again in a few seconds with: vortelio")
		return nil
	}

	// Unix: no venv lock (uv can replace open files), so stream uv's progress
	// in the foreground and block until it finishes.
	fmt.Println("Updating — keep this terminal open…")
	if err := updater.InstallForeground(); err != nil {
		return fmt.Errorf("update failed: %w", err)
	}
	fmt.Println()
	fmt.Println("✅ Vortelio updated. Start it again with: vortelio")
	return nil
}

func hasArg(args []string, want string) bool {
	for _, arg := range args {
		if strings.EqualFold(arg, want) {
			return true
		}
	}
	return false
}
