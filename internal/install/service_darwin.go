package install

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"time"
)

const (
	DefaultUnitPath = "/Library/LaunchDaemons/" + launchdLabel + ".plist"
	DefaultStateDir = "/var/db/cronpulser"

	serviceUser   = launchdUser
	serviceTarget = "system/" + launchdLabel
	logDirectory  = "/var/log/cronpulser"
	logLocation   = logDirectory + "/runner.log"

	// serviceStartWindow is how long launchd may take to stop the old process
	// and start the new one.
	serviceStartWindow = 30 * time.Second
)

func ensureUser() error {
	if _, err := user.Lookup(serviceUser); err == nil {
		return nil
	}
	users, err := exec.Command("dscl", ".", "-list", "/Users", "UniqueID").Output()
	if err != nil {
		return fmt.Errorf("list macOS users: %w", err)
	}
	groups, err := exec.Command("dscl", ".", "-list", "/Groups", "PrimaryGroupID").Output()
	if err != nil {
		return fmt.Errorf("list macOS groups: %w", err)
	}
	number, err := freeRoleAccountID(string(users), string(groups))
	if err != nil {
		return err
	}
	id := strconv.Itoa(number)
	userPath, groupPath := "/Users/"+serviceUser, "/Groups/"+serviceUser
	steps := [][]string{
		{groupPath, "PrimaryGroupID", id},
		{groupPath, "RealName", "CronPulser Runner"},
		{groupPath, "Password", "*"},
		{userPath, "UniqueID", id},
		{userPath, "PrimaryGroupID", id},
		{userPath, "RealName", "CronPulser Runner"},
		{userPath, "UserShell", "/usr/bin/false"},
		{userPath, "NFSHomeDirectory", "/var/empty"},
		{userPath, "Password", "*"},
		{userPath, "IsHidden", "1"},
	}
	for _, step := range steps {
		if err := command("dscl", ".", "-create", step[0], step[1], step[2]); err != nil {
			// Leave no half-made account behind, so the next attempt starts clean.
			_ = exec.Command("dscl", ".", "-delete", userPath).Run()
			_ = exec.Command("dscl", ".", "-delete", groupPath).Run()
			return fmt.Errorf("create the %s service account: %w", serviceUser, err)
		}
	}
	// The directory service can remember for a moment that the user was missing.
	_ = exec.Command("dscacheutil", "-flushcache").Run()
	for attempt := 0; ; attempt++ {
		_, err := user.Lookup(serviceUser)
		if err == nil {
			return nil
		}
		if attempt == 20 {
			return fmt.Errorf("the new %s service account is not visible: %w", serviceUser, err)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func requireServiceManager() error {
	if _, err := exec.LookPath("launchctl"); err != nil {
		return errors.New("launchctl is required")
	}
	return nil
}

func writeService(options Options) error {
	// The Runner rotates its own log, so its account owns the folder.
	if err := os.MkdirAll(logDirectory, 0750); err != nil {
		return err
	}
	if err := chown(logDirectory); err != nil {
		return err
	}
	plist := launchdPlist(options.BinaryPath, options.ConfigPath, logDirectory)
	if err := os.WriteFile(options.UnitPath, []byte(plist), 0644); err != nil {
		return fmt.Errorf("write launchd service: %w", err)
	}
	return nil
}

// serviceState reports whether launchd knows the service, and its process ID
// (0 when no process is running).
func serviceState() (loaded bool, pid int) {
	output, err := exec.Command("launchctl", "print", serviceTarget).Output()
	if err != nil {
		return false, 0
	}
	return true, parseLaunchdPID(string(output))
}

func startService(plistPath string) error {
	if loaded, _ := serviceState(); loaded {
		// A repeated install must load the new service definition.
		if err := command("launchctl", "bootout", serviceTarget); err != nil {
			// bootout can report that it is still in progress; what counts is
			// whether the service goes away.
			fmt.Fprintln(os.Stderr, "Waiting for the previous service to stop")
		}
		deadline := time.Now().Add(serviceStartWindow)
		for loaded {
			if time.Now().After(deadline) {
				return errors.New("the previous CronPulser Runner service did not stop")
			}
			time.Sleep(500 * time.Millisecond)
			loaded, _ = serviceState()
		}
	}
	if err := command("launchctl", "enable", serviceTarget); err != nil {
		return err
	}
	if err := command("launchctl", "bootstrap", "system", plistPath); err != nil {
		return err
	}
	return waitUntilStable(0)
}

func restartService() error {
	return command("launchctl", "kickstart", "-k", serviceTarget)
}

func restartAndWatch() error {
	_, previousPID := serviceState()
	if err := restartService(); err != nil {
		return err
	}
	return waitUntilStable(previousPID)
}

// waitUntilStable waits for a new process and requires that same process to
// keep running: launchd restarts a crashing service, so "running" alone does
// not show that it works.
func waitUntilStable(previousPID int) error {
	deadline := time.Now().Add(serviceStartWindow)
	pid := 0
	for {
		_, pid = serviceState()
		if pid != 0 && pid != previousPID {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the service did not start (see %s)", logLocation)
		}
		time.Sleep(250 * time.Millisecond)
	}
	stableAt := time.Now().Add(upgradeHealthWindow)
	for time.Now().Before(stableAt) {
		time.Sleep(500 * time.Millisecond)
		if _, current := serviceState(); current != pid {
			return fmt.Errorf("the service did not stay running (see %s)", logLocation)
		}
	}
	return nil
}

func Status() error {
	loaded, pid := serviceState()
	switch {
	case !loaded:
		return errors.New("the CronPulser Runner service is not loaded; run status with sudo, or install the Runner first")
	case pid == 0:
		return fmt.Errorf("the CronPulser Runner service is not running (see %s)", logLocation)
	}
	fmt.Println("active")
	return nil
}
