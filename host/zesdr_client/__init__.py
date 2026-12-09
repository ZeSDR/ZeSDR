#
# __init__.py: the radio server's Python client, zesdr_client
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
#
# The package's interface:
#
#     from zesdr_client import Board
#
#     with Board.connect("zesdr-8E23.local") as board:
#         with board.control() as lease:
#             lease.request("rx_set", setting="SETTING_LO", hz=1575420000)
#
# Its generated files, _pb/zesdr_pb2.py and zesdr_constants.py, are made by
# make zesdr-client; without them the import says so.

try:
    from ._pb import zesdr_pb2  # noqa: F401
    from . import zesdr_constants  # noqa: F401
except ImportError as e:
    raise ImportError(f"zesdr_client's generated files are missing ({e}): make zesdr-client") from e

from . import netcheck  # noqa: E402
from .board import Board  # noqa: E402
from .requests import Cancelled, ZesdrError  # noqa: E402
from .transport import PinError  # noqa: E402

__all__ = ["Board", "Cancelled", "PinError", "ZesdrError", "netcheck"]
