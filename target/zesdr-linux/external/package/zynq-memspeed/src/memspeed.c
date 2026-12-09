/*
 * memspeed.c: how fast user space writes and reads DDR, as zynq-boot's
 * memspeed measures it in the first stage
 *
 * Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
 *    developed at Bitqan Systems Design (bitqan.ae)
 *         From Idea to Manufacturable Product
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * SPDX-License-Identifier: Apache-2.0
 */

/*
 * Usage: memspeed [MiB [rounds]], 64 MiB and 5 rounds by default, as
 * zynq-boot's (64 MiB from 0x0100_0000). The same two loops: a word
 * written with its own address over the block, then the block's words
 * summed; the best of the rounds is reported, in zynq-boot's format (MB/s
 * are 10^6 bytes per second). The block is ordinary cached memory, mapped
 * and faulted in first (MAP_POPULATE), so no page fault falls into the
 * timing: zynq-boot's "MMU and data cache on". Unlike zynq-boot, it does
 * not write the data cache back inside the write's time. Built with the
 * target's flags (-Ofast, NEON), the loops are vectorized as zynq-boot's
 * are. MiB and rounds are decimal numbers from 1, MiB at most
 * what the address space holds, rounds at most UINT_MAX; anything else is
 * the usage's error, exit status 2.
 */

#include <errno.h>
#include <inttypes.h>
#include <limits.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/mman.h>
#include <time.h>

#define MEMSPEED_MIB_SHIFT 20                   /* A MiB, in bits. */
#define MEMSPEED_DEFAULT_MIB 64                 /* zynq-boot's block, */
#define MEMSPEED_DEFAULT_ROUNDS 5               /* and its rounds. */

/* The monotonic clock's time, in ns. */
static uint64_t now_ns(void)
{
	struct timespec t;

	clock_gettime(CLOCK_MONOTONIC, &t);
	return (uint64_t)t.tv_sec * 1000000000u + (uint64_t)t.tv_nsec;
}

/* One result printed: `what` over `size` bytes in `ns`, as ms and MB/s. */
static void report(const char *what, size_t size, uint64_t ns)
{
	uint64_t us = ns / 1000u;

	printf("  %s %zu MiB: %" PRIu64 " ms, %" PRIu64 " MB/s\n",
	       what, size >> MEMSPEED_MIB_SHIFT, us / 1000u, us ? (uint64_t)size / us : 0);
}

/* `text` as a decimal number from 1 to `max` into `*value`; 0, or -1 for
 * anything else (no digits, a sign, trailing characters, too large). */
static int number(const char *text, unsigned long max, unsigned long *value)
{
	char *end;

	if (*text < '0' || *text > '9')
		return -1;
	errno = 0;
	*value = strtoul(text, &end, 10);
	return errno || *end || *value == 0 || *value > max ? -1 : 0;
}

int main(int argc, char **argv)
{
	unsigned long mib = MEMSPEED_DEFAULT_MIB, rounds = MEMSPEED_DEFAULT_ROUNDS;
	uint64_t t, write_ns = UINT64_MAX, read_ns = UINT64_MAX;
	uint32_t *start, *end, *p, sum = 0;
	size_t size;

	/* The block's size and the rounds, checked before anything is mapped:
	 * a size that would not fit the address space is refused, never
	 * wrapped. */
	if (argc > 3 || (argc > 1 && number(argv[1], SIZE_MAX >> MEMSPEED_MIB_SHIFT, &mib)) ||
		(argc > 2 && number(argv[2], UINT_MAX, &rounds))) {
		fprintf(stderr, "usage: memspeed [MiB [rounds]]\n");
		return 2;
	}
	size = (size_t)mib << MEMSPEED_MIB_SHIFT;
	start = mmap(NULL, size, PROT_READ | PROT_WRITE,
		     MAP_PRIVATE | MAP_ANONYMOUS | MAP_POPULATE, -1, 0);
	if (start == MAP_FAILED) {
		perror("memspeed: mmap");
		return 1;
	}
	end = start + size / sizeof(*start);

	for (unsigned long r = 0; r < rounds; r++) {
		t = now_ns();
		for (p = start; p < end; p++)
			*p = (uint32_t)(uintptr_t)p;
		/* The block escapes here, so the writes cannot be left out. */
		__asm__ volatile("" : : "r"(start) : "memory");
		t = now_ns() - t;
		if (t < write_ns)
			write_ns = t;

		t = now_ns();
		for (p = start; p < end; p++)
			sum += *p;
		t = now_ns() - t;
		if (t < read_ns)
			read_ns = t;
	}

	printf("memspeed, user space, best of %lu:\n", rounds);
	report("write", size, write_ns);
	report("read ", size, read_ns);
	/* The sum keeps the read loop from being optimised away. */
	if (sum == 0x12345678u)
		printf("  (sum %08" PRIx32 ")\n", sum);
	return 0;
}
