/*
 * fw_update.c: the boot image into its flash partition, changed blocks only;
 * a partition read out or compared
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
 * fw_update [-s] -d DEVICE [-m MOUNT] IMAGE
 * fw_update [-s] -r -d DEVICE [-m MOUNT] FILE
 * fw_update [-s] -v -d DEVICE [-m MOUNT] FILE
 * fw_update [-s] -R -d DEVICE [-m MOUNT] FILE
 *
 * Writes IMAGE (a zynq-boot flash image: bootgen.py's, starting with the
 * Zynq boot header) to the MTD partition DEVICE: a path (/dev/mtdN), or a
 * partition's name in /proc/mtd ("boot"), whose /dev/mtdN is then looked
 * up there. The partition's size and erase size are the MTD device's own
 * (MEMGETINFO): nothing about the flash's layout is built in. Block by
 * block (the flash's erase size), each block is read first: unchanged ones
 * are left alone, changed ones erased, written and read back. Past the
 * image's end the partition is made erased (0xFF), again only where it is
 * not. MOUNT (the persistent store, on the same flash controller) is
 * unmounted before and mounted again after (through /etc/fstab), so that
 * nothing else uses the flash while it is written. Refused before anything
 * is written: an image that is not a sound boot image or does not fit
 * DEVICE, a MOUNT that cannot be unmounted, and a MOUNT that a container
 * holds: a mount of MOUNT's file system in a mount namespace other than
 * fw_update's (a folder of the store bound into a container, ARCH-135),
 * which would keep it alive past the unmount; the refusal names the
 * process and the folder it holds, whose name is its container's
 * directory's on the card. -r and -v are refused alike.
 *
 * -r (--read) and -v (--verify) save and check a partition, any partition,
 * without writing it (REQ-BRD-004): DEVICE is opened read-only, and
 * MOUNT is unmounted while it is read, so that the copy of a store is
 * consistent. -r reads the whole partition into FILE, a new file of mode
 * 0600 (never one that exists; removed again when the read fails), or with
 * FILE "-" to standard output, the text for a person then on standard
 * error. -v compares FILE, or standard input with "-", with the partition,
 * past the file's end with 0xFF as a write leaves it, and names the first
 * byte that differs; exit status 1 when it differs. Refused before the
 * flash is read: a FILE of -r that exists or cannot be made, a FILE of -v
 * that cannot be read or is longer than the partition.
 *
 * -R (--restore) writes FILE, a partition as -r read it (another
 * firmware's among them), back into DEVICE as it is (REQ-BRD-014): the
 * write, its read verify and its signals as for an image, none of the
 * image's checks, as a backup need be no boot image. FILE is refused
 * unless it is exactly DEVICE's size, so that one partition's backup is
 * not written into another. MOUNT is unmounted before and not mounted
 * again: the partition holds what the backup held, which the next boot
 * mounts where it is ZeSDR's store.
 *
 * The image is checked as zynq-boot's bootgen.py writes it: the Zynq boot
 * header (width word, "XNLX", its checksum, the loader inside the file),
 * the image header table (version, the partition headers' place), every
 * partition header (its checksum, its data inside the file: a truncated
 * copy fails here), the null header that ends the list, then every
 * partition's data against its MD5 (Xilinx's checksum type 1, by an MD5 of
 * its own, RFC 1321). Then its board (REQ-BRD-014, ARCH-126): the first
 * "compatible" of the DTB at the start of linux.img against the running
 * board's, /proc/device-tree's; an image without a DTB is refused, its
 * board unknown. No option writes an image that fails a check.
 *
 * Once a block was written, the whole partition is read back and compared
 * with the image (0xFF past its end), block by block: a read verify of
 * every block, the unchanged ones included. When none differed, the first
 * pass has already read and compared them all, and the verify is skipped.
 *
 * What a person reads goes to standard error, in the project's one style of
 * a tool's terminal output (zesdr-play draws it alike):
 * labelled lines, the label cyan in a column of 11, its value bold. The
 * start: the image and its partitions as they are checked (name, flash
 * offset, length, load and entry address, destination), the partition
 * written, read or compared, the file. While a write runs, a map of the
 * blocks, one character each ('#' written green, '_' unchanged cyan, '.'
 * still to do dim, '!' failed red), in groups of 16 (1 MiB of 64 KiB
 * blocks), 32 to a row, with the progress bar below; while a pass reads,
 * the bar alone. The summary: the counts, the time (m:ss) and the outcome,
 * "Done" green or "Error" red with a "Hint" on what to do next. On a
 * terminal whose TERM is not "dumb" the map and the bar are redrawn in
 * place, every 0.5 s and at the end, the cursor moved by escape sequences
 * alone; colours (SGR, each reset after its text, no background) unless
 * NO_COLOR is set and not empty (no-color.org), the bar then in ASCII.
 * Elsewhere (a pipe, SSH without a terminal) only the start, the map once
 * at the end and the summary, plain. Standard output carries data alone:
 * the partition with -r -. Exit status 0 on success, 1 on failure (-v:
 * also when the partition differs), 2 for a wrong command line. Runs as
 * root (sudo).
 *
 * A run that is told to end leaves the flash and MOUNT in a state it
 * names (REQ-BRD-004). SIGINT, SIGHUP, SIGTERM and SIGQUIT (Ctrl-C, a
 * terminal or an SSH session that goes away, kill) are held from the
 * moment MOUNT is unmounted or -r's file is made: a write goes on to its
 * end, every block and the read verify, so that the partition holds one
 * whole image and never a part of two, and only after MOUNT is mounted
 * again and the summary is said does the run end by the signal it held,
 * so that a shell does not go on to the next command. -r and -v stop at
 * the next block as a failure, exit status 1, -r's file removed and MOUNT
 * mounted again. SIGPIPE is ignored: a
 * reader that goes away (a closed SSH connection) ends -r as a failure,
 * with MOUNT mounted again, not by a signal.
 *
 * -s (--silent), for scripts, alone or in a group of options (-sv): nothing
 * but "OK" or "FAIL" on standard output (on standard error when -r writes
 * the partition there), the exit status as above; no map, no message.
 */

#define _GNU_SOURCE
#include <ctype.h>
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <getopt.h>
#include <inttypes.h>
#include <signal.h>
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mount.h>
#include <sys/stat.h>
#include <sys/sysmacros.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

#include <mtd/mtd-user.h>

#define MTD_LIST          "/proc/mtd"   /* The flash partitions by name, */
#define MTD_DEVICES       "/dev"        /* and where their devices are. */
#define PROC_DIR          "/proc"       /* The processes: their mounts. */
#define BOARD_COMPATIBLE  "/proc/device-tree/compatible"  /* The running board's. */

#define READ_STEP_SIZE    65536u        /* A file's or a stream's first buffer. */
#define BOOT_WIDTH_OFFSET 0x20          /* Zynq boot header: width detection, */
#define BOOT_WIDTH_WORD   0xAA995566u
#define BOOT_ID_OFFSET    0x24          /* then the image identification. */
#define BOOT_SOURCE       0x30          /* The loader: its offset, */
#define BOOT_LENGTH       0x34          /* its length, */
#define BOOT_CHECKSUM     0x48          /* the header's checksum, of the */
#define BOOT_CHECKSUM_WORDS 10          /* words from 0x20 to 0x44. */
#define BOOT_IHT          0x98          /* The image header table's offset, */
#define BOOT_PHT          0x9C          /* the partition headers'. */
#define BOOT_HEADER_SIZE  0x8C0         /* The header with its register list. */
#define IHT_VERSION       0x01020000u   /* The image header table: its version, */
#define IHT_COUNT         0x04          /* the number of partition headers, */
#define IHT_PHT           0x08          /* their place in words, */
#define IHT_SIZE          20            /* and what of it is read. */
#define HEADER_SIZE       0x40          /* A partition or image header. */
#define PH_LENGTH         0x08          /* A partition header: its data's words, */
#define PH_LOAD           0x0C          /* its load address, */
#define PH_ENTRY          0x10          /* its entry, */
#define PH_OFFSET         0x14          /* its data's place in words, */
#define PH_ATTRIBUTES     0x18          /* its attributes (the destination), */
#define PH_MD5            0x20          /* its data's MD5's place in words, */
#define PH_IMAGE_HEADER   0x24          /* its image header's place in words, */
#define PH_CHECKSUM       0x3C          /* its checksum, of the */
#define PH_CHECKSUM_WORDS 15            /* words in front of it. */
#define PH_DEST(attr)     (((attr) >> 4) & 7)       /* The destination, */
#define PH_SUM_TYPE(attr) (((attr) >> 12) & 7)      /* the data's checksum's type: */
#define DEST_PS           1
#define DEST_PL           2
#define SUM_MD5           1             /* MD5, Xilinx's type 1. */
#define MD5_SIZE          16            /* RFC 1321's digest, */
#define MD5_BLOCK         64            /* its block, */
#define MD5_LENGTH_AT     56            /* and the message's length in bits in the last. */
#define COMPATIBLE_SIZE   128           /* A first compatible, its NUL included. */
#define FDT_MAGIC         0xD00DFEEDu   /* A DTB (the Devicetree Specification 5): */
#define FDT_HEADER_SIZE   40            /* its header, big-endian words: */
#define FDT_OFF_STRUCT    8             /* the structure block's place, */
#define FDT_OFF_STRINGS   12            /* the strings block's, */
#define FDT_SIZE_STRINGS  32            /* their sizes, */
#define FDT_SIZE_STRUCT   36
#define FDT_BEGIN_NODE    1             /* The structure's tokens. */
#define FDT_END_NODE      2
#define FDT_PROP          3
#define FDT_NOP           4
#define MAP_ROW           32            /* Blocks per row of the map, */
#define MAP_GROUP         16            /* per group within a row. */

