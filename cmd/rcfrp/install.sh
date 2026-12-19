#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
set -eu
umask 077
cd "$(dirname "$0")"
test "$(id -u)" = 0
control=$(awk '/^bindPort = /{print $3}' frps.toml)
public=$(awk '/^allowPorts = /{print $6}' frps.toml)
for p in "$control" "$public"; do
 case "$p" in ''|*[!0-9]*) echo "Invalid port"; exit 1;; esac
 if ss -H -ltn | grep -Eq ":$p "; then echo "Port busy: $p" >&2; exit 1; fi
done
unit=rcfrp-$control
dir=/opt/$unit
test ! -e "$dir"
test ! -e "/etc/systemd/system/$unit.service"
chmod +x ./rcfrps
./rcfrps verify -c frps.toml
useradd --system --user-group --no-create-home --shell /sbin/nologin "$unit"
install -d -m 750 -g "$unit" "$dir"
install -m 755 rcfrps "$dir"
install -m 640 -g "$unit" frps.toml tls.key tls.crt "$dir"
cat >"/etc/systemd/system/$unit.service" <<UNIT
[Unit]
Description=RCFRP relay $control
After=network-online.target
[Service]
User=$unit
Group=$unit
WorkingDirectory=$dir
ExecStart=$dir/rcfrps -c frps.toml
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
LimitNOFILE=8192
[Install]
WantedBy=multi-user.target
UNIT
chmod 644 "/etc/systemd/system/$unit.service"
systemctl daemon-reload
systemctl enable --now "$unit"
sleep 2
systemctl is-active "$unit"
ss -H -ltn | grep ":$control "
echo "Allow TCP $control for your agent and TCP $public for users in the host and cloud firewalls."
