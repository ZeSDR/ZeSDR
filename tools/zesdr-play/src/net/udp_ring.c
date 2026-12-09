/*
 * udp_ring.c: a UDP socket received through io_uring, in plain C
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

#include "udp_ring.h"

#include <errno.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/syscall.h>
#include <unistd.h>

/* Submissions: one multishot receive needs few. */
#define UDP_RING_SUBMISSIONS 8

/* The group id of the receive area's provided buffers. */
#define UDP_RING_GROUP 1

/* The user data of the receive's cancel (the receive's own is 0), how long
 * a close waits for the receive to end, and the steps of that wait. */
#define UDP_RING_CANCEL 1
#define UDP_RING_CANCEL_MS 1000
#define UDP_RING_CANCEL_STEP_MS 10

#define NS_PER_MS 1000000LL
#define MS_PER_S 1000

/* `size` bytes of the ring `fd` at `offset`, or anonymous memory (fd -1);
 * NULL when the mapping failed. */
static void *map(size_t size, int fd, off_t offset)
{
	void *p = fd < 0 ? mmap(NULL, size, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_POPULATE,
				-1, 0)
			 : mmap(NULL, size, PROT_READ | PROT_WRITE, MAP_SHARED | MAP_POPULATE, fd, offset);

	return p == MAP_FAILED ? NULL : p;
}

/* The submission and completion rings, mapped from the kernel. */
static const char *open_rings(struct udp_ring *ring, unsigned completions)
{
	struct io_uring_params params;

	memset(&params, 0, sizeof(params));
	params.flags = IORING_SETUP_CQSIZE;
	params.cq_entries = completions;
	ring->fd = (int)syscall(__NR_io_uring_setup, UDP_RING_SUBMISSIONS, &params);
	if (ring->fd < 0)
		return "io_uring_setup";

	ring->sq_size = params.sq_off.array + params.sq_entries * sizeof(unsigned);
	ring->cq_size = params.cq_off.cqes + params.cq_entries * sizeof(struct io_uring_cqe);
	ring->sqes_size = params.sq_entries * sizeof(struct io_uring_sqe);
	ring->sq_map = map(ring->sq_size, ring->fd, IORING_OFF_SQ_RING);
	ring->cq_map = map(ring->cq_size, ring->fd, IORING_OFF_CQ_RING);
	ring->sqes = map(ring->sqes_size, ring->fd, IORING_OFF_SQES);
	if (!ring->sq_map || !ring->cq_map || !ring->sqes)
		return "mmap of the rings";

	ring->sq_tail = (unsigned *)((uint8_t *)ring->sq_map + params.sq_off.tail);
	ring->sq_mask = (unsigned *)((uint8_t *)ring->sq_map + params.sq_off.ring_mask);
	ring->sq_array = (unsigned *)((uint8_t *)ring->sq_map + params.sq_off.array);
	ring->cq_head = (unsigned *)((uint8_t *)ring->cq_map + params.cq_off.head);
	ring->cq_tail = (unsigned *)((uint8_t *)ring->cq_map + params.cq_off.tail);
	ring->cq_mask = (unsigned *)((uint8_t *)ring->cq_map + params.cq_off.ring_mask);
	ring->cqes = (struct io_uring_cqe *)((uint8_t *)ring->cq_map + params.cq_off.cqes);
	return NULL;
}

/* The receive area, and the ring that lends its buffers to the kernel. */
static const char *open_area(struct udp_ring *ring)
{
	struct io_uring_buf_reg group;
	size_t n;

	for (ring->entries = 1; ring->entries < ring->buffers; ring->entries <<= 1)
		;
	ring->provided = map(ring->entries * sizeof(struct io_uring_buf), -1, 0);
	ring->area = map(ring->buffers * ring->buffer_size, -1, 0);
	if (!ring->provided || !ring->area)
		return "mmap of the receive area";

	memset(&group, 0, sizeof(group));
	group.ring_addr = (uintptr_t)ring->provided;
	group.ring_entries = ring->entries;
	group.bgid = UDP_RING_GROUP;
	if (syscall(__NR_io_uring_register, ring->fd, IORING_REGISTER_PBUF_RING, &group, 1) < 0)
		return "io_uring_register of the receive area";

	for (n = 0; n < ring->buffers; n++) {
		struct io_uring_buf *b = &ring->provided->bufs[n];

		b->addr = (uintptr_t)(ring->area + n * ring->buffer_size);
		b->len = (uint32_t)ring->buffer_size;
		b->bid = (uint16_t)n;
	}
	__atomic_store_n(&ring->provided->tail, (uint16_t)ring->buffers, __ATOMIC_RELEASE);
	return NULL;
}

