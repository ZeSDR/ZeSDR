#
# .profile: zesdr's shell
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
# Its home is tmpfs (filled from /etc/skel at boot); ~/persistent is its
# tree in the flash, ~/.ssh lives there.
# A prompt in colour (the user and host green, the directory blue), TERM
# for a console that sets none, less showing colours. Over SSH, the ZeSDR
# banner (/etc/banner) and the board's name and address; the console goes
# without both (REQ-BRD-006, DC-ARCH-BOOT-011).
banner=/etc/banner
esc=$(printf '\033')
PS1='\['"$esc"'[32m\]\u@\h\['"$esc"'[0m\]:\['"$esc"'[1;34m\]\w\['"$esc"'[0m\]\$ '
export PS1
[ -n "$TERM" ] || export TERM=vt100
export LESS=-R
alias ls='ls --color=auto'

if [ -n "$SSH_CONNECTION" ]; then
    cat $banner
    ip=$(board-address)
    echo "  $(hostname).local, ${ip:-no network address yet}"
    echo
fi
unset banner esc ip