#define EXIT_USAGE        2             /* A wrong command line. */

/* The project's text UI (the tools' one style; zesdr-play's
 * status.cc draws it alike): a label's column, the bar's cells, the redraw's
 * period; SGR codes, each reset after its text; the cursor moved by escape
 * sequences alone, never by a carriage return, which a terminal set to
 * OCRNL turns into a new line. */
#define UI_LABEL_WIDTH    11
#define UI_BAR_CELLS      40
#define UI_REDRAW_SECONDS 0.5
#define UI_BOLD           "\033[1m"
#define UI_DIM            "\033[90m"
#define UI_CYAN           "\033[36m"
#define UI_GREEN          "\033[1;32m"
#define UI_RED            "\033[1;31m"
#define UI_RESET          "\033[0m"
#define UI_LINES_UP       "\033[%uF"    /* The start of the line n above. */
#define UI_LINE_START     "\033[G"
#define UI_CLEAR_LINE     "\033[2K"
#define UI_FULL           "█"      /* The bar: a full cell, */
#define UI_TRACK          "░"      /* the track. */

/* The hints that follow a failure: what to do next. */
#define HINT_USAGE   "fw_update -h shows the usage"
#define HINT_SUDO    "run it as root: sudo fw_update ..."
#define HINT_COPY    "copy the image to the board again and compare " \
		     "sha256sum on both sides"
#define HINT_IMAGE   "IMAGE is the whole image bootgen builds " \
		     "(build/<board>/boot.bin), not the loader's own " \
		     "(build/<board>/boot/boot.bin) or one partition of it"
#define HINT_BOARD   "build the image for this board (make image BOARD=<board>); " \
		     "an image of another board is never written"
#define HINT_JTAG    "an image without Linux is written over JTAG, not by fw_update"
#define HINT_MTD     "cat /proc/mtd lists the flash partitions; the image " \
		     "goes into \"boot\""
#define HINT_PARTIAL "the partition does not hold the image and the board may not " \
		     "boot from it: do not reboot or power off; run fw_update again"
#define HINT_MISSING "copy it to the board first: " \
		     "scp build/<board>/boot.bin zesdr@zesdr-XXXX.local:"
#define HINT_MOUNT   "mount it by hand (sudo mount MOUNT) or reboot"
#define HINT_HELD    "stop the card's containers first, the card kept " \
		     "(sudo zesdr-launch autoexec stop; sudo zesdr-launch stop --all), " \
		     "or eject it (sudo zesdr-launch eject); nothing has been written"
#define HINT_EXISTS  "name a new file: a backup is never overwritten"
#define HINT_READ    "the flash has not been written: try again"
#define HINT_SIZE    "FILE is a whole partition as fw_update -r read it: " \
	"cat /proc/mtd gives each partition's size"
#define HINT_DIFFERS "nothing has been written: read a backup again (-r), " \
		     "or write an image (without -v)"

struct device {
	int fd;
	uint32_t size, erase_size;
};

/* What the command line asks for: an image written (the default), or a
 * partition read into a file (-r) or compared with one (-v). */
enum mode { MODE_WRITE, MODE_READ, MODE_VERIFY, MODE_RESTORE };

struct command {
	enum mode mode;
	int silent;                     /* -s was given. */
	const char *device, *mount;
	const char *file;               /* IMAGE, or FILE ("-": a stream). */
};

/* The signals that tell a run to end: Ctrl-C, a terminal or an SSH session
 * that goes away, kill, Ctrl-\. */
static const int end_signals[] = { SIGINT, SIGHUP, SIGTERM, SIGQUIT };
#define END_SIGNALS (sizeof(end_signals) / sizeof(end_signals[0]))

static volatile sig_atomic_t held;      /* The first of them that came, held. */
static int silent;              /* -s: only OK or FAIL, on `result`. */
static FILE *result;            /* Standard output, kept aside by -s. */
static int live;                /* Standard error redraws in place. */
static int colour;              /* Standard error takes colours. */

/* `code` when standard error takes colours, else nothing. */
static const char *sgr(const char *code)
{
	return colour ? code : "";
}

/* A line of a labelled block on standard error: the label cyan in its
 * column (an empty one continues the line above), the value in `code`. */
static void labelled(const char *label, const char *code, const char *format, ...)
{
	va_list ap;

	fprintf(stderr, "%s%-*s%s %s", sgr(UI_CYAN), UI_LABEL_WIDTH, label, sgr(UI_RESET),
		sgr(code));
	va_start(ap, format);
	vfprintf(stderr, format, ap);
	va_end(ap);
	fprintf(stderr, "%s\n", sgr(UI_RESET));
}

/* `bytes` in MiB: "5.6 MiB". */
static const char *mib(uint64_t bytes, char *text, size_t size)
{
	snprintf(text, size, "%.1f MiB", bytes / 1048576.0);
	return text;
}

/* A length of time as m:ss. */
static const char *minutes(double seconds, char *text, size_t size)
{
	unsigned s = (unsigned)(seconds + 0.5);

	snprintf(text, size, "%u:%02u", s / 60, s % 60);
	return text;
}

/* A failure on standard error: the sentence, then its hint. Returns
 * `status`, the exit status. */
static int fail(int status, const char *hint, const char *format, ...)
{
	char message[512];
	va_list ap;

	if (silent) {
		fputs("FAIL\n", result);
		fflush(result);
		return status;
	}
	va_start(ap, format);
	vsnprintf(message, sizeof(message), format, ap);
	va_end(ap);
	labelled("Error", UI_RED, "%s", message);
	if (hint)
		labelled("Hint", UI_BOLD, "%s", hint);
	return status;
}

/* `fd` read to its end, a file or a pipe, but no more than `max` bytes:
 * a reader that needs to know whether there is more asks for one byte
 * beyond what it takes. The data, its length in `*length`; NULL with a
 * negative errno in `*res` when it cannot be read. */
static uint8_t *read_all(int fd, size_t max, size_t *length, int *res)
{
	size_t size = READ_STEP_SIZE, n = 0;
	uint8_t *data = malloc(size), *more;
	ssize_t got = 1;

	/* Read until the end or `max`, the buffer doubled whenever full. */
	while (data && got > 0 && n < max) {
		if (n == size) {
			more = realloc(data, size * 2);
			if (!more)
				break;
			data = more;
			size *= 2;
		}
		got = read(fd, data + n, size - n < max - n ? size - n : max - n);
		if (got < 0 && errno == EINTR)
			got = 1;
		else if (got > 0)
			n += got;
	}
	if (!data || got < 0 || (got > 0 && n < max)) {
		*res = !data || got > 0 ? -ENOMEM : -errno;
		free(data);
		return NULL;
	}
	*length = n;
	return data;
}

/* `n` bytes of `data` written to `fd`, across short writes: 0, or a
 * negative errno. */
static int write_all(int fd, const uint8_t *data, size_t n)
{
	while (n) {
		ssize_t done = write(fd, data, n);

		if (done < 0 && errno == EINTR)
			continue;
		if (done < 0)
			return -errno;
		data += done;
		n -= done;
	}
	return 0;
}

/* The little-endian 32-bit word at `offset` of `data`. */
static uint32_t word(const uint8_t *data, size_t offset)
{
	uint32_t w;

	memcpy(&w, data + offset, 4);
	return w;
}

/* The inverted sum of `count` words, as the boot header's and the
 * partition headers' checksums. */
static uint32_t checksum(const uint8_t *data, size_t offset, unsigned count)
{
	uint32_t sum = 0;

	for (unsigned k = 0; k < count; k++)
		sum += word(data, offset + 4 * k);
	return ~sum;
}

/* A partition's name from its image header at `ih`: 4-byte groups, each
 * reversed; empty where the header is not inside the image. */