/* Whether completions are waiting to be taken. */
static int waiting(const struct udp_ring *ring)
{
	return *ring->cq_head != __atomic_load_n(ring->cq_tail, __ATOMIC_ACQUIRE);
}

/* A submission of `opcode` on the socket queued, zeroed but for those;
 * the caller fills the rest before the next wait gives it to the kernel. */
static struct io_uring_sqe *queue(struct udp_ring *ring, uint8_t opcode)
{
	unsigned tail = *ring->sq_tail, index = tail & *ring->sq_mask;
	struct io_uring_sqe *sqe = &ring->sqes[index];

	memset(sqe, 0, sizeof(*sqe));
	sqe->opcode = opcode;
	sqe->fd = ring->socket;
	ring->sq_array[index] = index;
	__atomic_store_n(ring->sq_tail, tail + 1, __ATOMIC_RELEASE);
	ring->submit++;
	return sqe;
}

/* The multishot receive queued; it goes to the kernel with the next wait. */
static void arm(struct udp_ring *ring)
{
	struct io_uring_sqe *sqe = queue(ring, IORING_OP_RECV);

	sqe->ioprio = IORING_RECV_MULTISHOT;
	sqe->flags = IOSQE_BUFFER_SELECT;
	sqe->buf_group = UDP_RING_GROUP;
}

/*
 * The receive cancelled, and the ring waited on until it has ended: until
 * the cancel's completion and one that ends each receive it cancelled are
 * taken, UDP_RING_CANCEL_MS at most. A receive the kernel still runs holds
 * the socket, which a closed ring lets go only a moment later, and the
 * socket's port with it: a take started right after on the same port would
 * be refused.
 */
static void cancel(struct udp_ring *ring)
{
	struct io_uring_sqe *sqe = queue(ring, IORING_OP_ASYNC_CANCEL);
	int cancelled = -1, ended = 0, left = UDP_RING_CANCEL_MS;

	sqe->cancel_flags = IORING_ASYNC_CANCEL_FD | IORING_ASYNC_CANCEL_ALL;
	sqe->user_data = UDP_RING_CANCEL;
	while ((cancelled < 0 || ended < cancelled) && left > 0) {
		unsigned head = *ring->cq_head;

		if (udp_ring_wait(ring, UDP_RING_CANCEL_STEP_MS) < 0)
			return;
		left -= UDP_RING_CANCEL_STEP_MS;

		/* Each completion taken: the cancel's with its count, or one
		 * of a receive that has ended. */
		for (; waiting(ring); head++) {
			const struct io_uring_cqe *cqe = &ring->cqes[head & *ring->cq_mask];

			if (cqe->user_data == UDP_RING_CANCEL)
				cancelled = cqe->res > 0 ? cqe->res : 0;
			else if (!(cqe->flags & IORING_CQE_F_MORE))
				ended++;
			__atomic_store_n(ring->cq_head, head + 1, __ATOMIC_RELEASE);
		}
	}
}

const char *udp_ring_open(struct udp_ring *ring, int socket, size_t buffers, size_t buffer_size,
			  unsigned completions)
{
	const char *failed;

	/* Nothing mapped yet: what close() finds is what open made. */
	memset(ring, 0, sizeof(*ring));
	ring->fd = -1;
	ring->socket = socket;
	ring->buffers = buffers;
	ring->buffer_size = buffer_size;
	if (!buffers || buffers > UDP_RING_BUFFERS_MAX || !buffer_size) {
		errno = EINVAL;
		return "the receive area's size";
	}

	/* The rings, the area, then the receive queued. */
	failed = open_rings(ring, completions);
	if (!failed)
		failed = open_area(ring);
	if (failed) {
		int error = errno;

		udp_ring_close(ring);
		errno = error;
		return failed;
	}
	arm(ring);
	return NULL;
}

