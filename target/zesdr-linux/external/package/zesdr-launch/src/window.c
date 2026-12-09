/*
 * window.c: zesdr-launch write, a window in which the microSD card is
 * writable (ARCH-134)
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
 * zesdr-launch write -- COMMAND [ARG...], as root: the card, read-only at
 * every other instant, remounted writable (mount -o remount,rw /media/sd),
 * COMMAND run with zesdr-launch's own standard input, output and error,
 * environment and directory, then sync, and the card remounted read-only,
 * on every way out: COMMAND's failure, and a signal (SIGINT, SIGTERM,
 * SIGHUP, SIGQUIT) that reaches zesdr-launch, which passes it on to
 * COMMAND and waits for its end. The exit status is COMMAND's (128 and the
 * signal's number when a signal ended it, 127 when it cannot run), or 1
 * when a remount fails: a card that does not become writable runs nothing,
 * and one that does not become read-only again is said, with every process
 * that keeps a file of it open for writing (its pid, its name, the file)
 * and every loop device that holds a file of it, what keeps a file system
 * from becoming read-only; a card no longer mounted then (pulled or
 * ejected during the window) is said as such. One window at a time: each
 * holds an exclusive lock on /run/zesdr-launch.card (flock), waiting for
 * it, before anything is held of the signals; start holds the same lock
 * while it mounts a container's root and starts the container
 * (zesdr-launch.c, ARCH-134), so that a window's command starts none.
 * mount's and sync's output goes to standard error, so that standard
 * output is COMMAND's alone (the token that a mint prints).
 */

#define _GNU_SOURCE
#include <ctype.h>
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/file.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <unistd.h>

#include "launch.h"

#define WINDOW_LOCK    "zesdr-launch.card"      /* In run_dir: one window at a time. */
#define SIGNAL_STATUS  128                      /* Plus its number: a command a signal ended. */
#define NOT_RUN_STATUS 127                      /* A command that cannot run. */
#define FDINFO_SIZE    256                      /* The head of an fdinfo, its flags in it. */
#define COMM_SIZE      32                       /* A process's name, its NUL included. */

static const char *proc = "/proc";

/* The signals that would cut a window: held while it is open, and passed
 * on to its command. */
static const int window_signals[] = { SIGINT, SIGTERM, SIGHUP, SIGQUIT };

/* See launch.h. */
int lock_window(void)
{
	char path[PATH_MAX];
	int fd;

	join(path, run_dir, WINDOW_LOCK);
	fd = open(path, O_RDWR | O_CREAT | O_CLOEXEC | O_NOFOLLOW, 0600);
	if (fd < 0 || flock(fd, LOCK_EX))
		fail("cannot lock %s: %s", path, strerror(errno));
	return fd;
}

/* The card at `dir` remounted writable (rw 1) or read-only (rw 0): mount's
 * exit status, its output on standard error. */
static int remount(const char *dir, int rw)
{
	char *argv[] = { "mount", "-o", rw ? "remount,rw" : "remount,ro", (char *)dir, NULL };

	return run(argv, STDERR_FILENO, NULL, 0);
}

/* Whether the descriptor `fd` of the process `pid` is open for writing, by
 * the flags of its fdinfo, in octal. */
static int open_for_writing(const char *pid, const char *fd)
{
	char path[PATH_MAX], text[FDINFO_SIZE], *flags;
	ssize_t n = -1;
	int info;

	snprintf(path, sizeof(path), "%s/%s/fdinfo/%s", proc, pid, fd);
	if ((info = open(path, O_RDONLY | O_CLOEXEC)) >= 0) {
		n = read(info, text, sizeof(text) - 1);
		close(info);
	}
	if (n <= 0)
		return 0;
	text[n] = '\0';
	flags = strstr(text, "flags:");
	return flags && (strtoul(flags + strlen("flags:"), NULL, 8) & O_ACCMODE) != O_RDONLY;
}

/* The process `pid`'s name into `name` (COMM_SIZE), "?" when it has gone. */
static void process_name(const char *pid, char *name)
{
	char path[PATH_MAX];
	FILE *f;

	snprintf(path, sizeof(path), "%s/%s/comm", proc, pid);
	snprintf(name, COMM_SIZE, "?");
	if ((f = fopen(path, "re"))) {
		if (fgets(name, COMM_SIZE, f))
			name[strcspn(name, "\n")] = '\0';
		fclose(f);
	}
}

/* Every process that keeps a file of the device `card` open for writing,
 * a line each on standard error: what keeps the card from becoming
 * read-only. */
