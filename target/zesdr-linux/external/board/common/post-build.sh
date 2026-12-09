#!/bin/sh
#
# post-build.sh: Buildroot's last step on the root filesystem: init scripts,
# accounts, links into the persistent store, and the checks of the rules
#
# Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
#    developed at Bitqan Systems Design (bitqan.ae)
#         From Idea to Manufacturable Product
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# SPDX-License-Identifier: Apache-2.0
#
# Called by Buildroot with the target directory, after the overlay beside this
# script is copied into it. Only the board's own init scripts stay, those of
# the overlay (Buildroot's packages install theirs: seedrng, sysctl, network, a
# Dropbear daemon, mdnsd), and sudo's log server, its tools for editing,
# converting and replaying and its optional plugins go (the root is read-only,
# none is configured), and so does what nothing on the board uses: libgcc_s
# and libcap's psx library, with their links, which no program or library
# lists as needed, and yajl's tools json_reformat and json_verify; root's
# shell is /bin/false (it never logs in, REQ-BRD-006); /etc/dropbear is a
# relative link into the persistent store;
# mdev gives the AD9361's SPI device and the GPIO chip to root and the group
# zesdr-server, which no account holds, mode 0660, and the UIO devices to
# root alone, 0600; S25sdr gives the gateware's register blocks, the nodes
# compatible "bitqan,zesdr-csr", to that group too (REQ-APP-005; ARCH-094,
# -111: outside the radio server's container they are nobody's but root's).
# The build fails if any rule is broken: no logging daemon, nothing that
# writes /var/log, the sudoers rule's mode, no host key in the image.
# Comments that name /var/log (examples in sudo.conf) are no use of it. The
# accounts are checked by post-fakeroot.sh, once Buildroot has made them.

set -eu
T=$1
OVERLAY=$(dirname "$0")/rootfs-overlay
fail() { echo "post-build.sh: $*" >&2; exit 1; }

for script in "$T"/etc/init.d/S*; do
    [ -e "$OVERLAY/etc/init.d/${script##*/}" ] || rm -f "$script"
done
rm -f "$T/etc/sudo_logsrvd.conf" "$T/usr/sbin/sudo_logsrvd" "$T/usr/sbin/sudo_sendlog"
rm -f "$T/usr/bin/cvtsudoers" "$T/usr/bin/sudoreplay" "$T/usr/sbin/visudo" \
    "$T/usr/libexec/sudo/sudo_intercept.so" "$T/usr/libexec/sudo/sudo_noexec.so" \
    "$T/usr/libexec/sudo/audit_json.so" "$T/usr/libexec/sudo/group_file.so" \
    "$T/usr/libexec/sudo/system_group.so"
rm -f "$T/lib/libgcc_s.so.1" "$T/lib/libgcc_s.so" \
    "$T"/usr/lib/libpsx.so* \
    "$T/usr/bin/json_reformat" "$T/usr/bin/json_verify"

sed -i 's|^\(root:[^:]*:[^:]*:[^:]*:[^:]*:[^:]*:\).*$|\1/bin/false|' "$T/etc/passwd"

mkdir -p "$T/persistent"                       # The store's mount point (git keeps
                                                # no empty directory in the
                                                # overlay).
rm -rf "$T/etc/dropbear"
ln -s ../persistent/etc/dropbear "$T/etc/dropbear"
chmod 0440 "$T/etc/sudoers.d/zesdr"

# First in mdev.conf, before its rules that end the search (the last one
# matches every device with a module alias); on a rebuild, a line of an
# earlier build with one of their matches is removed first, whatever owner
# it gave. Every UIO device is root's: the UIO driver is built into the
# kernel, its devices are there before user space, and mdev -s (which knows
# no device's path) sets this rule on them; S25sdr, after it, gives the
# gateware's register blocks to the group zesdr-server.
MDEV_RULES='spidev[0-9.]*	root:zesdr-server 660
gpiochip[0-9]*	root:zesdr-server 660
uio[0-9]*	root:root 600'
printf '%s\n' "$MDEV_RULES" > "$T/etc/mdev.conf.new"
MDEV_RULES=$MDEV_RULES awk -F '\t' '
    BEGIN { n = split(ENVIRON["MDEV_RULES"], rule, "\n"); for (i = 1; i <= n; i++) { split(rule[i], f, "\t"); ours[f[1]] } }
    !($1 in ours)' "$T/etc/mdev.conf" >> "$T/etc/mdev.conf.new" || fail "$T/etc/mdev.conf cannot be read"
mv "$T/etc/mdev.conf.new" "$T/etc/mdev.conf"

for d in syslogd klogd logger; do
    for p in sbin usr/sbin bin usr/bin; do
        [ ! -e "$T/$p/$d" ] || fail "$p/$d in the image: no logging daemons (REQ-BRD-009)"
    done
done
! grep -rqs '^[^#]*/var/log' "$T/etc" || fail "something in /etc writes /var/log (REQ-BRD-009)"
grep -qs '^root:[^:]*:.*:/bin/false$' "$T/etc/passwd" || fail "root's shell is not /bin/false"
grep -qsE '^[#@]includedir /etc/sudoers.d' "$T/etc/sudoers" || fail "sudoers does not include sudoers.d"
[ -z "$(find "$T" -name 'dropbear_*_host_key' 2>/dev/null)" ] || fail "a host key in the image"
