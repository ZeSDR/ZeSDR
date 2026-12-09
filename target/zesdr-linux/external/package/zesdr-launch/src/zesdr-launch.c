/*
 * zesdr-launch.c: containers from the microSD card, run by crun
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
 * zesdr-launch start DIR [NAME]
 * zesdr-launch stop NAME | --all
 * zesdr-launch list
 * zesdr-launch write -- COMMAND [ARG...]
 * zesdr-launch watch
 * zesdr-launch eject
 * zesdr-launch autoexec [stop]
 *
 * Run as root (zesdr: sudo zesdr-launch ...; REQ-APP-001). The board
 * builds no image: a container comes on the card as a directory below
 * /media/sd with its root file system, rootfs.sqfs (squashfs), and its
 * OCI runtime configuration, config.json, which names the root "rootfs".
 * The configuration is the card's, taken as it is: a card is trusted like
 * the serial console, and a container is a way to package software, not
 * a boundary against it.
 *
 * start: what containers need is mounted only now (a cgroup2 file system at
 * /sys/fs/cgroup, which crun wants even without a cgroup manager; nothing
 * of it at boot; loop devices and squashfs are built into the kernel), the
 * squashfs mounted read-only at
 * /run/containers/NAME/rootfs, and config.json copied beside it with the
 * board's mounts appended to its "mounts" (made when it has none): a tmpfs at
 * /media of 64 KiB, which holds only the mount points below (the root is
 * read-only; crun makes them there); DIR at its own path, bound writable, so
 * that the card's file system alone decides: the card is read-only but within
 * a window (write, ARCH-134), and the container's data and programs stay on
 * the card;
 * /media/temp, a tmpfs of at most 64 MiB, the container's scratch space;
 * /run/zesdr, the radio server's socket's directory (ARCH-111); and /sys
 * read-only, where the blocks' map offsets are
 * (/sys/class/uio). A config.json whose "annotations" hold
 * "org.bitqan.zesdr.persistent": "rw" gets its folder of the board's store
 * as well, /persistent/apps/NAME, the container's name, bound
 * writable at the same path: made at its first start, the user's of the
 * configuration's process.user (root without one), mode 0700, and kept
 * across its stops (ARCH-135); on a board whose store is not mounted
 * (mountpoint) the start is refused, saying so, and the card's loop
 * starts it once it is. A config.json whose "annotations" hold
 * "org.bitqan.zesdr.devices": "rw"
 * gets every device in /dev/zesdr under its name as well, read-write (S25sdr
 * links the gateware's register blocks there by their nodes, the GPIO chip
 * as gpio and the SPI device as spi; zesdr-launch follows what it finds):
 * the radio server's does, and every other container reaches the radio
 * through the server (ARCH-094, -111). The time servers that DHCP gave, the
 * words of /run/ntp/servers, a file only root writes (udhcpc's hook's),
 * go into the process's "env" as ZESDR_NTP, separated by commas, unless an
 * entry there sets ZESDR_NTP already: the card's servers win (ARCH-112); a
 * file that is not ours alone, or holds what no server's name holds, is
 * said and passes nothing. crun runs it detached, without
 * a cgroup manager (the kernel has cgroups without controllers) and without
 * a new session keyring. Its output goes to the console, each line prefixed
 * with its name, by a process of its own that ends with the container.
 * NAME is DIR's own name in lower case unless
 * given. A container of that name whose first process has ended is
 * cleared away first, as stop would, so that the radio server's loop on the
 * card starts it again (ARCH-113). Whatever fails is undone. start returns
 * once crun has started the container; where the board is, its name
 * (HOST.local over mDNS) and its address on the network (board-address),
 * each as a URL, a process of its own says, waiting up to 30 s for a DHCP
 * lease.
 * stop: TERM, up to 5 s, then KILL to the container's first process, then
 * up to 5 s more until that process has ended and its parent has reaped it,
 * so that no process of it is left, not even a zombie; then crun delete -f,
 * the mount and the directory removed. A process that has not gone leaves
 * crun's state, the mount and the directory, so that a later stop finds it
 * again; a delete that fails leaves the mount and the directory; both exit
 * status 1: stop says a container stopped only once nothing of it runs.
 * A container with a PID namespace of its own ends whole with its first
 * process; without one, only that process is signalled and waited for.
 * --all stops every container.
 * list: each container, a line each in name order, its name and crun's status
 * of it: "NAME running", "NAME stopped" (its first process ended), another of
 * crun's words, "none" for a bundle crun does not know: the one result, on
 * standard output; everything else zesdr-launch says is on standard error.
 * write: a window in which the card is writable, around COMMAND (window.c,
 * ARCH-134). watch: the card watcher, a daemon started at boot; eject: the
 * card released cleanly; autoexec: the card's AUTOEXEC.BAT run when none of
 * it runs, autoexec stop: its session ended (watch.c). start, stop and
 * list, and the watcher's stop of every container, take turns: each holds
 * an exclusive lock on /run/containers (flock), waiting for it, so that
 * none sees a container another is starting or stopping. start also holds
 * the card's window lock (window.c) while it mounts the container's root
 * and starts the container, taken before the containers' lock: a start
 * waits while a window is open, and no window opens while a start mounts a
 * root (ARCH-134). A window's command therefore starts no container.
 *
 * config.json is read and written again by yajl, its tree and its
 * generator, the library crun brings into the image. Commands are run by
 * name from PATH: modprobe, mount, umount, mountpoint, sync, crun,
 * board-address.
 */

#define _GNU_SOURCE
#include <ctype.h>
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <signal.h>
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/file.h>
#include <sys/stat.h>
#include <sys/syscall.h>
#include <sys/types.h>
#include <sys/vfs.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