static void image_name(const uint8_t *data, size_t length, uint64_t ih, char *name, size_t size)
{
	size_t n = 0;

	for (uint64_t at = ih + 16; at + 4 <= length && at < ih + HEADER_SIZE; at += 4)
		for (int k = 3; k >= 0 && n + 1 < size; k--) {
			if (!data[at + k]) {
				name[n] = '\0';
				return;
			}
			name[n++] = data[at + k];
		}
	name[n] = '\0';
}

/* A big-endian word of a DTB. */
static uint32_t be32(const uint8_t *p)
{
	return (uint32_t)p[0] << 24 | (uint32_t)p[1] << 16 | (uint32_t)p[2] << 8 | p[3];
}

/* RFC 1321's MD5: the 64 constants (the integer parts of 2^32 |sin(i)|)
 * and the rotations of its four rounds. */
static const uint32_t MD5_SINES[64] = {
	0xd76aa478, 0xe8c7b756, 0x242070db, 0xc1bdceee, 0xf57c0faf, 0x4787c62a, 0xa8304613, 0xfd469501,
	0x698098d8, 0x8b44f7af, 0xffff5bb1, 0x895cd7be, 0x6b901122, 0xfd987193, 0xa679438e, 0x49b40821,
	0xf61e2562, 0xc040b340, 0x265e5a51, 0xe9b6c7aa, 0xd62f105d, 0x02441453, 0xd8a1e681, 0xe7d3fbc8,
	0x21e1cde6, 0xc33707d6, 0xf4d50d87, 0x455a14ed, 0xa9e3e905, 0xfcefa3f8, 0x676f02d9, 0x8d2a4c8a,
	0xfffa3942, 0x8771f681, 0x6d9d6122, 0xfde5380c, 0xa4beea44, 0x4bdecfa9, 0xf6bb4b60, 0xbebfbc70,
	0x289b7ec6, 0xeaa127fa, 0xd4ef3085, 0x04881d05, 0xd9d4d039, 0xe6db99e5, 0x1fa27cf8, 0xc4ac5665,
	0xf4292244, 0x432aff97, 0xab9423a7, 0xfc93a039, 0x655b59c3, 0x8f0ccc92, 0xffeff47d, 0x85845dd1,
	0x6fa87e4f, 0xfe2ce6e0, 0xa3014314, 0x4e0811a1, 0xf7537e82, 0xbd3af235, 0x2ad7d2bb, 0xeb86d391,
};
static const uint8_t MD5_SHIFTS[16] = { 7, 12, 17, 22, 5, 9, 14, 20, 4, 11, 16, 23, 6, 10, 15, 21 };

/* One 64-byte block into the state h. */
static void md5_block(uint32_t h[4], const uint8_t *p)
{
	uint32_t w[16], a = h[0], b = h[1], c = h[2], d = h[3], f, g, sum;

	for (unsigned i = 0; i < 16; i++)
		w[i] = word(p, 4 * i);
	for (unsigned i = 0; i < 64; i++) {
		/* The round's function and the word it takes. */
		if (i < 16) {
			f = (b & c) | (~b & d);
			g = i;
		} else if (i < 32) {
			f = (d & b) | (~d & c);
			g = (5 * i + 1) % 16;
		} else if (i < 48) {
			f = b ^ c ^ d;
			g = (3 * i + 5) % 16;
		} else {
			f = c ^ (b | ~d);
			g = (7 * i) % 16;
		}
		sum = a + f + MD5_SINES[i] + w[g];
		a = d;
		d = c;
		c = b;
		b += sum << MD5_SHIFTS[i / 16 * 4 + i % 4] | sum >> (32 - MD5_SHIFTS[i / 16 * 4 + i % 4]);
	}
	h[0] += a;
	h[1] += b;
	h[2] += c;
	h[3] += d;
}

/* The MD5 of `size` bytes into out (RFC 1321): the whole blocks, then the
 * last bytes with 0x80, zeros and the length in bits, in one block or
 * two. */
static void md5(const uint8_t *data, uint64_t size, uint8_t out[MD5_SIZE])
{
	uint32_t h[4] = { 0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476 };
	uint8_t tail[2 * MD5_BLOCK] = { 0 };
	uint64_t whole = size / MD5_BLOCK * MD5_BLOCK, bits = size * 8;
	size_t rest = (size_t)(size - whole), last;

	for (uint64_t at = 0; at < whole; at += MD5_BLOCK)
		md5_block(h, data + at);
	memcpy(tail, data + whole, rest);
	tail[rest] = 0x80;
	last = rest < MD5_LENGTH_AT ? MD5_BLOCK : 2 * MD5_BLOCK;
	for (unsigned k = 0; k < 8; k++)
		tail[last - 8 + k] = (uint8_t)(bits >> (8 * k));
	md5_block(h, tail);
	if (last > MD5_BLOCK)
		md5_block(h, tail + MD5_BLOCK);
	for (unsigned k = 0; k < MD5_SIZE; k++)
		out[k] = (uint8_t)(h[k / 4] >> (8 * (k % 4)));
}

/* A partition's data, `size` bytes at `start`, against the MD5 its header
 * at `at` names (Xilinx's checksum type 1, bootgen's), the MD5 inside the
 * file. 0, or -EINVAL with `why` and `hint` set. */
static int check_md5(const uint8_t *d, size_t length, uint64_t at, uint64_t start, uint64_t size,
		     const char *name, const char **why, const char **hint)
{
	static char text[128];
	uint64_t sum = (uint64_t)word(d, at + PH_MD5) * 4;
	uint8_t computed[MD5_SIZE];

	*why = text;
	*hint = HINT_IMAGE;
	if (PH_SUM_TYPE(word(d, at + PH_ATTRIBUTES)) != SUM_MD5 || sum + MD5_SIZE > length) {
		snprintf(text, sizeof(text), "has no MD5 of %s's data: not an image this bootgen made",
			 name[0] ? name : "a partition");
		return -EINVAL;
	}
	md5(d + start, size, computed);
	*hint = HINT_COPY;
	snprintf(text, sizeof(text), "is damaged: %s's data does not match its MD5",
		 name[0] ? name : "a partition");
	return memcmp(computed, d + sum, MD5_SIZE) ? -EINVAL : 0;
}

/* The image checked as bootgen.py writes it, its partitions listed on
 * standard error, and linux.img's place (the PS's partition with a load
 * address; 0 and 0 for none) into `linux_start` and `linux_size`. Every
 * offset and length the image names is a sum of 64 bits, compared with the
 * image's length before anything is read there: none wraps, in the board's
 * 32 bits either. 0, or -EINVAL with `why` (what is wrong) and `hint` (what
 * to do) set. */
