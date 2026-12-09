//
// zesdr.js: the web root's page's script, hello on the radio server's API
//
// Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
//    developed at Bitqan Systems Design (bitqan.ae)
//         From Idea to Manufacturable Product
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
//
// It opens wss://<the page's host>/api on the subprotocol zesdr.v1.json,
// which the browser's web password logs in (ARCH-109), sends hello and
// shows its reply. The browser answers the server's pings itself, which
// keeps the connection (ARCH-107). A message's 64-bit numbers, the id
// among them, are strings in the JSON mapping.

"use strict";

// The API's path, its subprotocol and version, and the client's name.
const API_PATH = "/api";
const API_SUBPROTOCOL = "zesdr.v1.json";
const API_VERSION = 1;
const CLIENT = "index.html";

// show writes text into the element of id.
function show(id, text) {
    document.getElementById(id).textContent = text;
}

// connect opens the API, sends hello, and shows its reply or the
// connection's end.
function connect() {
    const ws = new WebSocket(`wss://${location.host}${API_PATH}`, API_SUBPROTOCOL);

    // hello, once open.
    ws.onopen = () => {
        ws.send(JSON.stringify({id: "1", hello: {api_version: API_VERSION, client: CLIENT}}));
    };

    // Its reply; events and other replies are left alone.
    ws.onmessage = (event) => {
        const message = JSON.parse(event.data);
        const reply = message.response && message.response.hello;
        if (message.id !== "1" || !reply) {
            return;
        }
        show("state", "Connected.");
        show("board", reply.board || "");
        show("server", reply.server || "");
        show("credential", reply.credential || "");
        show("capabilities", (reply.capabilities || []).join(", "));
    };

    // The end.
    ws.onclose = (event) => {
        show("state", `The connection ended (${event.code}).`);
    };
}

connect();
