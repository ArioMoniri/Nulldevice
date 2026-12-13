package ec2

import (
	"fmt"
	"regexp"
	"strings"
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

// WindowsUserData is the start-up script of a Windows device: the same
// steps as on Linux, in PowerShell. The agent runs as the SYSTEM account
// from a scheduled task, so it survives the end of this script.
func WindowsUserData(agentURL func() (string, error), sha256 string) func(token string, port int, ttl time.Duration) string {
	return func(token string, port int, ttl time.Duration) string {
		link, err := agentURL()
		if err != nil || !shaRe.MatchString(sha256) || !tokRe.MatchString(token) || strings.ContainsAny(link, "'\"`\r\n") {
			return "<powershell>\nshutdown /s /t 0\n</powershell>\n"
		}
		secs := int(ttl/time.Second) + 180
		if ttl <= 0 {
			secs = 3600
		}
		return fmt.Sprintf(`<powershell>
$ErrorActionPreference = 'Stop'
shutdown /s /t %d
try {
  New-Item -ItemType Directory -Force -Path C:\nulldevice | Out-Null
  $ProgressPreference = 'SilentlyContinue'
  Invoke-WebRequest -UseBasicParsing -Uri '%s' -OutFile C:\nulldevice\nulldevice.exe
  if ((Get-FileHash C:\nulldevice\nulldevice.exe -Algorithm SHA256).Hash.ToLower() -ne '%s') { throw 'the agent does not match its checksum' }
  [IO.File]::WriteAllText('C:\nulldevice\agent-token', '%s')
  icacls C:\nulldevice /inheritance:r /grant 'SYSTEM:(OI)(CI)F' /grant 'Administrators:(OI)(CI)F' | Out-Null
  New-NetFirewallRule -DisplayName 'nulldevice agent' -Direction Inbound -Protocol TCP -LocalPort %d -Action Allow | Out-Null
  # The settings go on the command line: a scheduled task does not see
  # machine-wide variables set after the task service started.
  $run = '/c "set NULLDEVICE_AGENT_TOKEN_FILE=C:\nulldevice\agent-token&& set NULLDEVICE_AGENT_LISTEN=0.0.0.0:%d&& C:\nulldevice\nulldevice.exe agent"'
  $action = New-ScheduledTaskAction -Execute 'cmd.exe' -Argument $run -WorkingDirectory 'C:\nulldevice'
  $trigger = New-ScheduledTaskTrigger -AtStartup
  $principal = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
  $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
  Register-ScheduledTask -TaskName 'nulldevice-agent' -Action $action -Trigger $trigger -Principal $principal -Settings $settings | Out-Null
  Start-ScheduledTask -TaskName 'nulldevice-agent'
} catch {
  shutdown /a
  shutdown /s /t 0
}
</powershell>
`, secs, link, sha256, token, port, port)
	}
}

// WindowsExtend is the command that moves a Windows device's switch-off
// timer.
func WindowsExtend(ttl time.Duration) []string {
	return []string{"cmd", "/c", fmt.Sprintf("shutdown /a & shutdown /s /t %d", int(ttl/time.Second)+180)}
}
