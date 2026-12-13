#!/usr/bin/env bash
# End-to-end check of Linux devices that are EC2 instances.
#
# The control plane has to sit inside the network to reach a device's guest
# agent, so this launches a short-lived "runner" instance that runs
# `nulldevice serve` with the ec2 driver, drives two real devices, uploads
# its log and switches itself off. Cost: a few cents. Everything launched
# removes itself even if this script dies.
#
# Needs: Go, the AWS CLI, credentials in the AWS_* environment variables,
# and the infra/dev root applied. Values come from its outputs (scripts/tf.sh).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
AWS=${AWS_CLI:-aws}
region=${AWS_REGION:-us-east-2}
out() { scripts/tf.sh dev output -raw "$1"; }
bucket=$(out artifacts_bucket)
control_sg=$(out control_security_group_id)
devices_sg=$(out devices_security_group_id)
profile=$(out control_instance_profile)
subnets=$(scripts/tf.sh dev output -json private_subnet_ids | tr -d '[]" \n')
subnet=${subnets%%,*}

tmp=$(mktemp -d)
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$tmp/nulldevice" ./cmd/nulldevice
sum=$(sha256sum "$tmp/nulldevice" | cut -d' ' -f1)
key="agent/nulldevice-linux-arm64-$sum"
run="e2e/$(date -u +%Y%m%dT%H%M%SZ)-$RANDOM.log"
$AWS s3 cp --only-show-errors --region "$region" "$tmp/nulldevice" "s3://$bucket/$key"
go build -o "$tmp/presign" ./cmd/presign
# With E2E_WINDOWS=1 a Windows device is tested too (several minutes more).
win_env="" win_wait=25
if [ "${E2E_WINDOWS:-}" = 1 ]; then
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o "$tmp/nulldevice.exe" ./cmd/nulldevice
  wsum=$(sha256sum "$tmp/nulldevice.exe" | cut -d' ' -f1)
  wkey="agent/nulldevice-windows-amd64-$wsum.exe"
  $AWS s3 cp --only-show-errors --region "$region" "$tmp/nulldevice.exe" "s3://$bucket/$wkey"
  win_env="export NULLDEVICE_WINDOWS_DRIVER=ec2 NULLDEVICE_WINDOWS_AGENT_KEY=$wkey NULLDEVICE_WINDOWS_AGENT_SHA256=$wsum"
  win_wait=45
fi
get_url=$("$tmp/presign" GET "$bucket" "$key" "$region" 900)
put_url=$("$tmp/presign" PUT "$bucket" "$run" "$region" 3000)