#include <yajl/yajl_gen.h>
#include <yajl/yajl_tree.h>

#include "launch.h"

#define CONFIG_MAX    (64 * 1024)       /* The largest config.json taken. */
#define CONFIG_ERROR_SIZE 256           /* yajl's message on a config.json, */
#define CONFIG_WHY_SIZE (CONFIG_ERROR_SIZE + 64)        /* and ours with it. */
#define BOARD_MOUNTS_SIZE (2048 + PATH_MAX)             /* The board's mounts' text. */
#define NAME_MAX_LEN  64
#define STOP_POLLS    50                /* Of 100 ms: TERM's grace. */
#define END_WAIT_MS   5000              /* For a stopped container's processes to end. */
#define CGROUP2_MAGIC 0x63677270        /* statfs's f_type of cgroup2. */
#define CRUN          "crun", "--cgroup-manager=disabled"
#define FD_KEPT       5                 /* A console reader's: 0-2, its pipe, the console. */
#define ADDRESS_SIZE  64                /* board-address's line. */
#define STATE_SIZE    4096              /* crun's state of a container. */
#define STATUS_SIZE   16                /* A container's status word, its NUL included. */
#define NTP_MAX       512               /* The time servers' list, its NUL included. */
#define NTP_VARIABLE  "ZESDR_NTP"       /* The server's variable of them (ARCH-112). */
#define APPS          "apps"            /* The containers' folders in the store (ARCH-135), */
#define APPS_MODE     0755              /* root's, */
#define FOLDER_MODE   0700              /* and each a container's user's. */
#define DEVICES_ANNOTATION "org.bitqan.zesdr.devices"     /* ARCH-111 */
#define FOLDER_ANNOTATION  "org.bitqan.zesdr.persistent"  /* ARCH-135 */

const char *media = "/media";
const char *containers = "/run/containers";
const char *dev_zesdr = "/dev/zesdr";
static const char *run_zesdr = "/run/zesdr";
const char *run_dir = "/run";
const char *persistent = "/persistent";
const char *console = "/dev/console";
const char *sys_block = "/sys/block";
static const char *cgroup = "/sys/fs/cgroup";
static const char *ntp_servers = "/run/ntp/servers";
static int wait_s = 30;                 /* For an address, once started. */

void fail(const char *fmt, ...)
{
	va_list ap;

	fputs("zesdr-launch: ", stderr);
	va_start(ap, fmt);
	vfprintf(stderr, fmt, ap);
	va_end(ap);
	fputc('\n', stderr);
	exit(1);
}

void join(char *out, const char *a, const char *b)
{
	if (snprintf(out, PATH_MAX, "%s/%s", a, b) >= PATH_MAX)
		fail("the path %s/%s is too long", a, b);
}

/* The usage on stderr; exit status 2. */
static void usage(void)
{
	fputs("usage: zesdr-launch start DIR [NAME] | stop NAME | stop --all | list | "
	      "write -- COMMAND [ARG...] | watch | eject | autoexec [stop]\n", stderr);
	exit(2);
}

void child_setup(int out, int session)
{
	int null = open("/dev/null", O_RDWR);
	sigset_t none;

	sigemptyset(&none);
	sigprocmask(SIG_SETMASK, &none, NULL);
	if (session)
		setsid();
	if (null > 0) {
		dup2(null, 0);
		if (null > 2)
			close(null);
	}
	if (out >= 0) {
		dup2(out, 1);
		dup2(out, 2);
	}
}

int run(char *const argv[], int out, char *buf, size_t size)
{
	int fds[2] = { -1, -1 }, status;
	size_t used = 0;
	ssize_t n;
	pid_t pid;

	if (buf && pipe(fds))
		return -1;
	if (buf)
		out = fds[1];
	pid = fork();
	if (pid < 0)
		return -1;
	if (!pid) {
		child_setup(out, 0);
		execvp(argv[0], argv);
		fprintf(stderr, "zesdr-launch: cannot run %s: %s\n", argv[0], strerror(errno));
		_exit(127);
	}
	if (buf) {
		close(fds[1]);
		while (used < size - 1 && (n = read(fds[0], buf + used, size - 1 - used)) > 0)
			used += n;
		buf[used] = '\0';
		close(fds[0]);
	}
	while (waitpid(pid, &status, 0) < 0)
		if (errno != EINTR)
			return -1;
	return WIFEXITED(status) ? WEXITSTATUS(status) : -1;
}

/* config.json read as JSON by yajl's tree (the Linux design: one reader,
 * a key found whatever white space JSON allows): the root object, or NULL
 * with what is wrong in `why`. */
static yajl_val parse_config(const char *json, char *why, size_t size)
{
	char error[CONFIG_ERROR_SIZE];
	yajl_val root = yajl_tree_parse(json, error, sizeof(error));

	if (!root) {
		error[strcspn(error, "\n")] = '\0';
		snprintf(why, size, "is no valid JSON: %s", error);
		return NULL;
	}
	if (!YAJL_IS_OBJECT(root)) {
		yajl_tree_free(root);
		snprintf(why, size, "is no JSON object");
		return NULL;
	}
	return root;
}

/* Whether the configuration's "annotations" hold `key`: "rw", its way to
 * ask for the radio's devices (ARCH-111) or its folder of the board's
 * store (ARCH-135). */
static int annotated(yajl_val config, const char *key)
{
	const char *path[] = { "annotations", key, NULL };
	yajl_val value = yajl_tree_get(config, path, yajl_t_string);

	return value && !strcmp(value->u.string, "rw");
}

/* *id = `value`, a user's or a group's number, 0 (root) when there is
 * none: 0, or -1 when it is no number of 0 to UINT32_MAX - 1. */