static int check_image(const uint8_t *d, size_t length, uint64_t *linux_start,
		       uint64_t *linux_size, const char **why, const char **hint)
{
	static const char *const dest[] = { "-", "PS", "PL" };
	uint64_t iht, pht, at, start, size;
	uint32_t count, attributes;

	/* The boot header, and the loader inside the file. */
	*hint = HINT_IMAGE;
	*why = "is too short for a boot header: not a boot image";
	if (length < BOOT_HEADER_SIZE)
		return -EINVAL;
	*why = "has no Zynq boot header (0xAA995566, \"XNLX\" at 0x20): not a boot image";
	if (word(d, BOOT_WIDTH_OFFSET) != BOOT_WIDTH_WORD || memcmp(d + BOOT_ID_OFFSET, "XNLX", 4))
		return -EINVAL;
	*hint = HINT_COPY;
	*why = "is damaged: the boot header's checksum is wrong";
	if (word(d, BOOT_CHECKSUM) != checksum(d, BOOT_WIDTH_OFFSET, BOOT_CHECKSUM_WORDS))
		return -EINVAL;
	*why = "is cut short: the loader reaches beyond the file (a truncated copy?)";
	if ((uint64_t)word(d, BOOT_SOURCE) + word(d, BOOT_LENGTH) > length)
		return -EINVAL;

	/* The image header table and the partition headers' place, then
	 * their count: one more than `count` headers fit behind `pht`. */
	iht = word(d, BOOT_IHT);
	pht = word(d, BOOT_PHT);
	*hint = HINT_IMAGE;
	*why = "is the loader alone: no image header table, so no bitstream and no Linux";
	if (!iht || !pht || iht + IHT_SIZE > length || pht + HEADER_SIZE > length)
		return -EINVAL;
	count = word(d, iht + IHT_COUNT);
	*hint = HINT_COPY;
	*why = "is damaged: its image header table is not bootgen's";
	if (word(d, iht) != IHT_VERSION || (uint64_t)word(d, iht + IHT_PHT) * 4 != pht || !count ||
	    count >= (length - pht) / HEADER_SIZE)
		return -EINVAL;

	/* Every partition header, and its data inside the file; linux.img's
	 * place noted. */
	*linux_start = *linux_size = 0;
	for (uint32_t k = 0; k < count; k++) {
		char name[48];

		at = pht + (uint64_t)k * HEADER_SIZE;
		*why = "is damaged: a partition header's checksum is wrong";
		if (word(d, at + PH_CHECKSUM) != checksum(d, at, PH_CHECKSUM_WORDS))
			return -EINVAL;
		image_name(d, length, (uint64_t)word(d, at + PH_IMAGE_HEADER) * 4, name, sizeof(name));
		start = (uint64_t)word(d, at + PH_OFFSET) * 4;
		size = (uint64_t)word(d, at + PH_LENGTH) * 4;
		attributes = word(d, at + PH_ATTRIBUTES);
		labelled(k ? "" : "Partitions", UI_BOLD,
			 "%-12s offset 0x%08" PRIx64 "  length 0x%08" PRIx64
			 "  load 0x%08x  entry 0x%08x  %s", name[0] ? name : "?", start, size,
			 word(d, at + PH_LOAD), word(d, at + PH_ENTRY),
			 PH_DEST(attributes) <= DEST_PL ? dest[PH_DEST(attributes)] : "?");
		*why = "is cut short: a partition reaches beyond the file (a truncated copy?)";
		if (start + size > length)
			return -EINVAL;
		if (PH_DEST(attributes) == DEST_PS && word(d, at + PH_LOAD)) {
			*linux_start = start;
			*linux_size = size;
		}
	}

	/* The null header that ends the list. */
	at = pht + (uint64_t)count * HEADER_SIZE;
	*why = "is damaged: the partition list does not end with a null header";
	for (unsigned k = 0; k < PH_CHECKSUM_WORDS; k++)
		if (word(d, at + 4 * k))
			return -EINVAL;
	if (word(d, at + PH_CHECKSUM) != checksum(d, at, PH_CHECKSUM_WORDS))
		return -EINVAL;

	/* Every partition's data against its MD5, the tables whole first: a
	 * truncated copy is named as one. */
	for (uint32_t k = 0; k < count; k++) {
		char name[48];

		at = pht + (uint64_t)k * HEADER_SIZE;
		image_name(d, length, (uint64_t)word(d, at + PH_IMAGE_HEADER) * 4, name, sizeof(name));
		if (check_md5(d, length, at, (uint64_t)word(d, at + PH_OFFSET) * 4,
			      (uint64_t)word(d, at + PH_LENGTH) * 4, name, why, hint))
			return -EINVAL;
	}
	return 0;
}

/* The first "compatible" of the root node of the DTB of `size` bytes at
 * `fdt` into out (COMPATIBLE_SIZE): 0, or -EINVAL for no DTB, a DTB
 * broken, or no compatible. Every place the DTB names is checked against
 * `size` before it is read. */
static int fdt_compatible(const uint8_t *fdt, uint64_t size, char *out)
{
	uint64_t at, end, strings, strings_end, len, name;
	uint32_t token;
	int depth = 0;

	if (size < FDT_HEADER_SIZE || be32(fdt) != FDT_MAGIC)
		return -EINVAL;
	at = be32(fdt + FDT_OFF_STRUCT);
	end = at + be32(fdt + FDT_SIZE_STRUCT);
	strings = be32(fdt + FDT_OFF_STRINGS);
	strings_end = strings + be32(fdt + FDT_SIZE_STRINGS);
	if (end > size || strings_end > size)
		return -EINVAL;

	/* The root node's properties, before its first child. */
	while (at + 4 <= end) {
		token = be32(fdt + at);
		at += 4;
		if (token == FDT_NOP)
			continue;
		if (token == FDT_BEGIN_NODE) {
			if (++depth > 1)
				break;
			while (at < end && fdt[at])
				at++;
			at = (at + 4) & ~(uint64_t)3;           /* Past the name's NUL, aligned. */
			continue;
		}
		if (token != FDT_PROP || depth != 1 || at + 8 > end)
			break;
		len = be32(fdt + at);
		name = strings + be32(fdt + at + 4);
		at += 8;
		if (at + len > end || name >= strings_end)
			break;
		if (strnlen((const char *)fdt + name, strings_end - name) == strlen("compatible") &&
		    !memcmp(fdt + name, "compatible", strlen("compatible")) && len) {
			size_t n = strnlen((const char *)fdt + at, len);

			if (n == 0 || n >= COMPATIBLE_SIZE)
				return -EINVAL;
			memcpy(out, fdt + at, n);
			out[n] = '\0';
			return 0;
		}
		at = (at + len + 3) & ~(uint64_t)3;
	}
	return -EINVAL;
}

/* The image's board against the running board (REQ-BRD-014, ARCH-126):
 * the first compatible of the DTB at the start of linux.img, `size` bytes
 * at `fdt`, which check_image found inside the file, against
 * /proc/device-tree's first. 0, or -EINVAL with `why` and `hint` set. */
static int check_board(const uint8_t *fdt, uint64_t size, const char **why, const char **hint)
{
	static char text[2 * COMPATIBLE_SIZE + 64];
	char image[COMPATIBLE_SIZE] = "", board[COMPATIBLE_SIZE] = "";
	FILE *f;
	size_t n;

	*why = "holds no Linux, so its board cannot be shown (no DTB in linux.img)";
	*hint = HINT_JTAG;
	if (!size || fdt_compatible(fdt, size, image))
		return -EINVAL;

	/* The running board's first compatible. */
	*why = "cannot be checked: the running board's " BOARD_COMPATIBLE " is unreadable";
	*hint = NULL;
	f = fopen(BOARD_COMPATIBLE, "r");
	n = f ? fread(board, 1, sizeof(board) - 1, f) : 0;
	if (f)
		fclose(f);
	board[n] = '\0';
	if (!board[0])
		return -EINVAL;
	labelled("Board", UI_BOLD, "%s", board);
	if (!strcmp(image, board))
		return 0;
	snprintf(text, sizeof(text), "is for %s, not for this board, %s", image, board);
	*why = text;
	*hint = HINT_BOARD;
	return -EINVAL;
}

/* A block's colour in the map. */
static const char *block_colour(char state)
{
	return sgr(state == '#' ? UI_GREEN : state == '_' ? UI_CYAN : state == '!' ? UI_RED
		   : UI_DIM);
}

/* The progress bar, without its line's end: two spaces, UI_BAR_CELLS cells
 * (with colour full cells cyan, the cell in progress in eighths, a dim
 * track; plain [###---]), the share bold, `done` of `total` blocks and the
 * time it took. */
static void progress_bar(uint32_t done, uint32_t total, double seconds)
{
	static const char *const eighths[] = { "", "▏", "▎", "▍", "▌",
					       "▋", "▊", "▉" };
	uint32_t parts = total ? (uint64_t)done * UI_BAR_CELLS * 8 / total : UI_BAR_CELLS * 8;
	uint32_t cells = parts / 8, k;
	char time[16];

	/* The cells: ASCII without colour, blocks and eighths with it. */
	if (!colour) {
		fputs("  [", stderr);
		for (k = 0; k < UI_BAR_CELLS; k++)
			fputc(k < cells ? '#' : '-', stderr);
		fputc(']', stderr);
	} else {
		fputs("  " UI_CYAN, stderr);
		for (k = 0; k < cells; k++)
			fputs(UI_FULL, stderr);
		if (cells < UI_BAR_CELLS && parts % 8) {
			fputs(eighths[parts % 8], stderr);
			cells++;
		}
		fputs(UI_DIM, stderr);
		for (; cells < UI_BAR_CELLS; cells++)
			fputs(UI_TRACK, stderr);
		fputs(UI_RESET, stderr);
	}

	/* The figures behind it. */
	fprintf(stderr, " %s%4u %%%s  %u%s of %s%u blocks  %s", sgr(UI_BOLD),
		total ? (unsigned)((uint64_t)done * 100 / total) : 100, sgr(UI_RESET), done,
		sgr(UI_DIM), sgr(UI_RESET), total, minutes(seconds, time, sizeof(time)));
}

/* `n` blocks of the map in groups of MAP_GROUP, each run of equal blocks
 * in its colour. */
static void map_row(const char *state, uint32_t n)
{
	for (uint32_t k = 0, j; k < n; k = j) {
		uint32_t group_end = (k / MAP_GROUP + 1) * MAP_GROUP;

		if (k && k % MAP_GROUP == 0)
			fputs("  ", stderr);
		for (j = k; j < n && j < group_end && state[j] == state[k]; j++)
			;
		fprintf(stderr, "%s%.*s%s", block_colour(state[k]), (int)(j - k), state + k,
			sgr(UI_RESET));
	}
}

