#
# requests.py: a request by its name, from the server's own descriptors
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
# Requests by name (REQ-RAD-012): the server's FileDescriptorSet, from its full
# hello, becomes a descriptor pool of its own, apart from the generated
# messages, so that a request the board gained since the package was
# generated is built and its reply read by name. The name is a field of
# the server's ClientMessage.request; the fields are checked by the
# message's constructor. Who may make a request is the server's to check.

from google.protobuf import descriptor_pb2, descriptor_pool
from google.protobuf.message import DecodeError
from google.protobuf.message_factory import GetMessageClass

from ._pb import zesdr_pb2 as pb

REQUESTS_ONEOF = "request"                     # ClientMessage's oneof of the requests.
REQUESTS_REPLY = "reply"                       # Response's oneof of the replies.
# The session's requests that Board.connect and board.control() make,
# which a request by name would leave without their context.
REQUESTS_SESSION = ("hello", "login", "acquire_control", "release_control")


class ZesdrError(Exception):
    """A request answered with an error: `code`, its name
    ("UNIMPLEMENTED"), `reason` for a person, `res` the negative errno, and
    `capabilities` with UNIMPLEMENTED."""

    def __init__(self, error):
        """Takes the reply's Error message."""
        self.code = pb.Error.Code.Name(error.code) if error.code in pb.Error.Code.values() else str(error.code)
        self.reason, self.res, self.capabilities = error.reason, error.res, list(error.capabilities)
        super().__init__(f"{self.code}: {self.reason}")


class Cancelled(KeyboardInterrupt):
    """A Ctrl-C that cancelled a request under way: `error`, the server's
    answer to it (a ZesdrError, CANCELLED with what the request left in
    its reason), or `reply`, the request's own reply where it answered
    before the cancel reached it; the other is None. A KeyboardInterrupt,
    so that a program that does not look for it ends as on any Ctrl-C."""

    def __init__(self, error=None, reply=None):
        """Takes the error or the reply."""
        super().__init__(error.reason if error else "the request answered before its cancel")
        self.error, self.reply = error, reply


def pool_of(descriptors):
    """A descriptor pool of the serialised FileDescriptorSet
    `descriptors`, each file added after the files it imports.
    ConnectionError for a set that does not build one: a file it imports
    missing, an import cycle, a descriptor the runtime refuses."""
    try:
        files = {f.name: f for f in descriptor_pb2.FileDescriptorSet.FromString(descriptors).file}
    except DecodeError as e:
        raise ConnectionError(f"the server's descriptors do not decode: {e}") from e
    pool, added, adding = descriptor_pool.DescriptorPool(), set(), set()

    def add(name):
        """Adds the file `name` after its imports."""
        if name in added:
            return
        if name in adding or name not in files:
            raise ConnectionError(f"the server's descriptors import {name} in a cycle or without it")
        adding.add(name)
        for dependency in files[name].dependency:
            add(dependency)
        pool.Add(files[name])
        added.add(name)

    try:
        for name in files:
            add(name)
    except (TypeError, ValueError) as e:
        raise ConnectionError(f"the server's descriptors are refused: {e}") from e
    return pool


class Requests:
    """The server's requests, built and read with its own descriptors."""

    def __init__(self, descriptors):
        """Takes the server's serialised FileDescriptorSet, `descriptors`
        (HelloReply.descriptors). ConnectionError when it does not hold
        the protocol's envelope."""
        # The envelope's two messages, by the generated messages' names.
        pool = pool_of(descriptors)
        try:
            self.client = GetMessageClass(pool.FindMessageTypeByName(pb.ClientMessage.DESCRIPTOR.full_name))
            self.response = GetMessageClass(pool.FindMessageTypeByName(pb.Response.DESCRIPTOR.full_name))
        except KeyError as e:
            raise ConnectionError(f"the server's descriptors hold no envelope: {e}") from e
        self.fields = {f.name: f for f in self.client.DESCRIPTOR.oneofs_by_name[REQUESTS_ONEOF].fields}

    def encode(self, request_id, epoch, name, fields):
        """The serialised ClientMessage of the request `name` with
        `fields` (a dict), its `request_id` and `epoch`. ValueError for a
        name the server does not have, one of the session's that the
        package makes itself, or fields its message refuses: an unknown
        one, a value of the wrong type or out of its range."""
        if name in REQUESTS_SESSION:
            raise ValueError(f"{name} is the session's own: Board.connect and board.control() make it")
        field = self.fields.get(name)
        if field is None:
            raise ValueError(f"the server has no request {name!r}")
        try:
            request = GetMessageClass(field.message_type)(**fields)
        except (TypeError, ValueError, AttributeError) as e:
            raise ValueError(f"{name}: {e}") from e
        return self.client(id=request_id, epoch=epoch, **{name: request}).SerializeToString()

    def reply(self, response, name):
        """The reply to the request `name` that `response` (a Response of
        the generated messages, its unknown fields kept) holds, read with
        the server's descriptors. ConnectionError for a reply of another
        kind, or none."""
        response = self.response.FromString(response.SerializeToString())
        if response.WhichOneof(REQUESTS_REPLY) != name:
            raise ConnectionError(f"{name} answered with {response.WhichOneof(REQUESTS_REPLY)}")
        return getattr(response, name)