static int id_of(yajl_val value, unsigned *id)
{
	*id = 0;
	if (!value)
		return 0;
	if (!YAJL_IS_INTEGER(value) || YAJL_GET_INTEGER(value) < 0 ||
	    YAJL_GET_INTEGER(value) >= (long long)UINT32_MAX)
		return -1;
	*id = (unsigned)YAJL_GET_INTEGER(value);
	return 0;
}

/* `value` written by `gen` as it was read, a number by its own text: 0,
 * or yajl's error. */
static yajl_gen_status emit(yajl_gen gen, yajl_val value)
{
	yajl_gen_status status;
	size_t k;

	/* A scalar as it is. */
	if (YAJL_IS_STRING(value))
		return yajl_gen_string(gen, (const unsigned char *)value->u.string,
				       strlen(value->u.string));
	if (YAJL_IS_NUMBER(value))
		return yajl_gen_number(gen, value->u.number.r, strlen(value->u.number.r));
	if (YAJL_IS_TRUE(value) || YAJL_IS_FALSE(value))
		return yajl_gen_bool(gen, YAJL_IS_TRUE(value));
	if (YAJL_IS_NULL(value))
		return yajl_gen_null(gen);

	/* An array or an object, its members in their order. */
	if (YAJL_IS_ARRAY(value)) {
		status = yajl_gen_array_open(gen);
		for (k = 0; !status && k < value->u.array.len; k++)
			status = emit(gen, value->u.array.values[k]);
		return status ? status : yajl_gen_array_close(gen);
	}
	status = yajl_gen_map_open(gen);
	for (k = 0; !status && k < value->u.object.len; k++) {
		const char *key = value->u.object.keys[k];

		status = yajl_gen_string(gen, (const unsigned char *)key, strlen(key));
		if (!status)
			status = emit(gen, value->u.object.values[k]);
	}
	return status ? status : yajl_gen_map_close(gen);
}

/* "mounts" with the configuration's own mounts, if any, then `board`'s. */
static yajl_gen_status emit_mounts(yajl_gen gen, yajl_val own, yajl_val board)
{
	yajl_gen_status status = yajl_gen_array_open(gen);
	size_t k;

	for (k = 0; !status && own && k < own->u.array.len; k++)
		status = emit(gen, own->u.array.values[k]);
	for (k = 0; !status && k < board->u.array.len; k++)
		status = emit(gen, board->u.array.values[k]);
	return status ? status : yajl_gen_array_close(gen);
}

/* Whether `env`, an array of strings, has an entry that sets ZESDR_NTP. */
static int sets_ntp(yajl_val env)
{
	size_t k, n = strlen(NTP_VARIABLE "=");

	for (k = 0; env && k < env->u.array.len; k++)
		if (YAJL_IS_STRING(env->u.array.values[k]) &&
		    !strncmp(env->u.array.values[k]->u.string, NTP_VARIABLE "=", n))
			return 1;
	return 0;
}

/* "process" with "ZESDR_NTP=servers" first in its "env", the "env" made
 * first when it has none (ARCH-112); as it is when `servers` is NULL or an
 * entry sets ZESDR_NTP already: the card's own win. */
static yajl_gen_status emit_process(yajl_gen gen, yajl_val process, yajl_val env, const char *servers)
{
	char entry[sizeof(NTP_VARIABLE "=") + NTP_MAX];
	yajl_gen_status status;
	size_t k;

	if (!servers || sets_ntp(env))
		return emit(gen, process);
	snprintf(entry, sizeof(entry), "%s=%s", NTP_VARIABLE, servers);
	status = yajl_gen_map_open(gen);
	if (!status && !env)
		status = yajl_gen_string(gen, (const unsigned char *)"env", strlen("env"));
	if (!status && !env)
		status = yajl_gen_array_open(gen);
	if (!status && !env)
		status = yajl_gen_string(gen, (const unsigned char *)entry, strlen(entry));
	if (!status && !env)
		status = yajl_gen_array_close(gen);
	for (k = 0; !status && k < process->u.object.len; k++) {
		const char *key = process->u.object.keys[k];
		yajl_val value = process->u.object.values[k];
		size_t e;

		status = yajl_gen_string(gen, (const unsigned char *)key, strlen(key));
		if (status || value != env) {
			status = status ? status : emit(gen, value);
			continue;
		}
		status = yajl_gen_array_open(gen);
		if (!status)
			status = yajl_gen_string(gen, (const unsigned char *)entry, strlen(entry));
		for (e = 0; !status && e < env->u.array.len; e++)
			status = emit(gen, env->u.array.values[e]);
		if (!status)
			status = yajl_gen_array_close(gen);
	}
	return status ? status : yajl_gen_map_close(gen);
}

/* The configuration written again with `extra` (mount objects,
 * comma-separated) appended to its "mounts", or a "mounts" made with them,
 * and DHCP's time servers in its process's "env" when `servers` is not
 * NULL (emit_process); NULL with what is wrong in `why`. */