/* The block map on standard error: rows of MAP_ROW blocks, each after its
 * flash offset, then the progress bar of the `done` blocks. Live, each line
 * is cleared first, and `redraw` moves back over the map drawn before. */
static void block_map(const char *state, uint32_t blocks, uint32_t erase_size, uint32_t done,
		      double seconds, int redraw)
{
	uint32_t rows = (blocks + MAP_ROW - 1) / MAP_ROW;
	const char *clear = live ? UI_CLEAR_LINE : "";

	if (live && redraw)
		fprintf(stderr, UI_LINES_UP, rows + 1);
	for (uint32_t r = 0; r < rows; r++) {
		uint32_t n = blocks - r * MAP_ROW < MAP_ROW ? blocks - r * MAP_ROW : MAP_ROW;

		fprintf(stderr, "%s  %s0x%06x%s  ", clear, sgr(UI_DIM), r * MAP_ROW * erase_size,
			sgr(UI_RESET));
		map_row(state + r * MAP_ROW, n);
		fputc('\n', stderr);
	}
	fputs(clear, stderr);
	progress_bar(done, blocks, seconds);
	fputc('\n', stderr);
	fflush(stderr);
}

/* A pass's progress bar on a terminal, drawn over itself; `final` ends
 * its line. Nothing elsewhere: the summary says how it ended. */
static void pass_bar(uint32_t done, uint32_t blocks, double seconds, int final)
{
	if (!live)
		return;
	fputs(UI_LINE_START UI_CLEAR_LINE, stderr);
	progress_bar(done, blocks, seconds);
	if (final)
		fputc('\n', stderr);
	fflush(stderr);
}

/* Whether a live display is due again: UI_REDRAW_SECONDS after the last,
 * whose time `*last` keeps. */
static int due(double *last, double now)
{
	if (now - *last < UI_REDRAW_SECONDS)
		return 0;
	*last = now;
	return 1;
}

/* The seconds since `t0`, on the monotonic clock. */
static double since(const struct timespec *t0)
{
	struct timespec t;

	clock_gettime(CLOCK_MONOTONIC, &t);
	return (t.tv_sec - t0->tv_sec) + (t.tv_nsec - t0->tv_nsec) / 1e9;
}

/* DEVICE as a path: itself if it has a '/', else the /dev/mtdN of the
 * partition of that name in /proc/mtd ("mtdN: size erasesize \"name\"").
 * 0, or -ENODEV when no partition has the name, -errno when the list
 * cannot be read. */
static int device_path(const char *device, char *path, size_t size)
{
	char line[256], dev[32], name[128];
	FILE *f;
	int res = -ENODEV;

	if (strchr(device, '/')) {
		snprintf(path, size, "%s", device);
		return 0;
	}
	f = fopen(MTD_LIST, "r");
	if (!f)
		return -errno;
	while (res && fgets(line, sizeof(line), f))
		if (sscanf(line, "%31[^:]: %*x %*x \"%127[^\"]\"", dev, name) == 2 &&
		    !strcmp(name, device)) {
			snprintf(path, size, MTD_DEVICES "/%s", dev);
			res = 0;
		}
	fclose(f);
	return res;
}

/* `path` opened with `flags` (O_RDONLY for -r and -v, which so cannot
 * write the flash); its size and erase size into `dev`. 0, -ENOTTY for
 * what is no MTD device of whole erase blocks, or a negative errno. */
static int open_device(const char *path, int flags, struct device *dev)
{
	struct mtd_info_user info;

	dev->fd = open(path, flags | O_CLOEXEC);
	if (dev->fd < 0)
		return -errno;
	if (ioctl(dev->fd, MEMGETINFO, &info) < 0 || !info.erasesize || info.size % info.erasesize)
		return -ENOTTY;
	dev->size = info.size;
	dev->erase_size = info.erasesize;
	return 0;
}

/* Block `offset` of DEVICE erased: 0, or a negative errno. */
static int erase_block(struct device *dev, uint32_t offset)
{
	struct erase_info_user erase = { .start = offset, .length = dev->erase_size };

	return ioctl(dev->fd, MEMERASE, &erase) < 0 ? -errno : 0;
}

/* Block `offset` of DEVICE into `buf`: 0, or a negative errno. */
static int read_block(struct device *dev, uint32_t offset, uint8_t *buf)
{
	ssize_t got = pread(dev->fd, buf, dev->erase_size, offset);

	return got == (ssize_t)dev->erase_size ? 0 : got < 0 ? -errno : -EIO;
}

/* Whether every byte of `data`, `length` long, is erased (0xFF). */
static int all_erased(const uint8_t *data, uint32_t length)
{
	for (uint32_t k = 0; k < length; k++)
		if (data[k] != 0xFF)
			return 0;
	return 1;
}

/* Block `offset` made `want`: read, and if different erased, written and
 * read back. 1 when rewritten, 0 when unchanged, or a negative errno. */
static int update_block(struct device *dev, uint32_t offset, const uint8_t *want,
			uint8_t *have)
{
	uint32_t n = dev->erase_size;
	int ret = read_block(dev, offset, have);

	if (ret)
		return ret;
	if (!memcmp(have, want, n))
		return 0;
	ret = erase_block(dev, offset);
	if (ret)
		return ret;
	if (!all_erased(want, n)) {
		ssize_t done = pwrite(dev->fd, want, n, offset);

		if (done != (ssize_t)n)
			return done < 0 ? -errno : -EIO;
	}
	ret = read_block(dev, offset, have);
	if (ret)
		return ret;
	return memcmp(have, want, n) ? -EIO : 1;
}

/* `mount DIR`, as /etc/fstab has it. The child ignores the end signals,
 * which fw_update holds but an exec would set back to their default: a
 * Ctrl-C to the terminal's group meanwhile does not leave MOUNT
 * unmounted. */
static int mount_again(const char *dir)
{
	int status;
	pid_t pid = fork();

	if (pid < 0)
		return -errno;
	if (pid == 0) {
		for (size_t k = 0; k < END_SIGNALS; k++)
			signal(end_signals[k], SIG_IGN);
		execlp("mount", "mount", dir, (char *)NULL);
		_exit(127);
	}
	if (waitpid(pid, &status, 0) < 0)
		return -errno;
	return WIFEXITED(status) && WEXITSTATUS(status) == 0 ? 0 : -EIO;
}

/* Block `offset` as the image wants it: its bytes, 0xFF past its end. */
static void expected_block(uint8_t *want, const uint8_t *image, size_t length, uint32_t offset,
			   uint32_t erase_size)
{
	size_t in_image = offset < length ? length - offset : 0;

	if (in_image > erase_size)
		in_image = erase_size;
	memset(want, 0xFF, erase_size);
	memcpy(want, image + offset, in_image);
}

/* Every block of DEVICE read and compared with `data` (0xFF past its
 * end), its progress shown live. 0, 1 with the first byte that differs in
 * `*bad` (its block left in `want` and `have`), or a negative errno with
 * an offset in `*bad`: -EINTR for the block in front of which a held
 * signal stopped the pass (only when `stops`: a write's verify goes to its
 * end), else the block that cannot be read. */
static int verify(struct device *dev, const uint8_t *data, size_t length, uint8_t *want,
		  uint8_t *have, uint32_t *bad, int stops)
{
	uint32_t blocks = dev->size / dev->erase_size, matched = 0, k = 0;
	struct timespec t0;
	double drawn = -UI_REDRAW_SECONDS;
	int res = 0;

	clock_gettime(CLOCK_MONOTONIC, &t0);
	for (uint32_t offset = 0; offset < dev->size; offset += dev->erase_size) {
		/* Each block read and compared; at a difference its first
		 * byte. */
		expected_block(want, data, length, offset, dev->erase_size);
		res = stops && held ? -EINTR : read_block(dev, offset, have);
		if (!res && memcmp(have, want, dev->erase_size)) {
			for (k = 0; have[k] == want[k]; k++)
				;
			res = 1;
		}
		if (res) {
			*bad = offset + k;
			break;
		}
		matched++;
		if (due(&drawn, since(&t0)))
			pass_bar(matched, blocks, since(&t0), 0);
	}
	pass_bar(matched, blocks, since(&t0), 1);
	return res;
}

/* Every block of DEVICE read and written to `fd`, its progress shown
 * live. 0, or a negative errno with the block's offset in `*bad`: -EINTR
 * for the block in front of which a held signal stopped the pass;
 * `*output` set when the output failed and not the flash. */
