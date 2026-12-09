/*
 * launch.h: zesdr-launch's parts shared by its commands (zesdr-launch.c)
 * and its card watcher (watch.c)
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
 * The places, the running of commands and the console's copier, the stop
 * of every container, and the card's write window.
 */

#ifndef __ZESDR_LINUX_EXTERNAL_PACKAGE_ZESDR_LAUNCH_LAUNCH_H__
#define __ZESDR_LINUX_EXTERNAL_PACKAGE_ZESDR_LAUNCH_LAUNCH_H__

#include <stddef.h>

extern const char *media;               /* The card's mount point's parent. */
extern const char *containers;          /* The running containers' bundles. */
extern const char *console;             /* Where container output goes. */
extern const char *dev_zesdr;           /* The radio's devices' links. */
extern const char *run_dir;             /* /run: the watcher's pid, the window's lock. */
extern const char *persistent;          /* The board's store's mount point. */
extern const char *sys_block;           /* The block devices: the card's, the loops. */

/* Prints "zesdr-launch: " and the message on stderr, exits with 1. */
void fail(const char *fmt, ...) __attribute__((format(printf, 1, 2), noreturn));

/* a/b into out (PATH_MAX); a path that does not fit is refused. */
void join(char *out, const char *a, const char *b);

/* A child's start, before it runs anything: the default signal mask (the
 * watcher blocks some), a session of its own when `session`, stdin from
 * /dev/null, stdout and stderr to `out` (-1: kept). */
void child_setup(int out, int session);

/* Runs argv as child_setup leaves it: stdout and stderr to out (-1: ours),
 * or with buf into buf. Its exit status, or -1. */
int run(char *const argv[], int out, char *buf, size_t size);

/* A pipe whose lines a process of its own copies to the console, prefix
 * before each: the write end, or -1. */
int console_pipe(const char *prefix);

/* The containers' exclusive lock (flock on their directory, made if
 * missing), waited for: its descriptor, closed on exec, to close when the
 * work under it is done; -1 with errno when it cannot be taken. */
int lock_containers(void);

/* Stops every container: 0, or 1 when one could not be found. */
int stop_all(void);

/* zesdr-launch write -- COMMAND [ARG...] (window.c, ARCH-134): COMMAND,
 * argv, run with the card writable; its exit status, or 1 when the card
 * does not remount. */
int write_window(char *const argv[]);

/* The card's window lock (flock on run_dir's zesdr-launch.card), waited
 * for: its descriptor, closed on exec; a lock that cannot be taken ends
 * the run. A window holds it for its whole run, start while it mounts a
 * container's root (ARCH-134). */
int lock_window(void);

/* zesdr-launch watch and eject (watch.c). */
int watch(void);
int eject(void);
int request_autoexec(int stop);

#endif