static char *add_mounts(yajl_val config, const char *extra, const char *servers, char *why, size_t size)
{
	char list[sizeof("[]") + BOARD_MOUNTS_SIZE], error[CONFIG_ERROR_SIZE], *out = NULL;
	yajl_gen_status status;
	yajl_val board, mounts = yajl_tree_get(config, (const char *[]){ "mounts", NULL }, yajl_t_any);
	yajl_val process = yajl_tree_get(config, (const char *[]){ "process", NULL }, yajl_t_any);
	yajl_val env = yajl_tree_get(config, (const char *[]){ "process", "env", NULL }, yajl_t_any);
	yajl_gen gen;
	const unsigned char *text;
	size_t k, length;

	/* The board's mounts, as the configuration's own, by yajl's tree. */
	if (mounts && !YAJL_IS_ARRAY(mounts)) {
		snprintf(why, size, "has \"mounts\" that is no array");
		return NULL;
	}
	if (servers && (!process || !YAJL_IS_OBJECT(process))) {
		snprintf(why, size, "has no \"process\" object");
		return NULL;
	}
	if (servers && env && !YAJL_IS_ARRAY(env)) {
		snprintf(why, size, "has \"env\" that is no array");
		return NULL;
	}
	snprintf(list, sizeof(list), "[%s]", extra);
	if (!(board = yajl_tree_parse(list, error, sizeof(error))) || !(gen = yajl_gen_alloc(NULL)))
		fail("the board's mounts are no JSON: %s", error);

	/* Every member as it was, "mounts" with the board's behind its own,
	 * "process" with the time servers. */
	yajl_gen_config(gen, yajl_gen_beautify, 1);
	status = yajl_gen_map_open(gen);
	for (k = 0; !status && k < config->u.object.len; k++) {
		const char *key = config->u.object.keys[k];

		status = yajl_gen_string(gen, (const unsigned char *)key, strlen(key));
		if (status)
			break;
		if (config->u.object.values[k] == mounts)
			status = emit_mounts(gen, mounts, board);
		else if (config->u.object.values[k] == process)
			status = emit_process(gen, process, env, servers);
		else
			status = emit(gen, config->u.object.values[k]);
	}
	if (!status && !mounts) {
		status = yajl_gen_string(gen, (const unsigned char *)"mounts", strlen("mounts"));
		if (!status)
			status = emit_mounts(gen, NULL, board);
	}
	if (!status)
		status = yajl_gen_map_close(gen);
	if (!status && !yajl_gen_get_buf(gen, &text, &length))
		out = strndup((const char *)text, length);
	if (!out)
		snprintf(why, size, "cannot be written again (yajl's error %d)", (int)status);
	yajl_gen_free(gen);
	yajl_tree_free(board);
	return out;
}

/* The time servers DHCP gave into out (NTP_MAX), the words of ntp_servers
 * joined by commas: 1 with some, 0 with none (no file, an empty one). A
 * file that is no regular file of ours that only we write, that is longer
 * than NTP_MAX, or that holds a character no server's name or address
 * holds (letters, digits, '.', '-', ':', '[' and ']') is said on stderr and
 * passes none: it would name the board's time server (ARCH-112). */
static int dhcp_servers(char *out)
{
	int fd = open(ntp_servers, O_RDONLY | O_NOFOLLOW | O_NONBLOCK);
	char text[NTP_MAX];
	struct stat st;
	ssize_t n;
	size_t i, used = 0;

	/* The file, ours alone, read whole. */
	if (fd < 0)
		return 0;
	n = fstat(fd, &st) || !S_ISREG(st.st_mode) || st.st_uid != geteuid() || (st.st_mode & 022)
		? -1 : read(fd, text, sizeof(text));
	close(fd);
	if (n < 0 || n == (ssize_t)sizeof(text)) {
		fprintf(stderr, "zesdr-launch: %s is not root's alone, or too long: no %s\n",
			ntp_servers, NTP_VARIABLE);
		return 0;
	}

	/* Its words, joined by commas. */
	for (i = 0; i < (size_t)n; i++) {
		char c = text[i];

		if (isspace((unsigned char)c)) {
			if (used && out[used - 1] != ',')
				out[used++] = ',';
		} else if (isalnum((unsigned char)c) || strchr(".-:[]", c)) {
			out[used++] = c;
		} else {
			fprintf(stderr, "zesdr-launch: %s holds more than servers' names: no %s\n",
				ntp_servers, NTP_VARIABLE);
			return 0;
		}
	}
	if (used && out[used - 1] == ',')
		used--;
	out[used] = '\0';
	return used > 0;
}

/* The file at `path`, at most CONFIG_MAX bytes, NUL-terminated, its length
 * in `*len`: a buffer the caller frees, or NULL when it cannot be read or
 * is larger. */
static char *read_file(const char *path, size_t *len)
{
	char *buf = malloc(CONFIG_MAX + 1);
	int fd = open(path, O_RDONLY);
	ssize_t n = 0;

	*len = 0;
	if (buf && fd >= 0)
		while (*len <= CONFIG_MAX && (n = read(fd, buf + *len, CONFIG_MAX + 1 - *len)) > 0)
			*len += n;
	if (fd >= 0)
		close(fd);
	if (!buf || fd < 0 || n < 0 || *len > CONFIG_MAX) {
		free(buf);
		return NULL;
	}
	buf[*len] = '\0';
	return buf;
}

/* `text` written as the file at `path`, made or emptied: 0, or -1. */
static int write_file(const char *path, const char *text)
{
	FILE *f = fopen(path, "w");

	if (!f)
		return -1;
	fputs(text, f);
	return fclose(f);
}

/* The mount objects: /media's tmpfs, the container's directory on the card
 * at its own path, writable (ARCH-134), the scratch tmpfs, /run/zesdr, the
 * container's folder of the store at its own path when `folder` is not
 * NULL (ARCH-135), every device in /dev/zesdr in name order when `devices`
 * (REQ-APP-001, ARCH-111), /sys. */
