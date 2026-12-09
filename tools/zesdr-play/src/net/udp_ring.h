/*
 * udp_ring.h: a UDP socket received through io_uring, in plain C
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
 *
 * One multishot receive (IORING_OP_RECV with IORING_RECV_MULTISHOT) fills
 * the buffers of a receive area that the kernel takes from a ring of
 * provided buffers (IORING_REGISTER_PBUF_RING): nothing is copied on the
 * way and no system call is made per datagram. Each completion names the
 * buffer of its datagram; a buffer goes back to the kernel once its
 * datagram is used. When the kernel finds no buffer free, the receive
 * ends (ENOBUFS, UDP_RING_NO_BUFFER) and is armed again at once; the
 * datagrams wait in the socket's buffer until a buffer is back. io_uring
 * through the kernel's own header, without a library.
 *
 * The one receiver of the project's host side: zesdr-play's (C++,
 * receiver.h) and the network tests' udp_sink.c are built with it.
 */

#ifndef __ZESDR_PLAY_NET_UDP_RING_H__
#define __ZESDR_PLAY_NET_UDP_RING_H__

#include <linux/io_uring.h>
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* The most buffers a receive area has: their ids are 16 bits. */
#define UDP_RING_BUFFERS_MAX 32768

/* What udp_ring_next() found. */
enum udp_ring_event {
	UDP_RING_NONE,			/* no completion is there */
	UDP_RING_DATAGRAM,		/* a datagram in a buffer */
	UDP_RING_NO_BUFFER,		/* the kernel found no buffer free */
	UDP_RING_FAILED,		/* the receive failed: errno says why */
};

struct udp_ring {
	int fd;				/* the ring's, -1 when closed */
	int socket;			/* the socket received from */
	unsigned *sq_tail, *sq_mask, *sq_array;
	unsigned *cq_head, *cq_tail, *cq_mask;
	struct io_uring_sqe *sqes;
	struct io_uring_cqe *cqes;
	struct io_uring_buf_ring *provided;
	unsigned entries;		/* the provided ring's size, a power of two */
	size_t buffers;			/* buffers in the receive area */
	size_t buffer_size;		/* bytes of each */
	uint8_t *area;			/* the receive area */
	unsigned submit;		/* receives queued, not yet given to the kernel */
	void *sq_map, *cq_map;		/* the mappings, with their sizes */
	size_t sq_size, cq_size, sqes_size;
};

/*
 * Opens `ring` on the bound socket `socket`: a receive area of `buffers`
 * buffers (1 to UDP_RING_BUFFERS_MAX) of `buffer_size` bytes, a completion
 * ring of `completions` entries, and the receive queued. Returns NULL, or
 * the name of the step that failed with errno set; nothing is left open
 * then.
 */
const char *udp_ring_open(struct udp_ring *ring, int socket, size_t buffers, size_t buffer_size,
			  unsigned completions);

/* The receive cancelled and its end waited for (a second at most), so that
 * the socket no longer serves the ring when the caller closes it; then the
 * ring's mappings and its descriptor given back. The socket stays open. */
void udp_ring_close(struct udp_ring *ring);

/*
 * Waits until completions are there, `timeout_ms` at most, the queued
 * receive given to the kernel. Returns 1 when completions are there, 0
 * when none came, -1 with errno set when the wait failed; a signal ends
 * the wait early and is no failure.
 */
int udp_ring_wait(struct udp_ring *ring, int timeout_ms);

/*
 * The next completion, taken: for a datagram its buffer's id in `*id` and
 * its length in `*length`. A receive that ended is queued again.
 */
enum udp_ring_event udp_ring_next(struct udp_ring *ring, uint16_t *id, uint32_t *length);

/* The buffer of id `id`. */
static inline const uint8_t *udp_ring_buffer(const struct udp_ring *ring, uint16_t id)
{
	return ring->area + (size_t)id * ring->buffer_size;
}

/* The buffers `ids` (`count` of them) back to the kernel, behind those it
 * still has. */
void udp_ring_return(struct udp_ring *ring, const uint16_t *ids, size_t count);

#ifdef __cplusplus
}
#endif

#endif /* __ZESDR_PLAY_NET_UDP_RING_H__ */
