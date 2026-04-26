// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"git.secluded.site/lune/internal/config"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync Lunatask data",
	RunE:  runSync,
}

func runSync(cmd *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil && err != config.ErrNotFound {
		return err
	}
	if cfg == nil {
		cfg = &config.Config{}
	}

	if cfg.Sync.AppImagePath == "" {
		path, err := func() (string, error) { 
			var val string
			err := huh.NewInput().Title("Lunatask AppImage path").Description("Path to Lunatask AppImage").Value(&val).Run()
			return val, err 
		}()
		if err != nil {
			return err
		}
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("invalid path: %w", err)
		}
		cfg.Sync.AppImagePath = path
		if err := cfg.Save(); err != nil {
			return fmt.Errorf("saving config: %w", err)
		}
	}

	fmt.Printf("Starting Lunatask sync (timeout: %ds)...\n", cfg.Sync.Timeout)

	// Iniciar o agente do gnome-keyring para desbloqueio automático
	// Nota: Assumimos que o ambiente já está autenticado ou o keyring pode ser acessado sem senha (ou desbloqueado pelo PAM)
	cmdArgs := []string{
		"dbus-run-session", "--", "xvfb-run", "-a", "-s", "-screen 0 1024x768x24",
		cfg.Sync.AppImagePath, "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
	}

	c := exec.Command(cmdArgs[0], cmdArgs[1:]...)
	
	// Preservar variáveis de ambiente críticas para o keyring e autenticação
	c.Env = append(os.Environ(), 
		"XDG_CONFIG_HOME="+os.Getenv("HOME")+"/.config",
		"DBUS_SESSION_BUS_ADDRESS="+os.Getenv("DBUS_SESSION_BUS_ADDRESS"),
		"GNOME_KEYRING_CONTROL="+os.Getenv("GNOME_KEYRING_CONTROL"),
		"GNOME_KEYRING_PID="+os.Getenv("GNOME_KEYRING_PID"),
	)
	
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := c.Start(); err != nil {
		return fmt.Errorf("starting Lunatask: %w", err)
	}

	done := make(chan error, 1)
	go func() { done <- c.Wait() }()

	select {
	case <-time.After(time.Duration(cfg.Sync.Timeout) * time.Second):
		pgid, _ := syscall.Getpgid(c.Process.Pid)
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		fmt.Println("Sync completed (timeout reached, force-closed).")
	case err := <-done:
		if err != nil {
			return fmt.Errorf("process exited with error: %w", err)
		}
		fmt.Println("Sync completed successfully.")
	}
	return nil
}