static void board_mounts(char *extra, size_t size, const char *dir, const char *folder, int devices)
{
	char path[PATH_MAX];
	struct dirent **names = NULL;
	struct stat st;
	size_t used;
	int i, n;

	/* What every container gets. */
	used = snprintf(extra, size,
			"{\"destination\": \"/media\", \"type\": \"tmpfs\", \"source\": \"tmpfs\", "
			"\"options\": [\"nosuid\", \"nodev\", \"noexec\", \"mode=755\", \"size=64k\"]}, "
			"{\"destination\": \"%s\", \"type\": \"bind\", \"source\": \"%s\", "
			"\"options\": [\"bind\", \"rw\", \"nosuid\", \"nodev\"]}, "
			"{\"destination\": \"/media/temp\", \"type\": \"tmpfs\", \"source\": \"tmpfs\", "
			"\"options\": [\"nosuid\", \"nodev\", \"mode=1777\", \"size=64m\"]}, "
			"{\"destination\": \"%s\", \"type\": \"bind\", \"source\": \"%s\", "
			"\"options\": [\"bind\", \"nosuid\", \"nodev\", \"noexec\"]}, ",
			dir, dir, run_zesdr, run_zesdr);
	if (used >= size)
		fail("the path %s is too long", dir);

	/* Its folder of the store, for a container that asks for it. */
	if (folder) {
		used += snprintf(extra + used, size - used,
				 "{\"destination\": \"%s\", \"type\": \"bind\", \"source\": \"%s\", "
				 "\"options\": [\"bind\", \"rw\", \"nosuid\", \"nodev\"]}, ",
				 folder, folder);
		if (used >= size)
			fail("the path %s is too long", folder);
	}

	/* The radio's devices, for a container that asks for them. */
	n = devices ? scandir(dev_zesdr, &names, NULL, alphasort) : 0;
	for (i = 0; i < n; i++) {
		const char *device = names[i]->d_name;

		join(path, dev_zesdr, device);
		if (device[0] != '.' && !stat(path, &st) && (S_ISCHR(st.st_mode) || S_ISREG(st.st_mode))) {
			used += snprintf(extra + used, size - used,
					 "{\"destination\": \"/dev/zesdr/%s\", \"type\": \"bind\", "
					 "\"source\": \"%s\", \"options\": [\"bind\", \"rw\", \"nosuid\", "
					 "\"noexec\"]}, ", device, path);
			if (used >= size)
				fail("the devices in %s are too many", dev_zesdr);
		}
		free(names[i]);
	}
	free(names);

	/* /sys, last. */
	if ((size_t)snprintf(extra + used, size - used,
			     "{\"destination\": \"/sys\", \"type\": \"bind\", \"source\": \"/sys\", "
			     "\"options\": [\"rbind\", \"ro\", \"nosuid\", \"nodev\", \"noexec\"]}")
	    >= size - used)
		fail("the devices in %s are too many", dev_zesdr);
}

/* Whether `name` is a container's: 1 to NAME_MAX_LEN characters, lower
 * case letters, digits, "_", "." and "-", beginning with a letter or a
 * digit. */
static int valid_name(const char *name)
{
	size_t i, n = strlen(name);

	if (!n || n > NAME_MAX_LEN || !(islower((unsigned char)name[0]) || isdigit((unsigned char)name[0])))
		return 0;
	for (i = 0; i < n; i++)
		if (!islower((unsigned char)name[i]) && !isdigit((unsigned char)name[i]) &&
		    !strchr("_.-", name[i]))
			return 0;
	return 1;
}

/* DIR's real path: below MEDIA/sd, not the card's root itself. */
static int on_card(const char *dir)
{
	size_t n = strlen(media);

	return !strncmp(dir, media, n) && !strncmp(dir + n, "/sd/", 4) && dir[n + 4];
}

/* A process of its own, in a session of its own, copies the pipe's lines
 * to the console with the prefix before each, until the writers end. */
int console_pipe(const char *prefix)
{
	int fds[2], status;
	pid_t pid;

	if (pipe(fds))
		return -1;
	pid = fork();
	if (pid < 0)
		return -1;
	if (!pid) {
		/* Forked, not exec'd: it holds every descriptor of its
		 * parent, among them the write ends of other console pipes,
		 * which would never reach their end while it runs. It keeps
		 * its own pipe's read end (3) and the console (4) alone, their
		 * copies taken from the lowest free descriptors from FD_KEPT
		 * on, where the dup2s below cannot overwrite them; the read
		 * end's before stdin becomes /dev/null, stdout and stderr
		 * after it. */
		int high_in = fcntl(fds[0], F_DUPFD, FD_KEPT), out, high_out, fd;
		long open_max = sysconf(_SC_OPEN_MAX);
		char *line = NULL;
		size_t size = 0;
		ssize_t n;

		child_setup(-1, 1);
		if (fork())
			_exit(0);
		out = open(console, O_WRONLY | O_NOCTTY | O_APPEND);
		high_out = out < 0 ? -1 : fcntl(out, F_DUPFD, FD_KEPT);
		if (high_in < 0)
			_exit(1);
		dup2(0, 1);
		dup2(0, 2);
		dup2(high_in, 3);
		out = high_out < 0 || dup2(high_out, 4) < 0 ? -1 : 4;
		if (out < 0)
			close(4);       /* It may be a lock of start's. */
		for (fd = FD_KEPT; fd < (open_max > 0 ? open_max : 1024); fd++)
			close(fd);
		FILE *in = fdopen(3, "r");

		while (in && (n = getline(&line, &size, in)) > 0)
			if (out >= 0 && dprintf(out, "%s: %.*s\n", prefix, (int)(line[n - 1] == '\n' ? n - 1 : n), line) < 0)
				break;
		_exit(0);
	}
	close(fds[0]);
	waitpid(pid, &status, 0);
	return fds[1];
}

/* crun wants a cgroup2 file system at /sys/fs/cgroup even without a
 * cgroup manager: mounted with the first container, not at boot. */
static int cgroup_mounted(void)
{
	struct statfs fs;
	char *mount[] = { "mount", "-t", "cgroup2", "cgroup2", (char *)cgroup, NULL };

	if (!statfs(cgroup, &fs) && fs.f_type == CGROUP2_MAGIC)
		return 1;
	return !run(mount, -1, NULL, 0);
}

