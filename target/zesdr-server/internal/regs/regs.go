//
// regs.go: the register blocks' Space and their opening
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
// The hardware's one boundary on the registers' side: the stand-in replaces
// the Space and nothing else. Open is the address check: each block is opened
// at the build's base, which a Space refuses where the device is not there
// (ARCH-043).
//

package regs

import "fmt"

// Space opens a block where the build placed it, and refuses one that is
// not there (ARCH-043).
type Space interface {
	// Open opens the block whose device is named node (its node in the
	// device tree, as /dev/zesdr names it), which the build placed at base
	// and size bytes long.
	Open(node string, base, size uint32) (Window, error)
}

// releaser is a Space that gives a window back: the board's, which
// unmaps it.
type releaser interface {
	release(w Window)
}

// Open opens every block of the build in s and returns them, a field per
// block; on an error, naming the block, it returns none, and gives back
// the windows opened before it where s takes them back.
func Open(s Space) (*Blocks, error) {
	// Every block, each window kept until all are there.
	var opened []Window
	blocks, err := openBlocks(func(node string, base, size uint32) (Window, error) {
		w, err := s.Open(node, base, size)
		if err != nil {
			return nil, fmt.Errorf("register block %s: %w", node, err)
		}
		opened = append(opened, w)
		return w, nil
	})

	// A refusal gives back what was opened.
	if r, ok := s.(releaser); ok && err != nil {
		for _, w := range opened {
			r.release(w)
		}
	}
	return blocks, err
}