cat > "$tmp/userdata.sh" <<UD
#!/bin/bash
shutdown -h +$win_wait
exec > /var/log/nd-e2e.log 2>&1
finish() { curl -sS -o /dev/null -T /var/log/nd-e2e.log '$put_url'; shutdown -h now; }
trap finish EXIT
curl -fsSL --retry 5 -o /opt/nulldevice '$get_url'
echo '$sum  /opt/nulldevice' | sha256sum -c - || exit 1
chmod 0755 /opt/nulldevice
nd=/opt/nulldevice
export HOME=/root
export NULLDEVICE_TOKEN=\$(openssl rand -hex 24)
export NULLDEVICE_DATA_DIR=/var/lib/nulldevice
export NULLDEVICE_LINUX_DRIVER=ec2 AWS_REGION=$region
export NULLDEVICE_EC2_SUBNETS=$subnets NULLDEVICE_EC2_SECURITY_GROUP=$devices_sg
export NULLDEVICE_EC2_TAGS=Project=nulldevice,Env=dev,Owner=fleet
export NULLDEVICE_AGENT_BUCKET=$bucket NULLDEVICE_AGENT_KEY=$key NULLDEVICE_AGENT_SHA256=$sum
$win_env
\$nd serve > /var/log/nd-serve.log 2>&1 &
for _ in \$(seq 50); do curl -fs http://127.0.0.1:8080/healthz >/dev/null 2>&1 && break; sleep 0.2; done
fail=0
check() { if [ "\$2" = "\$3" ]; then echo "PASS \$1"; else echo "FAIL \$1: wanted '\$2', got '\$3'"; fail=1; fi; }
a=\$(\$nd create linux 900); b=\$(\$nd create linux 900)
check "a device is created"                    "dev_" "\${a:0:4}"
check "a second device is created"             "dev_" "\${b:0:4}"
check "commands run on the device"             "aarch64" "\$(\$nd exec "\$a" -- uname -m)"
ha=\$(\$nd exec "\$a" -- hostname); hb=\$(\$nd exec "\$b" -- hostname)
check "each device is its own machine"         "differ" "\$([ -n "\$ha" ] && [ "\$ha" != "\$hb" ] && echo differ || echo "\$ha=\$hb")"
check "a device is not the control plane"      "differ" "\$([ "\$ha" != "\$(hostname)" ] && echo differ || echo same)"
echo "hello from the host" > /tmp/in.txt
\$nd push "\$a" /tmp/in.txt /tmp/in.txt
\$nd exec "\$a" -- sh -c 'tr a-z A-Z < /tmp/in.txt > /tmp/out.txt'
check "files go in and come back"              "HELLO FROM THE HOST" "\$(\$nd pull "\$a" /tmp/out.txt -)"
\$nd exec "\$a" -- sh -c 'exit 7'; check "exit codes pass through" "7" "\$?"
ipb=\$(\$nd exec "\$b" -- sh -c "hostname -I | cut -d' ' -f1")
check "one device cannot reach another"        "blocked" "\$(\$nd exec "\$a" -- sh -c "curl -s -m 5 -o /dev/null http://\$ipb:7070/healthz && echo open || echo blocked")"
check "the control plane can reach it"         "200" "\$(curl -s -m 5 -o /dev/null -w '%{http_code}' http://\$ipb:7070/healthz)"
check "a device has no AWS credentials"        "404" "\$(\$nd exec "\$a" -- sh -c 't=\$(curl -s -m 3 -X PUT -H "X-aws-ec2-metadata-token-ttl-seconds: 60" http://169.254.169.254/latest/api/token); curl -s -m 3 -o /dev/null -w "%{http_code}" -H "X-aws-ec2-metadata-token: \$t" http://169.254.169.254/latest/meta-data/iam/security-credentials/')"
check "a device can reach the web"             "ok" "\$(\$nd exec "\$a" -- sh -c 'curl -s -m 10 -o /dev/null https://aws.amazon.com && echo ok || echo no')"
check "a device cannot use other ports"        "blocked" "\$(\$nd exec "\$a" -- sh -c 'timeout 5 bash -c "</dev/tcp/smtp.gmail.com/25" 2>/dev/null && echo open || echo blocked')"
\$nd extend "\$a" 1800 >/dev/null
check "extending moves the switch-off timer"   "later" "\$(\$nd exec "\$a" -- sh -c 'u=\$(sed -n s/^USEC=//p /run/systemd/shutdown/scheduled); [ \$((u/1000000 - \$(date +%s))) -gt 1100 ] && echo later || echo early')"
if [ -n "\${NULLDEVICE_WINDOWS_DRIVER:-}" ]; then
  w=\$(\$nd create windows 1800)
  check "a Windows device is created"            "dev_" "\${w:0:4}"
  check "commands run on Windows"                "Windows" "\$(\$nd exec "\$w" -- cmd /c ver | grep -o Windows | head -1)"
  \$nd push "\$w" /tmp/in.txt 'C:\work\in.txt'
  \$nd exec "\$w" -- cmd /c 'type C:\work\in.txt > C:\work\out.txt'
  check "files go in and come back on Windows"   "hello from the host" "\$(\$nd pull "\$w" 'C:\work\out.txt' - | tr -d '\r')"
  \$nd exec "\$w" -- cmd /c 'exit 7'; check "exit codes pass through on Windows" "7" "\$?"
  check "a Windows device cannot reach a Linux one" "blocked" "\$(\$nd exec "\$w" -- powershell -Command "if ((Test-NetConnection \$ipb -Port 7070 -WarningAction SilentlyContinue).TcpTestSucceeded) {'open'} else {'blocked'}" | tr -d '\r')"
  check "a Windows device has no AWS credentials" "none" "\$(\$nd exec "\$w" -- powershell -Command "try { \\\$t = Invoke-RestMethod -Method Put -Uri http://169.254.169.254/latest/api/token -Headers @{'X-aws-ec2-metadata-token-ttl-seconds'='60'} -TimeoutSec 3; Invoke-RestMethod -Uri http://169.254.169.254/latest/meta-data/iam/security-credentials/ -Headers @{'X-aws-ec2-metadata-token'=\\\$t} -TimeoutSec 3 | Out-Null; 'some' } catch { 'none' }" | tr -d '\r')"
  \$nd destroy "\$w"
fi
\$nd destroy "\$a"; \$nd destroy "\$b"
check "no device is listed after destroy"      "0" "\$(\$nd ls | grep -c dev_)"
grep -iv token /var/log/nd-serve.log | tail -20
[ \$fail -eq 0 ] && echo "OK: EC2 Linux devices work end to end" || echo "FAILED"
UD

ami=$($AWS ec2 describe-images --region "$region" --owners amazon \
  --filters "Name=name,Values=al2023-ami-2023.*-kernel-*-arm64" "Name=state,Values=available" \
  --query 'sort_by(Images[?!contains(Name, `minimal`)], &CreationDate)[-1].ImageId' --output text)
tags='{Key=Project,Value=nulldevice},{Key=Env,Value=dev},{Key=Owner,Value=fleet},{Key=Name,Value=nulldevice-e2e-runner}'
runner=$($AWS ec2 run-instances --region "$region" --image-id "$ami" --instance-type t4g.small \
  --subnet-id "$subnet" --security-group-ids "$control_sg" --iam-instance-profile "Name=$profile" \
  --instance-initiated-shutdown-behavior terminate --user-data "file://$tmp/userdata.sh" \
  --metadata-options HttpTokens=required,HttpPutResponseHopLimit=1 \
  --tag-specifications "ResourceType=instance,Tags=[$tags]" "ResourceType=volume,Tags=[$tags]" "ResourceType=network-interface,Tags=[$tags]" \
  --query 'Instances[0].InstanceId' --output text)
echo "runner launched; waiting for its log (up to $((win_wait + 5)) minutes)"
for _ in $(seq $((win_wait * 6 + 30))); do
  if $AWS s3 cp --only-show-errors --region "$region" "s3://$bucket/$run" "$tmp/result.log" 2>/dev/null; then break; fi
  sleep 10
done
$AWS ec2 terminate-instances --region "$region" --instance-ids "$runner" >/dev/null 2>&1 || true
[ -f "$tmp/result.log" ] || { echo "FAIL: the runner never reported"; exit 1; }
cat "$tmp/result.log"
sleep 20
left=$($AWS ec2 describe-instances --region "$region" \
  --filters Name=tag:Project,Values=nulldevice Name=instance-state-name,Values=pending,running \
  --query 'length(Reservations[].Instances[])' --output text)
echo "instances still running: $left"
grep -q '^OK: EC2 Linux devices work end to end' "$tmp/result.log" && [ "$left" = "0" ]