static int read_out(struct device *dev, int fd, uint8_t *have, uint32_t *bad, int *output)
{
	uint32_t blocks = dev->size / dev->erase_size, done = 0;
	struct timespec t0;
	double drawn = -UI_REDRAW_SECONDS;
	int res = 0;

	clock_gettime(CLOCK_MONOTONIC, &t0);
	for (uint32_t offset = 0; offset < dev->size; offset += dev->erase_size) {
		res = held ? -EINTR : read_block(dev, offset, have);
		if (!res) {
			res = write_all(fd, have, dev->erase_size);
			*output = res != 0;
		}
		if (res) {
			*bad = offset;
			break;
		}
		done++;
		if (due(&drawn, since(&t0)))
			pass_bar(done, blocks, since(&t0), 0);
	}
	pass_bar(done, blocks, since(&t0), 1);
	return res;
}

static const char usage[] =
	"usage: fw_update [-s] -d DEVICE [-m MOUNT] IMAGE\n"
	"       fw_update [-s] -r -d DEVICE [-m MOUNT] FILE\n"
	"       fw_update [-s] -v -d DEVICE [-m MOUNT] FILE\n"
	"       fw_update [-s] -R -d DEVICE [-m MOUNT] FILE\n"
	"\n"
	"Writes the boot image IMAGE to the flash partition DEVICE (a name in\n"
	"/proc/mtd, or /dev/mtdN), rewriting only the erase blocks that differ,\n"
	"then reads every block back and compares it with the image.\n"
	"\n"
	"-r reads the whole partition into FILE, a new file (\"-\": standard\n"
	"output, the messages then on standard error); -v compares FILE (\"-\":\n"
	"standard input) with the partition, 0xFF past the file's end, and names\n"
	"the first byte that differs. Neither writes the flash. -R writes FILE,\n"
	"a partition as -r read it, back as it is, without the image's checks:\n"
	"it must be exactly the partition's size; MOUNT is not mounted again.\n"
	"\n"
	"  -d, --device DEVICE   the flash partition: boot, its name in /proc/mtd\n"
	"  -m, --mount MOUNT     unmounted before, mounted again after\n"
	"  -r, --read            read the partition into FILE\n"
	"  -v, --verify          compare FILE with the partition\n"
	"  -R, --restore         write FILE, a backup, back into the partition\n"
	"  -s, --silent          nothing but OK or FAIL, for scripts\n"
	"  -h, --help            this usage\n"
	"\n"
	"Exit status: 0 done (-v: equal), 1 failed (-v: also different), 2 a\n"
	"wrong command line.\n"
	"\n"
	"Examples, on the board:  sudo fw_update -d boot -m /persistent boot.bin\n"
	"                         sudo fw_update -r -d boot boot.bin\n"
	"                         sudo fw_update -v -d boot boot.bin\n"
	"                         sudo fw_update -R -d boot boot.bin\n";

/* `path` without trailing slashes ("/persistent/" as "/persistent", as
 * /etc/fstab names it for the mount afterwards); "/" stays. */
static char *trim_slashes(char *path)
{
	size_t n = strlen(path);

	while (n > 1 && path[n - 1] == '/')
		path[--n] = '\0';
	return path;
}

/* A wrong command line's reason into `why`; returns EXIT_USAGE. */
static int wrong(char *why, size_t size, const char *format, ...)
{
	va_list ap;

	va_start(ap, format);
	vsnprintf(why, size, format, ap);
	va_end(ap);
	return EXIT_USAGE;
}

/* The command line into `cmd`, printing nothing: where -s's result goes
 * depends on it (-r to standard output). Every option is read, the first
 * that is wrong or -h kept, so that -s counts wherever it stands, behind
 * a wrong option and in a group (-sv) too. 0, -1 for -h, or EXIT_USAGE
 * with the reason in `why`. */
static int parse(int argc, char **argv, struct command *cmd, char *why, size_t size)
{
	static const struct option options[] = {
		{ "device", required_argument, NULL, 'd' },
		{ "mount", required_argument, NULL, 'm' },
		{ "read", no_argument, NULL, 'r' },
		{ "verify", no_argument, NULL, 'v' },
		{ "restore", no_argument, NULL, 'R' },
		{ "silent", no_argument, NULL, 's' },
		{ "help", no_argument, NULL, 'h' },
		{ NULL, 0, NULL, 0 },
	};
	const char *noun, *name;
	enum mode mode;
	int option, status = 0;

	/* The options; what is wrong with one counts for the first only. */
	opterr = 0;
	while ((option = getopt_long(argc, argv, ":d:m:rvRsh", options, NULL)) != -1) {
		if (option == 's') {
			cmd->silent = 1;
		} else if (status) {
			continue;
		} else if (option == 'd') {
			cmd->device = optarg;
		} else if (option == 'm') {
			cmd->mount = trim_slashes(optarg);
		} else if (option == 'r' || option == 'v' || option == 'R') {
			mode = option == 'r' ? MODE_READ : option == 'v' ? MODE_VERIFY
			       : MODE_RESTORE;
			if (cmd->mode != MODE_WRITE && cmd->mode != mode)
				status = wrong(why, size, "-r, -v and -R: one of them only");
			cmd->mode = mode;
		} else if (option == 'h') {
			status = -1;
		} else if (option == ':') {
			status = wrong(why, size, "option %s needs a value", argv[optind - 1]);
		} else {
			status = wrong(why, size, "unknown option %s", argv[optind - 1]);
		}
	}
	if (status)
		return status;

	/* The partition, and one IMAGE or FILE. */
	noun = cmd->mode == MODE_WRITE ? "image" : "file";
	name = cmd->mode == MODE_WRITE ? "IMAGE" : "FILE";
	if (!cmd->device)
		return wrong(why, size, "no flash partition given: -d DEVICE is required");
	if (optind == argc)
		return wrong(why, size, "no %s given: the last argument is %s", noun, name);
	if (optind != argc - 1)
		return wrong(why, size, "one %s only, not %d: %s ...", noun, argc - optind,
			     argv[optind]);
	cmd->file = argv[optind];
	return 0;
}

/* The streams, set before anything is printed. Standard output carries
 * data alone: with -r to it (`data_out`) the partition, through the
 * descriptor returned (else -1). With -s (`quiet`) `result` keeps standard
 * output (standard error with `data_out`) for OK or FAIL alone, and
 * standard error goes to /dev/null. */
static int set_streams(int quiet, int data_out)
{
	silent = quiet;
	if (silent) {
		result = fdopen(dup(data_out ? STDERR_FILENO : STDOUT_FILENO), "w");
		if (!result || !freopen("/dev/null", "w", stderr))
			exit(1);
	}
	return data_out ? STDOUT_FILENO : -1;
}

/* A signal of end_signals, taken: kept for the run's end. */
static void hold(int sig)
{
	if (!held)
		held = sig;
}

/* From here on the signals that tell the run to end are held (`held`),
 * each system call under way going on (SA_RESTART): the flash and MOUNT
 * are about to be in a state that must not be left as it is. One that the
 * caller ignores (nohup) stays ignored. */
static void hold_signals(void)
{
	struct sigaction action = { .sa_handler = hold, .sa_flags = SA_RESTART }, before;

	sigemptyset(&action.sa_mask);
	for (size_t k = 0; k < END_SIGNALS; k++)
		if (!sigaction(end_signals[k], NULL, &before) && before.sa_handler != SIG_IGN)
			sigaction(end_signals[k], &action, NULL);
}

/* A write's end with `status`: a signal that was held is taken now, by
 * its default action, after everything is said and MOUNT is mounted
 * again; so the caller sees a run that was told to end. */
static int end_write(int status)
{
	if (!held)
		return status;
	fflush(NULL);
	signal(held, SIG_DFL);
	raise(held);
	return status;
}

/* Whether the process `pid`'s mounts (PROC_DIR/pid/mountinfo) hold the
 * file system of device `dev`: 1 with the root of that mount, the folder
 * it holds, in `root` (PATH_MAX). */
static int holds(const char *pid, dev_t dev, char *root)
{
	char path[PATH_MAX], line[2 * PATH_MAX];
	unsigned major_id, minor_id;
	int found = 0;
	FILE *f;

	snprintf(path, sizeof(path), "%s/%s/mountinfo", PROC_DIR, pid);
	if (!(f = fopen(path, "re")))
		return 0;
	while (!found && fgets(line, sizeof(line), f))
		found = sscanf(line, "%*d %*d %u:%u %4095s", &major_id, &minor_id, root) == 3 &&
			makedev(major_id, minor_id) == dev;
	fclose(f);
	return found;
}

/* A process of another mount namespace than ours whose mounts hold the
 * file system of device `dev`, a container that holds MOUNT (ARCH-135):
 * 1 with its pid in `pid` (NAME_MAX + 1) and the folder it holds in
 * `root` (PATH_MAX). */