/* The folder of the board's store of the container `name` from DIR,
 * /persistent/apps/ and its name, into `folder` (PATH_MAX), made where it
 * is missing, the user's and group's of the configuration's process.user
 * (root without one), mode 0700, and kept as it is where it exists
 * (ARCH-135). Refused, saying so, while the store is not mounted: the
 * card's loop starts the container again once it is. */
static void store_folder(const char *dir, const char *name, yajl_val config, char *folder)
{
	const char *uid_path[] = { "process", "user", "uid", NULL };
	const char *gid_path[] = { "process", "user", "gid", NULL };
	char *query[] = { "mountpoint", "-q", (char *)persistent, NULL }, apps[PATH_MAX];
	unsigned uid, gid;
	struct stat st;

	/* The store mounted, and the user the folder is made for. */
	if (run(query, -1, NULL, 0))
		fail("%s asks for its folder of the board's store, and %s is not mounted (yet)",
		     dir, persistent);
	if (id_of(yajl_tree_get(config, uid_path, yajl_t_any), &uid) ||
	    id_of(yajl_tree_get(config, gid_path, yajl_t_any), &gid))
		fail("%s/config.json has a process.user whose uid or gid is no number of a user", dir);

	/* apps/, root's, and the folder in it, made for its user. */
	join(apps, persistent, APPS);
	join(folder, apps, name);
	if (mkdir(apps, APPS_MODE) && errno != EEXIST)
		fail("cannot make %s: %s", apps, strerror(errno));
	if (!mkdir(folder, FOLDER_MODE) && chown(folder, uid, gid)) {
		int error = errno;

		rmdir(folder);
		fail("cannot give %s to %u:%u: %s", folder, uid, gid, strerror(error));
	}
	if (lstat(folder, &st) || !S_ISDIR(st.st_mode))
		fail("%s is no directory", folder);
}

/* The container's bundle at `bundle` removed: its root unmounted when
 * `mounted` (lazily, when a plain unmount fails), its config.json and its
 * directories. */
static void remove_bundle(const char *bundle, int mounted)
{
	char path[PATH_MAX];

	join(path, bundle, "rootfs");
	if (mounted) {
		char *umount[] = { "umount", path, NULL }, *lazy[] = { "umount", "-l", path, NULL };

		if (run(umount, -1, NULL, 0))
			run(lazy, -1, NULL, 0);
	}
	rmdir(path);
	join(path, bundle, "config.json");
	unlink(path);
	rmdir(bundle);
}

static void clear_ended(const char *name);

/* The container of the card's directory `arg` started, named `given` or
 * after the directory: its config.json checked and given the board's
 * mounts, its root mounted, crun run. fail() on any error. */
static void start(const char *arg, const char *given)
{
	char dir[PATH_MAX], path[PATH_MAX], bundle[PATH_MAX], rootfs[PATH_MAX], name[NAME_MAX_LEN + 1];
	char extra[BOARD_MOUNTS_SIZE], error[PATH_MAX + 64], why[CONFIG_WHY_SIZE], *json, *config;
	char servers[NTP_MAX], folder[PATH_MAX];
	yajl_val tree;
	struct stat st;
	size_t len, i;
	int out, mounted = 0, wants_folder;

	if (!realpath(arg, dir) || stat(dir, &st) || !S_ISDIR(st.st_mode))
		fail("no directory %s", arg);
	if (!on_card(dir))
		fail("%s is not on the card (below %s/sd)", dir, media);
	join(path, dir, "rootfs.sqfs");
	if (stat(path, &st) || !S_ISREG(st.st_mode))
		fail("no rootfs.sqfs in %s", dir);
	const char *source = given ? given : strrchr(dir, '/') + 1;

	if (strlen(source) > NAME_MAX_LEN)
		fail("the name %s is longer than %d characters", source, NAME_MAX_LEN);
	for (i = 0; i <= strlen(source); i++)
		name[i] = given ? source[i] : tolower((unsigned char)source[i]);
	if (!valid_name(name))
		fail("the name %s is not 1 to %d of a-z, 0-9, '_', '.', '-', starting with a letter or digit",
		     name, NAME_MAX_LEN);
	join(path, dir, "config.json");
	if (!(json = read_file(path, &len)))
		fail("no config.json in %s, or it is over %d bytes", dir, CONFIG_MAX);
	for (i = 0; dir[i]; i++)
		if (dir[i] == '"' || dir[i] == '\\' || (unsigned char)dir[i] < ' ')
			fail("%s has a character JSON would need escaped", dir);
	if (!(tree = parse_config(json, why, sizeof(why))))
		fail("%s %s", path, why);
	if ((wants_folder = annotated(tree, FOLDER_ANNOTATION)))
		store_folder(dir, name, tree, folder);
	board_mounts(extra, sizeof(extra), dir, wants_folder ? folder : NULL,
		     annotated(tree, DEVICES_ANNOTATION));
	/* DHCP's time servers, unless the card names its own (ARCH-112). */
	if (!(config = add_mounts(tree, extra, dhcp_servers(servers) ? servers : NULL, why, sizeof(why))))
		fail("%s %s", path, why);
	yajl_tree_free(tree);

	/* The bundle: its directory, the root's mount point, the config; one
	 * left by a container of the name that has ended cleared first. */
	clear_ended(name);
	join(bundle, containers, name);
	if (mkdir(bundle, 0755))
		fail(errno == EEXIST ? "%s runs already (zesdr-launch stop %s)" : "cannot make %s", name,
		     errno == EEXIST ? name : bundle);
	join(rootfs, bundle, "rootfs");
	join(path, bundle, "config.json");
	if (mkdir(rootfs, 0755) || write_file(path, config)) {
		snprintf(error, sizeof(error), "cannot write %s", path);
		goto undo;
	}

	/* What containers need, mounted now; the root mounted. */
	if (!cgroup_mounted()) {
		snprintf(error, sizeof(error), "no cgroup2 file system at %s (mount)", cgroup);
		goto undo;
	}
	join(path, dir, "rootfs.sqfs");
	char *mount[] = { "mount", "-t", "squashfs", "-o", "loop,ro", path, rootfs, NULL };
	if (run(mount, -1, NULL, 0)) {
		snprintf(error, sizeof(error), "%s does not mount as squashfs", path);
		goto undo;
	}
	mounted = 1;

	/* crun starts it detached, its output to the console. */
	if ((out = console_pipe(name)) < 0) {
		snprintf(error, sizeof(error), "no pipe to the console");
		goto undo;
	}
	char *crun[] = { CRUN, "run", "--no-new-keyring", "-d", "--bundle", bundle, name, NULL };
	if (run(crun, out, NULL, 0)) {
		close(out);
		snprintf(error, sizeof(error), "crun did not start %s (its message is on the console)", name);
		goto undo;
	}
	close(out);
	fprintf(stderr, "zesdr-launch: %s runs, from %s\n", name, dir);
	return;

	/* Whatever failed, what was made is undone: the bundle and the root's
	 * mount; a folder of the store stays, as at a stop (ARCH-135). */
undo:
	remove_bundle(bundle, mounted);
	fail("%s", error);
}

