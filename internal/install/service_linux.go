package install

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"time"
)

const (
	DefaultUnitPath = "/etc/systemd/system/cronpulser-runner.service"
	DefaultStateDir = "/var/lib/cronpulser"

	serviceUser = "cronpulser"
	serviceName = "cronpulser-runner.service"
	logLocation = "journalctl -u cronpulser-runner"
)

func ensureUser() error {
	if _, err := user.Lookup(serviceUser); err == nil {
		return nil
	}
	return command("useradd", "--system", "--no-create-home", "--shell", "/usr/sbin/nologin", serviceUser)
}

func requireServiceManager() error {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("systemctl is required")
	}
	return nil
}

func writeService(options Options) error {
	unit := fmt.Sprintf(`[Unit]
Description=CronPulser Runner
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=cronpulser
Group=cronpulser
ExecStart=%s run --config %s
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
`, options.BinaryPath, options.ConfigPath)
	if err := os.WriteFile(options.UnitPath, []byte(unit), 0644); err != nil {
		return fmt.Errorf("write systemd unit: %w", err)
	}
	return nil
}

func startService(string) error {
	if err := command("systemctl", "daemon-reload"); err != nil {
		return err
	}
	return command("systemctl", "enable", "--now", serviceName)
}

func restartService() error {
	return command("systemctl", "restart", serviceName)
}

func restartAndWatch() error {
	if err := restartService(); err != nil {
		return err
	}
	deadline := time.Now().Add(upgradeHealthWindow)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		if err := exec.Command("systemctl", "is-active", "--quiet", serviceName).Run(); err != nil {
			return errors.New("the upgraded service did not stay running")
		}
	}
	return nil
}

func Status() error {
	return command("systemctl", "is-active", serviceName)
}
