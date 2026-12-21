#!/bin/sh
# SPDX-License-Identifier: LicenseRef-MITNC-1.0
set -eu
umask 077
cd "$(dirname "$0")"
test "$(id -u)" = 0
control=$(awk '/^bindPort = /{print $3}' frps.toml)
public=$(awk '/^allowPorts = /{ for(i=1;i<=NF;i++) if($i=="single" && $(i+1)=="=")print $(i+2) }' frps.toml)
test -n "$control"
test -n "$public"
mode=${RCFRP_UPDATES:-notify}
case "$mode" in auto|notify|fixed) ;; *) echo "Expected RCFRP_UPDATES=auto, notify or fixed"; exit 1;; esac
caps=""
for p in "$control" $public; do
 case "$p" in ''|*[!0-9]*) echo "Invalid port"; exit 1;; esac
 if [ "$p" != "$control" ] && { [ "$p" -eq 80 ] || [ "$p" -eq 443 ]; }; then
  caps="CAP_NET_BIND_SERVICE"
 else
  test "$p" -ge 1024 && test "$p" -le 65535 || exit 1
 fi
 if ss -H -ltn | grep -Eq ":$p "; then echo "TCP port busy: $p" >&2; exit 1; fi
 if [ "$p" != "$control" ] && ss -H -lun | grep -Eq ":$p "; then echo "UDP port busy: $p" >&2; exit 1; fi
done
unit=rcfrp-$control
dir=/opt/$unit
test ! -e "$dir"
for file in "$unit.service" "$unit-update.service" "$unit-update.timer"; do
 test ! -e "/etc/systemd/system/$file"
done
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
AmbientCapabilities=$caps
CapabilityBoundingSet=$caps
WorkingDirectory=$dir
Environment=RCFRP_MANAGED=1
RuntimeDirectory=$unit
RuntimeDirectoryMode=0700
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
printf '{"Mode":"%s","Channel":"stable"}\n' "$mode" >"$dir/update.json"
cat >"/etc/systemd/system/$unit-update.service" <<UNIT
[Unit]
Description=Check for signed RCFRP relay updates on $control
After=network-online.target
[Service]
Type=oneshot
WorkingDirectory=$dir
ExecStart=$dir/rcfrps update --scheduled
TimeoutStartSec=12min
PrivateTmp=true
ProtectHome=true
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=$dir
UNIT
cat >"/etc/systemd/system/$unit-update.timer" <<UNIT
[Unit]
Description=RCFRP signed release checks for $control
[Timer]
OnBootSec=10min
OnUnitActiveSec=6h
RandomizedDelaySec=30min
[Install]
WantedBy=timers.target
UNIT
chmod 644 "/etc/systemd/system/$unit.service" "/etc/systemd/system/$unit-update.service" "/etc/systemd/system/$unit-update.timer"
systemctl daemon-reload
systemctl enable --now "$unit"
sleep 2
systemctl is-active "$unit"
ss -H -ltn | grep ":$control "
"$dir/rcfrps" update --status
if [ "$mode" != fixed ]; then systemctl enable --now "$unit-update.timer"; fi
echo "Restrict TCP $control to your agent in the host and cloud firewalls."
echo "Open only required TCP/UDP listeners on these ports:"
printf '%s\n' "$public"
echo "Relay update policy: $mode. Settings: $dir/update.json."