void udp_ring_close(struct udp_ring *ring)
{
	if (ring->fd >= 0 && ring->sq_map && ring->sqes && ring->cq_map)
		cancel(ring);
	if (ring->area)
		munmap(ring->area, ring->buffers * ring->buffer_size);
	if (ring->provided)
		munmap(ring->provided, ring->entries * sizeof(struct io_uring_buf));
	if (ring->sqes)
		munmap(ring->sqes, ring->sqes_size);
	if (ring->cq_map)
		munmap(ring->cq_map, ring->cq_size);
	if (ring->sq_map)
		munmap(ring->sq_map, ring->sq_size);
	if (ring->fd >= 0)
		close(ring->fd);
	ring->area = NULL;
	ring->provided = NULL;
	ring->sqes = NULL;
	ring->cq_map = ring->sq_map = NULL;
	ring->fd = -1;
}

int udp_ring_wait(struct udp_ring *ring, int timeout_ms)
{
	struct __kernel_timespec limit;
	struct io_uring_getevents_arg arg;

	/* Completions there and nothing to submit: no system call. */
	if (waiting(ring) && !ring->submit)
		return 1;
	limit.tv_sec = timeout_ms / MS_PER_S;
	limit.tv_nsec = (long long)(timeout_ms % MS_PER_S) * NS_PER_MS;
	memset(&arg, 0, sizeof(arg));
	arg.ts = (uintptr_t)&limit;
	if (syscall(__NR_io_uring_enter, ring->fd, ring->submit, 1, IORING_ENTER_GETEVENTS | IORING_ENTER_EXT_ARG,
		    &arg, sizeof(arg)) < 0 && errno != ETIME && errno != EINTR)
		return -1;
	ring->submit = 0;
	return waiting(ring);
}

enum udp_ring_event udp_ring_next(struct udp_ring *ring, uint16_t *id, uint32_t *length)
{
	const struct io_uring_cqe *cqe;
	enum udp_ring_event event;
	unsigned head = *ring->cq_head;

	if (!waiting(ring))
		return UDP_RING_NONE;

	/* The completion: a datagram, no buffer free, or a failure. */
	cqe = &ring->cqes[head & *ring->cq_mask];
	if (cqe->flags & IORING_CQE_F_BUFFER) {
		*id = (uint16_t)(cqe->flags >> IORING_CQE_BUFFER_SHIFT);
		*length = cqe->res > 0 ? (uint32_t)cqe->res : 0;
		event = UDP_RING_DATAGRAM;
	} else if (cqe->res == -ENOBUFS) {
		event = UDP_RING_NO_BUFFER;
	} else if (cqe->res < 0) {
		errno = -cqe->res;
		event = UDP_RING_FAILED;
	} else {
		event = UDP_RING_NONE;
	}

	/* A receive that ended queued again; the completion taken. */
	if (!(cqe->flags & IORING_CQE_F_MORE))
		arm(ring);
	__atomic_store_n(ring->cq_head, head + 1, __ATOMIC_RELEASE);
	return event;
}

void udp_ring_return(struct udp_ring *ring, const uint16_t *ids, size_t count)
{
	uint16_t tail = ring->provided->tail;
	size_t i;

	for (i = 0; i < count; i++, tail++) {
		struct io_uring_buf *b = &ring->provided->bufs[tail & (ring->entries - 1)];

		b->addr = (uintptr_t)udp_ring_buffer(ring, ids[i]);
		b->len = (uint32_t)ring->buffer_size;
		b->bid = ids[i];
	}
	__atomic_store_n(&ring->provided->tail, tail, __ATOMIC_RELEASE);
}
