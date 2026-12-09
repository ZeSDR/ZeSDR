//
// doc.go: the package's doc comment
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

// Package regs is the gateware's register blocks that user space maps:
// the radio's lock, the address check, and the blocks as values that the
// radio's packages are given (ARCH-043, -094, -098).
//
// Its interface: Window, one block as mapped; Space, which opens a block
// where the build placed it and refuses one that is not there; Board, the
// board's Space (OpenBoard), which takes the radio's lock before anything
// else and, closed, unmaps the blocks and lets the lock go; Open,
// which opens every block of the build in a Space and returns them as
// Blocks, a field per block. csr.go is the gateware's export's, copied by
// the Makefile: per block a struct with a field per register, each a value
// with Read and Write that holds the block's window and its offset, a
// register's fields fields of it with Get and Set, a register repeated per
// slot an array of the gateware's count; and the blocks', registers' and
// build's constants. The package
// holds no state: whoever opens the blocks hands them on.
//
// It starts no goroutine. Its values are safe for any goroutine as far as
// their Space's windows are; the board's are. It uses no package of the
// module.
package regs
