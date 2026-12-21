#!/bin/sh
# SPDX-License-Identifier: LicenseRef-MITNC-1.0
# Run in a trusted, private server-N directory next to the matching binary.
set -eu
umask 077
port=CONTROL_PORT
name="rcfrp-org-$port"
root="/opt/$name"
unit="/etc/systemd/system/$name.service"
test "$(id -u)" = 0
test -x ./rcfrps
test -f node.json
test ! -L node.json
test ! -e "$root" && test ! -L "$root" || { echo 'Existing installation. Keep the data and plan a maintenance window.'; exit 1; }
test ! -e "$unit" && test ! -L "$unit" || exit 1
for extra in "/etc/systemd/system/$name-update.service" "/etc/systemd/system/$name-update.timer"; do
    test ! -e "$extra" && test ! -L "$extra" || exit 1
done
mode="${RCFRP_UPDATE_MODE:-auto}"
case "$mode" in auto|fixed|notify) ;; *) echo 'Expected auto, fixed or notify'; exit 1;; esac
command -v systemctl >/dev/null
command -v ss >/dev/null
test -z "$(ss -H -ltn "sport = :$port")" || { echo 'Control port in use'; exit 1; }
./rcfrps organization verify -c node.json
install -d -m 0755 "$root"
install -m 0755 ./rcfrps "$root/rcfrps"
install -m 0600 node.json "$root/node.json"
cat > "$unit" <<EOF
[Unit]
Description=RCFRP organization on port $port
After=network-online.target
Wants=network-online.target
[Service]
DynamicUser=yes
Environment=RCFRP_MANAGED=1 RUNTIME_DIRECTORY=/run/$name
RuntimeDirectory=$name
RuntimeDirectoryMode=0700
User=$name
StateDirectory=$name
StateDirectoryMode=0700
WorkingDirectory=/var/lib/$name
# systemd 236+ opens this root-only file before switching to DynamicUser.
StandardInput=file:$root/node.json
ExecStart=$root/rcfrps organization serve -c -
Restart=on-failure
RestartSec=5
UMask=0077
NoNewPrivileges=yes
PrivateTmp=yes
ProtectHome=yes
ProtectSystem=strict
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
LimitNOFILE=131072
[Install]
WantedBy=multi-user.target
EOF
printf '{"Mode":"%s","Channel":"stable"}\n' "$mode" >"$root/update.json"
cat >"/etc/systemd/system/$name-update.service" <<EOF
[Unit]
Description=Check signed RCFRP organization updates on $port
After=network-online.target
[Service]
Type=oneshot
WorkingDirectory=$root
ExecStart=$root/rcfrps update --scheduled
TimeoutStartSec=12min
PrivateTmp=yes
ProtectHome=yes
NoNewPrivileges=yes
ProtectSystem=strict
ReadWritePaths=$root
EOF
cat >"/etc/systemd/system/$name-update.timer" <<EOF
[Unit]
Description=RCFRP organization update timer for $port
[Timer]
OnBootSec=15min
OnUnitActiveSec=6h
RandomizedDelaySec=45min
[Install]
WantedBy=timers.target
EOF
chmod 0644 "$unit" "/etc/systemd/system/$name-update.service" "/etc/systemd/system/$name-update.timer"
systemctl daemon-reload
systemctl enable --now "$name.service"
sleep 2
systemctl is-active "$name.service"
"$root/rcfrps" update --status
if [ "$mode" != fixed ]; then systemctl enable --now "$name-update.timer"; fi