static void name_writers(dev_t card)
{
	char fds[PATH_MAX], link[PATH_MAX], target[PATH_MAX], name[COMM_SIZE];
	DIR *processes = opendir(proc), *open_files;
	struct dirent *p, *f;
	struct stat st;
	ssize_t n;

	while (processes && (p = readdir(processes))) {
		/* A process's descriptors, those of the card open for
		 * writing. */
		if (!isdigit((unsigned char)p->d_name[0]))
			continue;
		snprintf(fds, sizeof(fds), "%s/%s/fd", proc, p->d_name);
		if (!(open_files = opendir(fds)))
			continue;
		while ((f = readdir(open_files))) {
			if (f->d_name[0] == '.' || (size_t)snprintf(link, sizeof(link), "%s/%s", fds, f->d_name)
			    >= sizeof(link) || stat(link, &st) || st.st_dev != card ||
			    !open_for_writing(p->d_name, f->d_name))
				continue;
			n = readlink(link, target, sizeof(target) - 1);
			target[n < 0 ? 0 : n] = '\0';
			process_name(p->d_name, name);
			fprintf(stderr, "zesdr-launch: process %s (%s) keeps %s open for writing\n",
				p->d_name, name, target);
		}
		closedir(open_files);
	}
	if (processes)
		closedir(processes);
}

/* Every loop device whose backing file lies on the card at `card`, a line
 * each on standard error: a root that one holds, unlinked, keeps the card
 * from becoming read-only as well. */
static void name_loops(const char *card)
{
	char path[PATH_MAX], file[PATH_MAX];
	DIR *blocks = opendir(sys_block);
	size_t n = strlen(card);
	struct dirent *b;
	FILE *f;

	while (blocks && (b = readdir(blocks))) {
		/* A loop device's backing file, the card's below its mount. */
		if (strncmp(b->d_name, "loop", strlen("loop")))
			continue;
		snprintf(path, sizeof(path), "%s/%s/loop/backing_file", sys_block, b->d_name);
		if (!(f = fopen(path, "re")))
			continue;
		if (fgets(file, sizeof(file), f) && !strncmp(file, card, n) && file[n] == '/') {
			file[strcspn(file, "\n")] = '\0';
			fprintf(stderr, "zesdr-launch: %s holds %s\n", b->d_name, file);
		}
		fclose(f);
	}
	if (blocks)
		closedir(blocks);
}

/* The command's end awaited, each signal of `mask` but SIGCHLD passed on
 * to it: its exit status, SIGNAL_STATUS and the signal's number when one
 * ended it. */
static int command_status(pid_t pid, const sigset_t *mask)
{
	siginfo_t si;
	int code;

	for (;;) {
		if (sigwaitinfo(mask, &si) < 0)
			continue;               /* EINTR: wait again. */
		if (si.si_signo != SIGCHLD) {
			kill(pid, si.si_signo);
			continue;
		}
		if (waitpid(pid, &code, WNOHANG) == pid)
			return WIFEXITED(code) ? WEXITSTATUS(code) : SIGNAL_STATUS + WTERMSIG(code);
	}
}

int write_window(char *const argv[])
{
	char card[PATH_MAX], *sync_argv[] = { "sync", NULL };
	char *query[] = { "mountpoint", "-q", card, NULL };
	int lock = lock_window(), status;
	struct stat st;
	sigset_t mask;
	size_t k;
	pid_t pid;

	/* The window's signals held from here, SIGCHLD with them, so that
	 * nothing ends it with the card writable. */
	join(card, media, "sd");
	sigemptyset(&mask);
	for (k = 0; k < sizeof(window_signals) / sizeof(window_signals[0]); k++)
		sigaddset(&mask, window_signals[k]);
	sigaddset(&mask, SIGCHLD);
	sigprocmask(SIG_BLOCK, &mask, NULL);

	/* The card writable, or nothing runs. */
	if (remount(card, 1)) {
		fprintf(stderr, "zesdr-launch: the card at %s does not remount writable: %s was not run\n",
			card, argv[0]);
		close(lock);
		return 1;
	}

	/* The command, with our standard input, output and error, its signals
	 * as they were before the window. */
	pid = fork();
	if (!pid) {
		sigprocmask(SIG_UNBLOCK, &mask, NULL);
		execvp(argv[0], argv);
		fprintf(stderr, "zesdr-launch: cannot run %s: %s\n", argv[0], strerror(errno));
		_exit(NOT_RUN_STATUS);
	}
	if (pid < 0) {
		fprintf(stderr, "zesdr-launch: cannot run %s: fork: %s\n", argv[0], strerror(errno));
		status = 1;
	} else {
		status = command_status(pid, &mask);
	}

	/* Written out and read-only again; a card that stays writable is said,
	 * with what keeps it so, and one that went out or was ejected during
	 * the window as such: nothing of it stays writable. */
	run(sync_argv, STDERR_FILENO, NULL, 0);
	if (remount(card, 0)) {
		if (run(query, -1, NULL, 0)) {
			fprintf(stderr, "zesdr-launch: the card at %s is no longer mounted: it went out "
				"or was ejected during the window, and what was written may be lost\n",
				card);
		} else {
			fprintf(stderr, "zesdr-launch: the card at %s does not remount read-only: it "
				"stays writable until what keeps it so ends and a window closes again\n",
				card);
			if (!stat(card, &st))
				name_writers(st.st_dev);
			name_loops(card);
		}
		status = 1;
	}
	close(lock);
	return status;
}
