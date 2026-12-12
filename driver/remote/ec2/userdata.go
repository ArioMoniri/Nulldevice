package ec2

import (
	"fmt"
	"regexp"
	"time"
)

var (
	shaRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
	tokRe = regexp.MustCompile(`^[0-9a-f]{32,}$`)
)

// LinuxUserData is the start-up script of a Linux device. It fetches the
// guest agent from a time-limited download link, checks it against the
// expected checksum, and starts it with the device's token. It also sets
// the machine to switch itself off a little after its lifetime, which,
// with the launch setting "terminate on shutdown", removes it even if the
// control plane has died.
func LinuxUserData(agentURL func() (string, error), sha256 string) func(token string, port int, ttl time.Duration) string {
	return func(token string, port int, ttl time.Duration) string {
		link, err := agentURL()
		if err != nil || !shaRe.MatchString(sha256) || !tokRe.MatchString(token) {
			// A machine that cannot get its agent should end quickly.
			return "#!/bin/sh\nshutdown -h now\n"
		}
		minutes := int(ttl/time.Minute) + 3
		if ttl <= 0 {
			minutes = 60
		}
		return fmt.Sprintf(`#!/bin/bash
set -eu
shutdown -h +%d
install -d -m 0755 /opt/nulldevice
curl -fsSL --retry 5 --retry-delay 2 -o /opt/nulldevice/nulldevice '%s'
echo '%s  /opt/nulldevice/nulldevice' | sha256sum -c -
chmod 0755 /opt/nulldevice/nulldevice
umask 077
printf '%%s' '%s' > /opt/nulldevice/agent-token
cat > /etc/systemd/system/nulldevice-agent.service <<'UNIT'
[Unit]
Description=Nulldevice guest agent
After=network-online.target
[Service]
Environment=NULLDEVICE_AGENT_TOKEN_FILE=/opt/nulldevice/agent-token
Environment=NULLDEVICE_AGENT_LISTEN=0.0.0.0:%d
Environment=HOME=/root
WorkingDirectory=/root
ExecStart=/opt/nulldevice/nulldevice agent
Restart=always
[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now nulldevice-agent.service
`, minutes, link, sha256, token, port)
	}
}

// LinuxExtend is the command that moves a Linux device's switch-off timer.
func LinuxExtend(ttl time.Duration) []string {
	return []string{"sh", "-c", fmt.Sprintf("shutdown -c; shutdown -h +%d", int(ttl/time.Minute)+3)}
}