static int held_elsewhere(dev_t dev, char *pid, char *root)
{
	char path[PATH_MAX];
	struct stat ours, theirs;
	struct dirent *e;
	DIR *d;
	int found = 0;

	/* Our mount namespace, the one the unmount acts in. */
	snprintf(path, sizeof(path), "%s/self/ns/mnt", PROC_DIR);
	if (stat(path, &ours) || !(d = opendir(PROC_DIR)))
		return 0;

	/* Every process of another namespace, its mounts read. */
	while (!found && (e = readdir(d))) {
		if (!isdigit((unsigned char)e->d_name[0]))
			continue;
		snprintf(path, sizeof(path), "%s/%s/ns/mnt", PROC_DIR, e->d_name);
		if (stat(path, &theirs) || (theirs.st_dev == ours.st_dev && theirs.st_ino == ours.st_ino))
			continue;
		if ((found = holds(e->d_name, dev, root)))
			snprintf(pid, NAME_MAX + 1, "%s", e->d_name);
	}
	closedir(d);
	return found;
}

/* MOUNT unmounted, refused while a container holds it; 0, or the exit
 * status after the failure is shown. */
static int unmount(const char *mount)
{
	char pid[NAME_MAX + 1], root[PATH_MAX];
	struct stat st;
	int res;

	/* Nothing unmounted under a container: its mount would keep the file
	 * system alive beside the flash's writes and reads (ARCH-135). */
	if (!stat(mount, &st) && held_elsewhere(st.st_dev, pid, root))
		return fail(1, HINT_HELD, "%s is held by a container: process %s holds its %s",
			    mount, pid, root);
	if (umount(mount) == 0)
		return 0;
	res = errno;
	if (res == EBUSY)
		return fail(1, "close what uses it (a shell inside it: cd ~) and try again; "
			    "nothing has been written", "%s cannot be unmounted: it is in use",
			    mount);
	if (res == EINVAL || res == ENOENT)
		return fail(1, "check the path, or leave -m out", "%s %s", mount,
			    res == ENOENT ? "does not exist" : "is not a mount point");
	return fail(1, res == EPERM ? HINT_SUDO : NULL, "%s cannot be unmounted: %s", mount,
		    strerror(res));
}

/* DEVICE, a name in /proc/mtd or a path, opened with `flags`; `*device`
 * then the path, kept in `path`. 0, or the exit status after the failure
 * is shown. */
static int open_partition(const char **device, char *path, size_t size, int flags,
			  struct device *dev)
{
	int res = device_path(*device, path, size);

	if (res == -ENODEV)
		return fail(1, HINT_MTD, "no flash partition is named %s in /proc/mtd", *device);
	if (res)
		return fail(1, NULL, "cannot read /proc/mtd: %s", strerror(-res));
	*device = path;
	res = open_device(path, flags, dev);
	if (res == -ENOTTY)
		return fail(1, HINT_MTD, "%s is not a flash partition (no MTD device)", path);
	if (res)
		return fail(1, res == -EACCES || res == -EPERM ? HINT_SUDO
			    : res == -ENOENT ? HINT_MTD : NULL,
			    "cannot open the flash partition %s: %s", path, strerror(-res));
	return 0;
}

/* The file `path` read whole, but no more than `max` bytes (read_all). */
static uint8_t *read_file(const char *path, size_t max, size_t *length, int *res)
{
	int fd = open(path, O_RDONLY | O_CLOEXEC);
	uint8_t *data;

	if (fd < 0) {
		*res = -errno;
		return NULL;
	}
	data = read_all(fd, max, length, res);
	close(fd);
	return data;
}

/* The partition as the start shows it: "/dev/mtd2, 12.0 MiB in 192
 * blocks of 64 KiB". */
static void device_line(const char *device, const struct device *dev)
{
	char size[32];

	labelled("Device", UI_BOLD, "%s, %s in %u blocks of %u KiB", device,
		 mib(dev->size, size, sizeof(size)), dev->size / dev->erase_size,
		 dev->erase_size / 1024);
}

/* The summary's close of a run that succeeded: the time it took, the
 * outcome in green; and -s's OK. Returns 0, the exit status. */
static int done(double seconds, const char *format, ...)
{
	char message[512], time[16];
	va_list ap;

	va_start(ap, format);
	vsnprintf(message, sizeof(message), format, ap);
	va_end(ap);
	labelled("Time", UI_BOLD, "%s", minutes(seconds, time, sizeof(time)));
	labelled("Done", UI_GREEN, "%s", message);
	if (silent)
		fputs("OK\n", result);
	return 0;
}

/* IMAGE written to DEVICE: the image checked, the blocks that differ
 * rewritten, after any write every block read back. With -R FILE, a
 * backup, in its place: exactly the partition's size, no image's check,
 * MOUNT not mounted again. 0, or the exit status after the failure is
 * shown. */
static int write_image(const struct command *cmd)
{
	const char *device = cmd->device, *mount = cmd->mount, *path = cmd->file, *why, *hint;
	char device_buf[160];
	struct device dev = { .fd = -1 };
	struct timespec t0;
	uint8_t *image, *want, *have;
	size_t length = 0;
	uint64_t linux_start, linux_size;
	uint32_t offset, rewritten = 0, unchanged = 0, blocks, bad = 0;
	char *state, size_a[32];
	double drawn = -UI_REDRAW_SECONDS;
	int res = 0, status, mounted_again, verifying = 0;
	int restore = cmd->mode == MODE_RESTORE;
	const char *noun = restore ? "the backup" : "the image";

	/* The partition opened, the image read (a byte beyond the partition's
	 * size at most, so that a longer one shows) and checked: refused
	 * here, nothing has been written. */
	status = open_partition(&device, device_buf, sizeof(device_buf), O_RDWR | O_SYNC, &dev);
	if (status)
		return status;
	image = read_file(path, (size_t)dev.size + 1, &length, &res);
	if (!image)
		return fail(1, res == -ENOENT ? HINT_MISSING : res == -EACCES ? HINT_SUDO : NULL,
			    "cannot read the image %s: %s", path, strerror(-res));
	if (restore && length != dev.size)
		return fail(1, HINT_SIZE, "the backup %s is not the size of the partition %s (%s)",
			    path, device, mib(dev.size, size_a, sizeof(size_a)));
	if (length > dev.size)
		return fail(1, HINT_MTD, "the image %s is larger than the partition %s (%s)", path,
			    device, mib(dev.size, size_a, sizeof(size_a)));
	labelled(restore ? "Backup" : "Image", UI_BOLD, "%s, %s", path,
		 mib(length, size_a, sizeof(size_a)));
	if (!restore &&
	    (check_image(image, length, &linux_start, &linux_size, &why, &hint) ||
	     check_board(image + linux_start, linux_size, &why, &hint)))
		return fail(1, hint, "the image %s %s", path, why);
	blocks = dev.size / dev.erase_size;
	want = malloc(dev.erase_size);
	have = malloc(dev.erase_size);
	state = malloc(blocks);
	if (!want || !have || !state)
		return fail(1, NULL, "out of memory: nothing has been written");
	hold_signals();
	if (mount && (status = unmount(mount)))
		return status;

	/* Block by block, the map redrawn live; elsewhere drawn once, at the
	 * end. */
	device_line(device, &dev);
	labelled("Map", UI_BOLD, "%s#%s written, %s_%s unchanged, %s.%s still to do",
		 block_colour('#'), sgr(UI_RESET), block_colour('_'), sgr(UI_RESET),
		 block_colour('.'), sgr(UI_RESET));
	memset(state, '.', blocks);
	clock_gettime(CLOCK_MONOTONIC, &t0);
	if (live)
		block_map(state, blocks, dev.erase_size, 0, 0, 0);
	for (offset = 0; !res && offset < dev.size; offset += dev.erase_size) {
		expected_block(want, image, length, offset, dev.erase_size);
		res = update_block(&dev, offset, want, have);
		if (res > 0)
			rewritten++;
		else if (res == 0)
			unchanged++;
		state[offset / dev.erase_size] = res > 0 ? '#' : res == 0 ? '_' : '!';
		if (live && due(&drawn, since(&t0)))
			block_map(state, blocks, dev.erase_size, rewritten + unchanged, since(&t0), 1);
		res = res < 0 ? res : 0;
	}
	fsync(dev.fd);
	block_map(state, blocks, dev.erase_size, rewritten + unchanged, since(&t0), live);

	/* After any write the whole partition read back; MOUNT mounted again
	 * whatever came of it. */
	if (res) {
		bad = offset - dev.erase_size;
	} else if (rewritten) {
		verifying = 1;
		labelled("Verifying", UI_BOLD, "every block read back and compared with %s", noun);
		res = verify(&dev, image, length, want, have, &bad, 0);
		bad -= bad % dev.erase_size;
	}
	close(dev.fd);
	mounted_again = mount && !restore ? mount_again(mount) : 0;

	/* The summary. */
	labelled("Blocks", UI_BOLD, "%u written, %u unchanged, of %u", rewritten, unchanged,
		 blocks);
	if (held)
		labelled("Signal", UI_BOLD, "%s came during the write, which went on to its end",
			 strsignal(held));
	if (res && !verifying)
		return fail(1, HINT_PARTIAL, "writing the block at 0x%06x of %s failed: %s", bad,
			    device, strerror(-res));
	if (res > 0)
		return fail(1, HINT_PARTIAL, "the read verify failed: the block at 0x%06x of %s "
			    "differs from %s", bad, device, noun);
	if (res)
		return fail(1, HINT_PARTIAL, "the read verify failed: the block at 0x%06x of %s "
			    "cannot be read: %s", bad, device, strerror(-res));
	if (verifying)
		labelled("Verified", UI_BOLD, "all %u blocks equal %s", blocks, noun);
	if (mounted_again)
		return fail(1, HINT_MOUNT, "the image is written, but %s was not mounted again",
			    mount);
	if (restore)
		return done(since(&t0), "%s%s%s", rewritten ? "the partition holds the backup"
			    : "the partition already holds the backup: nothing written",
			    mount ? "; not mounted again: " : "", mount ? mount : "");
	if (rewritten)
		return done(since(&t0), "reboot to start the new image");
	return done(since(&t0), "the partition already holds this image: nothing written");
}