/* The board's address on the network as board-address prints it (eth0's
 * IPv4 address that is not the on-board link's, REQ-NET-005): 1 with it in
 * `out`, 0 while it has none. */
static int board_address(char *out, size_t size)
{
	char *argv[] = { "board-address", NULL };

	if (run(argv, -1, out, size))
		return 0;
	out[strcspn(out, "\n")] = '\0';
	return out[0] != '\0';
}

/* Where the board is: its name and address with their URLs, once it has
 * an address (wait_s at most). */
static void announce(void)
{
	char host[256] = "zesdr", ip[ADDRESS_SIZE];
	struct timespec second = { 1, 0 };
	int i;

	gethostname(host, sizeof(host) - 1);
	for (i = 0; !board_address(ip, sizeof(ip)); i++) {
		if (i == wait_s) {
			fprintf(stderr, "zesdr-launch: %s.local has no network address after %d s: "
				"https://%s.local/ once it has one\n", host, wait_s, host);
			return;
		}
		if (!i)
			fprintf(stderr, "zesdr-launch: waiting for a network address\n");
		nanosleep(&second, NULL);
	}
	fprintf(stderr, "zesdr-launch: %s.local at %s: https://%s.local/ and https://%s/\n", host, ip,
		host, ip);
}

/* What crun says of the container `name`, into `out` (STATUS_SIZE): its
 * state's "status" (running, stopped, created, paused), read by yajl;
 * "none" when crun knows no container of the name, "unknown" when its
 * answer is neither. Into *pid, unless NULL, its state's "pid", its first
 * process, or 0 when the state names none. */
static void status_of(const char *name, char *out, pid_t *pid)
{
	char *query[] = { CRUN, "state", (char *)name, NULL }, state[STATE_SIZE] = "";
	const char *path[] = { "status", NULL }, *pid_path[] = { "pid", NULL };
	int code = run(query, -1, state, sizeof(state));
	yajl_val tree = code ? NULL : yajl_tree_parse(state, NULL, 0);
	yajl_val status = tree ? yajl_tree_get(tree, path, yajl_t_string) : NULL;
	yajl_val first = tree ? yajl_tree_get(tree, pid_path, yajl_t_number) : NULL;

	if (status && strlen(status->u.string) < STATUS_SIZE)
		snprintf(out, STATUS_SIZE, "%s", status->u.string);
	else
		snprintf(out, STATUS_SIZE, code && strstr(state, "does not exist") ? "none" : "unknown");
	if (pid)
		*pid = first && YAJL_IS_INTEGER(first) && YAJL_GET_INTEGER(first) > 0 &&
		       YAJL_GET_INTEGER(first) <= INT32_MAX ? (pid_t)YAJL_GET_INTEGER(first) : 0;
	yajl_tree_free(tree);
}

/* A descriptor of the running container `name`'s first process (a
 * pidfd), which names that process until its parent has reaped it; -1
 * when the container does not run, or the process has gone already.
 * Taken before the container is signalled, so that its pid names that
 * process and no later one. */
static int first_process(const char *name)
{
	char status[STATUS_SIZE];
	pid_t pid;

	status_of(name, status, &pid);
	if (strcmp(status, "running") || !pid)
		return -1;
	return syscall(SYS_pidfd_open, pid, 0);
}

/* Whether the process of the pidfd `fd` has gone within END_WAIT_MS:
 * ended and reaped by its parent, so that a signal to it finds no
 * process; 1 for no process (-1). */
static int ended(int fd)
{
	struct timespec tick = { 0, 10 * 1000 * 1000 };
	int waited;

	if (fd < 0)
		return 1;
	for (waited = 0; waited <= END_WAIT_MS; waited += 10) {
		if (syscall(SYS_pidfd_send_signal, fd, 0, NULL, 0) && errno == ESRCH)
			return 1;
		nanosleep(&tick, NULL);
	}
	return 0;
}

/* Whether the container NAME's first process runs, by crun's state. */
static int running(const char *name)
{
	char status[STATUS_SIZE];

	status_of(name, status, NULL);
	return !strcmp(status, "running");
}

/* Every container, a line each in name order: its name and its status
 * (status_of); ARCH-113: the radio server's loop starts it again when it
 * does not run. */
