package install

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The launchd text handling has no macOS dependency, so its tests run on every
// platform. The commands that use it are in service_darwin.go.

const (
	launchdLabel = "com.cronpulser.runner"
	launchdUser  = "_cronpulser"
	// Homebrew's folders come first, as in a Terminal session; launchd itself
	// gives services only the system folders.
	launchdPath = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
)

func launchdPlist(binaryPath, configPath, logDirectory string) string {
	text := func(value string) string {
		var escaped bytes.Buffer
		_ = xml.EscapeText(&escaped, []byte(value))
		return escaped.String()
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>UserName</key>
	<string>%s</string>
	<key>GroupName</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>run</string>
		<string>--config</string>
		<string>%s</string>
		<string>--log-file</string>
		<string>%s/runner.log</string>
	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>%s</string>
		<key>HOME</key>
		<string>/var/empty</string>
	</dict>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>ThrottleInterval</key>
	<integer>5</integer>
	<key>StandardErrorPath</key>
	<string>%s/stderr.log</string>
</dict>
</plist>
`, launchdLabel, launchdUser, launchdUser, text(binaryPath), text(configPath), text(logDirectory), launchdPath, text(logDirectory))
}

var launchdPID = regexp.MustCompile(`(?m)^\s*pid = (\d+)\s*$`)

// parseLaunchdPID reads the process ID from `launchctl print`; it is 0 while
// the service is loaded but has no running process.
func parseLaunchdPID(output string) int {
	match := launchdPID.FindStringSubmatch(output)
	if match == nil {
		return 0
	}
	pid, _ := strconv.Atoi(match[1])
	return pid
}

// freeRoleAccountID picks an ID that no user or group has from the range macOS
// reserves for role accounts (450-499). Each listing is the output of
// `dscl . -list <path> <attribute>`: a name and an ID per line.
func freeRoleAccountID(listings ...string) (int, error) {
	used := map[int]bool{}
	for _, listing := range listings {
		for _, line := range strings.Split(listing, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			if id, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
				used[id] = true
			}
		}
	}
	for id := 499; id >= 450; id-- {
		if !used[id] {
			return id, nil
		}
	}
	return 0, errors.New("no free macOS role account ID between 450 and 499")
}