/* -r: DEVICE read whole into FILE, a new file, or into `data` (standard
 * output) for "-". 0, or the exit status after the failure is shown. */
static int read_partition(const struct command *cmd, int data)
{
	const char *device = cmd->device, *mount = cmd->mount;
	const char *name = data < 0 ? cmd->file : "standard output";
	char path[160], size_a[32];
	struct device dev = { .fd = -1 };
	struct timespec t0;
	uint32_t bad = 0;
	uint8_t *buf;
	int fd = data, status, res, output = 0, mounted_again;

	/* The partition and the output opened before MOUNT is unmounted:
	 * what is refused there changes nothing. */
	status = open_partition(&device, path, sizeof(path), O_RDONLY, &dev);
	if (status)
		return status;
	buf = malloc(dev.erase_size);
	if (!buf)
		return fail(1, NULL, "out of memory: nothing has been read");
	hold_signals();
	if (fd < 0)
		fd = open(cmd->file, O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC, 0600);
	if (fd < 0) {
		res = errno;
		return fail(1, res == EEXIST ? HINT_EXISTS : NULL, "cannot make the file %s: %s",
			    cmd->file, strerror(res));
	}
	if (mount && (status = unmount(mount))) {
		if (data < 0)
			unlink(cmd->file);
		return status;
	}

	/* The partition copied block by block; MOUNT mounted again whatever
	 * came of it, and the file of a read that failed removed. */
	device_line(device, &dev);
	labelled("File", UI_BOLD, "%s", name);
	clock_gettime(CLOCK_MONOTONIC, &t0);
	res = read_out(&dev, fd, buf, &bad, &output);
	close(dev.fd);
	if (close(fd) < 0 && !res) {
		res = -errno;
		output = 1;
	}
	mounted_again = mount ? mount_again(mount) : 0;
	if (res && data < 0)
		unlink(cmd->file);

	if (res == -EINTR)
		return fail(1, HINT_READ, "stopped by a signal (%s) at 0x%06x of %s: %s is not "
			    "a copy of it", strsignal(held), bad, device, name);
	if (res && output)
		return fail(1, HINT_READ, "writing %s failed: %s", name, strerror(-res));
	if (res)
		return fail(1, HINT_READ, "reading the block at 0x%06x of %s failed: %s", bad, device,
			    strerror(-res));
	if (mounted_again)
		return fail(1, HINT_MOUNT, "%s is read, but %s was not mounted again", device, mount);
	return done(since(&t0), "%s read into %s", mib(dev.size, size_a, sizeof(size_a)), name);
}

/* -v: FILE, or standard input for "-", compared with DEVICE, 0xFF past
 * its end. 0 when equal, or the exit status after the difference or the
 * failure is shown. */
static int verify_partition(const struct command *cmd)
{
	const char *device = cmd->device, *mount = cmd->mount;
	const char *name = strcmp(cmd->file, "-") ? cmd->file : "standard input";
	char path[160], size_a[32], size_b[32];
	struct device dev = { .fd = -1 };
	struct timespec t0;
	uint8_t *data, *want, *have;
	size_t length = 0, max;
	uint32_t bad = 0, at;
	int status, res = 0, mounted_again;

	/* The partition opened and the file read before MOUNT is unmounted,
	 * one byte beyond the partition's size, so that a longer one shows. */
	status = open_partition(&device, path, sizeof(path), O_RDONLY, &dev);
	if (status)
		return status;
	max = (size_t)dev.size + 1;
	data = strcmp(cmd->file, "-") ? read_file(cmd->file, max, &length, &res)
				       : read_all(STDIN_FILENO, max, &length, &res);
	if (!data)
		return fail(1, res == -EACCES ? HINT_SUDO : NULL, "cannot read %s: %s", name,
			    strerror(-res));
	if (length > dev.size)
		return fail(1, "name the partition the copy was read from",
			    "%s is longer than the partition %s (%s)", name, device,
			    mib(dev.size, size_b, sizeof(size_b)));
	want = malloc(dev.erase_size);
	have = malloc(dev.erase_size);
	if (!want || !have)
		return fail(1, NULL, "out of memory: nothing has been read");
	hold_signals();
	if (mount && (status = unmount(mount)))
		return status;

	/* Every block compared; MOUNT mounted again whatever came of it. */
	device_line(device, &dev);
	labelled("File", UI_BOLD, "%s, %s%s", name, mib(length, size_a, sizeof(size_a)),
		 length < dev.size ? ", 0xFF past its end" : "");
	clock_gettime(CLOCK_MONOTONIC, &t0);
	res = verify(&dev, data, length, want, have, &bad, 1);
	close(dev.fd);
	mounted_again = mount ? mount_again(mount) : 0;

	at = bad % dev.erase_size;
	if (res > 0 && bad >= length)
		return fail(1, HINT_DIFFERS, "%s differs from %s at 0x%06x, past the file's end: "
			    "it holds 0x%02x, not 0xff", device, name, bad, have[at]);
	if (res > 0)
		return fail(1, HINT_DIFFERS, "%s differs from %s at 0x%06x: it holds 0x%02x, the "
			    "file 0x%02x", device, name, bad, have[at], want[at]);
	if (res == -EINTR)
		return fail(1, HINT_READ, "stopped by a signal (%s) at 0x%06x of %s: not compared "
			    "from there on", strsignal(held), bad, device);
	if (res)
		return fail(1, HINT_READ, "reading the block at 0x%06x of %s failed: %s", bad, device,
			    strerror(-res));
	if (mounted_again)
		return fail(1, HINT_MOUNT, "%s is compared, but %s was not mounted again", device,
			    mount);
	return done(since(&t0), "the partition equals %s: all %u blocks, nothing written", name,
		    dev.size / dev.erase_size);
}

/* Standard error a terminal that moves the cursor (TERM not "dumb"): the
 * displays live, and colours unless NO_COLOR is set and not empty
 * (no-color.org). */
static void set_terminal(void)
{
	const char *term = getenv("TERM"), *no_color = getenv("NO_COLOR");

	live = isatty(STDERR_FILENO) && term && *term && strcmp(term, "dumb");
	colour = live && !(no_color && *no_color);
	setvbuf(stderr, NULL, _IOLBF, 0);
}

int main(int argc, char **argv)
{
	struct command cmd = { .mode = MODE_WRITE };
	char why[256];
	int status, data;

	/* A reader that goes away fails a write with EPIPE: the run ends
	 * through its own failure, MOUNT mounted again, not by a signal. */
	signal(SIGPIPE, SIG_IGN);

	/* The command line first, printing nothing: where -s's result goes
	 * depends on it. Then the usage, or its errors. */
	status = parse(argc, argv, &cmd, why, sizeof(why));
	data = set_streams(cmd.silent, !status && cmd.mode == MODE_READ && !strcmp(cmd.file, "-"));
	set_terminal();
	if (status < 0) {
		fputs(usage, silent ? result : stdout);
		return 0;
	}
	if (status)
		return fail(status, HINT_USAGE, "%s", why);

	/* The work the command line asks for; a signal held during a write
	 * is taken at its end, one that stopped -r or -v is their failure. */
	if (cmd.mode == MODE_READ)
		return read_partition(&cmd, data);
	if (cmd.mode == MODE_VERIFY)
		return verify_partition(&cmd);
	return end_write(write_image(&cmd));
}