static int list(void)
{
	struct dirent **names = NULL;
	char status[STATUS_SIZE];
	int i, n = scandir(containers, &names, NULL, alphasort);

	for (i = 0; i < n; i++) {
		if (valid_name(names[i]->d_name)) {
			status_of(names[i]->d_name, status, NULL);
			printf("%s %s\n", names[i]->d_name, status);
		}
		free(names[i]);
	}
	free(names);
	return 0;
}

/* NAME stopped as `stop NAME` does: 0, or 1 when there is no such
 * container, its first process has not gone, or crun does not delete
 * it. */
static int stop(const char *name)
{
	char bundle[PATH_MAX];
	struct timespec tick = { 0, 100 * 1000 * 1000 };
	struct stat st;
	int i, deleted, gone, known = valid_name(name);

	if (known)
		join(bundle, containers, name);
	if (!known || stat(bundle, &st) || !S_ISDIR(st.st_mode)) {
		fprintf(stderr, "zesdr-launch: no container %s\n", name);
		return 1;
	}
	char *term[] = { CRUN, "kill", (char *)name, "TERM", NULL };
	char *delete[] = { CRUN, "delete", "-f", (char *)name, NULL };
	int null = open("/dev/null", O_WRONLY), first = first_process(name);

	/* TERM, its grace while crun reports the container running, then
	 * KILL to the first process; it is waited for until its parent has
	 * reaped it, and only then is the container deleted, so that a stop
	 * that fails leaves crun's state, and a later stop finds the process
	 * again. */
	run(term, null, NULL, 0);
	for (i = 0; i < STOP_POLLS && running(name); i++)
		nanosleep(&tick, NULL);
	if (first >= 0)
		syscall(SYS_pidfd_send_signal, first, SIGKILL, NULL, 0);
	gone = ended(first);
	if (first >= 0)
		close(first);
	if (!gone) {
		if (null >= 0)
			close(null);
		fprintf(stderr, "zesdr-launch: %s's first process has not ended within %d s: its bundle "
			"and its root stay\n", name, END_WAIT_MS / 1000);
		return 1;
	}
	deleted = !run(delete, null, NULL, 0);
	if (null >= 0)
		close(null);
	if (!deleted) {
		fprintf(stderr, "zesdr-launch: crun did not delete %s: its bundle and its root stay\n",
			name);
		return 1;
	}
	remove_bundle(bundle, 1);
	fprintf(stderr, "zesdr-launch: %s stopped\n", name);
	return 0;
}

/* The container NAME, when its first process has ended, cleared away as
 * stop does it, its bundle and its mounts, so that start never takes it
 * for one that runs; fail() when crun does not delete it. Under the lock
 * (lock_containers): no other start is between its bundle and crun. */
static void clear_ended(const char *name)
{
	char bundle[PATH_MAX];
	struct stat st;

	join(bundle, containers, name);
	if (!stat(bundle, &st) && !running(name) && stop(name))
		fail("%s has ended and crun does not delete it: not started", name);
}

int lock_containers(void)
{
	int fd;

	mkdir(containers, 0755);
	fd = open(containers, O_RDONLY | O_DIRECTORY | O_CLOEXEC);
	if (fd >= 0 && flock(fd, LOCK_EX)) {
		close(fd);
		fd = -1;
	}
	return fd;
}

int stop_all(void)
{
	DIR *d = opendir(containers);
	struct dirent *e;
	int ret = 0;

	if (!d)
		return 0;               /* None ever started. */
	while ((e = readdir(d)))
		if (e->d_name[0] != '.')
			ret |= stop(e->d_name);
	closedir(d);
	return ret;
}

int main(int argc, char **argv)
{
	int lock = -1, card_lock = -1;

	setvbuf(stdout, NULL, _IOLBF, 0);

	if (argc < 2)
		usage();
	if (geteuid())
		fail("run it as root: sudo zesdr-launch %s ...", argv[1]);
	/* One command at a time on the containers, the lock held to the end,
	 * start's until crun has started the container (watch and eject take
	 * it only where they stop containers); start's after the card's
	 * window lock (ARCH-134). */
	if (!strcmp(argv[1], "start") && (argc == 3 || argc == 4))
		card_lock = lock_window();
	if ((!strcmp(argv[1], "start") || !strcmp(argv[1], "stop") || !strcmp(argv[1], "list")) &&
	    (lock = lock_containers()) < 0)
		fail("cannot lock %s: %s", containers, strerror(errno));
	if (!strcmp(argv[1], "start") && (argc == 3 || argc == 4)) {
		/* Where the board is, said by a process of its own, so that
		 * start returns once crun has started the container
		 * (ARCH-113). */
		pid_t announcer;

		start(argv[2], argc == 4 ? argv[3] : NULL);
		close(lock);
		close(card_lock);
		if (!(announcer = fork())) {
			announce();
			_exit(0);
		}
		if (announcer < 0)
			fprintf(stderr, "zesdr-launch: where the board is goes unsaid: fork: %s\n",
				strerror(errno));
	}
	else if (!strcmp(argv[1], "stop") && argc == 3)
		return !strcmp(argv[2], "--all") ? stop_all() : stop(argv[2]);
	else if (!strcmp(argv[1], "watch") && argc == 2)
		return watch();
	else if (!strcmp(argv[1], "eject") && argc == 2)
		return eject();
	else if (!strcmp(argv[1], "autoexec") && argc == 2)
		return request_autoexec(0);
	else if (!strcmp(argv[1], "autoexec") && argc == 3 && !strcmp(argv[2], "stop"))
		return request_autoexec(1);
	else if (!strcmp(argv[1], "list") && argc == 2)
		return list();
	else if (!strcmp(argv[1], "write") && argc >= 4 && !strcmp(argv[2], "--"))
		return write_window(argv + 3);
	else
		usage();
	return 0;
}
