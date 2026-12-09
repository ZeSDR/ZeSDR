/*
 * watch.c: zesdr-launch watch, eject and autoexec: the microSD card taken
 * in as it goes in, its AUTOEXEC.BAT run, everything stopped as it goes out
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
 * zesdr-launch watch, as root, started by rcS at the boot's end, runs for
 * the board's life (REQ-APP-001):
 *   1. loads the slot's drivers alone (the Arasan SDHCI, MMC block
 *      devices): VFAT, and what a container needs, are built into the
 *      kernel;
 *   2. listens to the kernel's uevents for the card's block device,
 *      mmcblk0 (the slot has no card detect line: the controller polls it,
 *      broken-cd, REQ-APP-001); nothing of its own wakes it between
 *      events. A card already in when it starts is taken in at once;
 *   3. a card that goes in, once its partitions' events have settled: its
 *      partitions in order (the whole card without a partition table)
 *      scanned for VFAT, the first VFAT one mounted at /media/sd, read-only
 *      (nothing is lost or left marked in use when the card is pulled;
 *      sudo zesdr-launch write makes it writable for a window, ARCH-134),
 *      owned by zesdr, the others left alone. Then the first
 *      AUTOEXEC.BAT, in any case, in its root: refused without a #! line
 *      or over 64 KiB, copied to a new
 *      /run/autoexec/AUTOEXEC.BAT without its carriage returns (a copy
 *      that fails, a full /run, is removed and runs nothing), and run as
 *      zesdr in /media/sd, AUTOEXEC_DIR naming it, in a session of its own;
 *      its output on the console line by line, each prefixed "autoexec: ",
 *      and its end with its exit status. Once per insertion;
 *      /persistent/etc/autoexec-off keeps it from running, the card is
 *      mounted all the same;
 *   4. a card that goes out: the script's session stopped (TERM, KILL after
 *      3 s), the containers stopped, the AD9361 held in reset, the mount
 *      released (lazily: the card is gone). The hold (ARCH-108, -113): a
 *      radio server that died with its card, or that had to be killed,
 *      leaves the chip as it was, so the watcher, as root, takes the
 *      radio's lock (an exclusive flock on /dev/zesdr/rfic, ARCH-094),
 *      trying for up to LOCK_WAIT_MS, finds the line rst_n of
 *      /dev/zesdr/gpio by its name (the device tree's gpio-line-names),
 *      drives it low (RESETB), and lets the line and the lock go; the PS's
 *      GPIO controller keeps the line's value. A lock that another program
 *      still holds then leaves the chip to it; either is one console line.
 * Its own lines (sd: ...) go to its standard error, the console. Its pid
 * is in /run/zesdr-launch.pid.
 *
 * zesdr-launch eject, as root: asks the watcher (SIGUSR1) to do as for a
 * card that goes out, but to unmount cleanly (REQ-APP-004). A card that
 * umount cannot release within UMOUNT_BUSY_MS (a shell whose directory is
 * /media/sd, a file open) is remounted read-only, which writes everything
 * out, and left mounted: a lazy unmount is for a card that is gone alone.
 * The unmount is tried again meanwhile, as a stopped container's last hold
 * on the card goes a moment after crun reports it stopped. The watcher
 * answers with SIGUSR1 and the outcome as its value (sigqueue); eject says
 * the card can be removed, or that it is in use and whether it is
 * read-only now, exit status 1. A card ejected is taken in again once it
 * has been out.
 *
 * zesdr-launch autoexec, as root: asks the watcher (AUTOEXEC_SIGNAL) to run
 * the card's AUTOEXEC.BAT as at an insertion (3.), when a card is mounted
 * and no session of its script runs, a card's removal or eject ending it
 * as one run then (ARCH-113: the radio server's install, whose stop only
 * the script undoes). Request and answer are one real-time signal, queued
 * with sigqueue, so that a request beside another is never lost; the
 * watcher answers a queued request alone, to the process that asked, with
 * a value (enum answer). autoexec says a script run or one running
 * already, exit status 0, or another answer, exit status 1, as it does for
 * no watcher or no answer within ANSWER_WAIT_S; eject and autoexec say it
 * on standard error.
 *
 * zesdr-launch autoexec stop, as root: asks the watcher, by the same
 * signal with the request's kind as its value (enum request), to end the
 * session of the card's AUTOEXEC.BAT as a card that goes out ends it (4.),
 * and nothing else: the containers run on, the chip is not held and the
 * card stays mounted (ARCH-113). Nothing runs the script again until the
 * card goes in again or autoexec asks. autoexec stop says the script
 * stopped, or that none ran, exit status 0, or fails as autoexec does.
 */

#define _GNU_SOURCE
#include <ctype.h>
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <grp.h>
#include <limits.h>
#include <linux/gpio.h>
#include <linux/netlink.h>
#include <poll.h>
#include <pwd.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/file.h>
#include <sys/ioctl.h>
#include <sys/prctl.h>
#include <sys/signalfd.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

#include "launch.h"

#define CARD          "mmcblk0"         /* The slot's block device. */
#define SETTLE_MS     200               /* Quiet after its partitions' events. */
#define SCRIPT_MAX    65536             /* Bytes of an AUTOEXEC.BAT, at most. */
#define TERM_GRACE_MS 3000              /* Before KILL, on removal. */
#define EJECT_WAIT_S  60                /* For the watcher's answer. */
#define ANSWER_WAIT_S 15                /* For the watcher's answer to autoexec. */
#define AUTOEXEC_SIGNAL SIGRTMIN        /* autoexec's request and its answer. */
#define EVENT_SIZE    8192              /* A uevent's datagram, at most. */
#define RESET_LINE    "rst_n"           /* RESETB, by its name (ARCH-113). */
#define LOCK_WAIT_MS  3000              /* For the radio's lock, at a card's end. */
#define LOCK_POLL_MS  100
#define UMOUNT_BUSY_MS 1000             /* Eject's unmount retried, at most. */
#define UMOUNT_POLL_MS 50

static const char *devices = "/dev";
static const char *user = "zesdr";

/* What a release made of the card, eject's answer: unmounted, or left
 * mounted in use, read-only, or still writable when its remount failed. */
enum release { RELEASED, IN_USE_READ_ONLY, IN_USE_WRITABLE };

/* What autoexec asks the watcher, the value of its request. */
enum request { REQUEST_RUN, REQUEST_STOP };

/* The watcher's answers to autoexec. */
enum answer { AUTOEXEC_RUN, AUTOEXEC_RUNNING, AUTOEXEC_NOT_RUN, AUTOEXEC_NO_CARD,
	      AUTOEXEC_STOPPED, AUTOEXEC_NONE_RUNNING };

static struct {
	int present;            /* The card is in (by the events). */
	int settle;             /* Taking it in once its events are quiet. */
	long long settle_at;    /* When, in ms. */
	int mounted;            /* /media/sd holds it. */
	int ejected;            /* Released by eject: not again until out. */
	pid_t script;           /* The AUTOEXEC.BAT's session leader, or 0. */
} card;

/* The monotonic clock's time, in ms. */
static long long now_ms(void)
{
	struct timespec t;

	clock_gettime(CLOCK_MONOTONIC, &t);
	return (long long)t.tv_sec * 1000 + t.tv_nsec / 1000000;
}

/* Sleeps `ms` ms; a signal may end it early. */
static void sleep_ms(int ms)
{
	struct timespec t = { ms / 1000, (ms % 1000) * 1000000L };

	nanosleep(&t, NULL);
}

/* The card's mount point, media's sd, into `out` (PATH_MAX). */
static void mount_point(char *out)
{
	join(out, media, "sd");
}

/* The card's partitions in number order, or none: their names, count. */
static int partitions(char names[][NAME_MAX + 1], int max)
{
	char path[PATH_MAX];
	DIR *d;
	struct dirent *e;
	int n = 0, i, j;

	join(path, sys_block, CARD);
	if (!(d = opendir(path)))
		return 0;
	while ((e = readdir(d)) && n < max)
		if (!strncmp(e->d_name, CARD "p", sizeof(CARD)) && isdigit((unsigned char)e->d_name[sizeof(CARD)]))
			snprintf(names[n++], NAME_MAX + 1, "%s", e->d_name);
	closedir(d);
	for (i = 1; i < n; i++)                 /* By number: p2 before p10. */
		for (j = i; j > 0 && atoi(names[j] + sizeof(CARD)) < atoi(names[j - 1] + sizeof(CARD)); j--) {
			char t[NAME_MAX + 1];

			memcpy(t, names[j], sizeof(t));
			memcpy(names[j], names[j - 1], sizeof(t));
			memcpy(names[j - 1], t, sizeof(t));
		}
	return n;
}

/* The script's session ended: its status, the session forgotten. */
static void reap(int block)
{
	int status;

	if (card.script && waitpid(card.script, &status, block ? 0 : WNOHANG) == card.script)
		card.script = 0;
}

/* The session of the AUTOEXEC.BAT: a leader that runs it as the user and
 * writes its end into the same pipe, so that the end comes after its
 * output on the console. The leader then stays while anything the script
 * started runs (it is their subreaper, and reaps each as it ends, the
 * script running or not), so that its process group, which
 * the card's removal ends, outlives the script: a radio service started in
 * the background (REQ-APP-001) and the group's number with it, which no
 * other process can take while the leader lives. */
static void run_script(const char *script, const char *dir, const struct passwd *pw)
{
	int out = console_pipe("autoexec");
	pid_t pid;

	if (out < 0) {
		fprintf(stderr, "autoexec: no pipe to the console: %s not run\n", script);
		return;
	}
	pid = fork();
	if (pid < 0) {
		fprintf(stderr, "autoexec: %s: %s: not run\n", script, strerror(errno));
		close(out);
		return;
	}
	if (!pid) {
		int status = 0;
		pid_t child, ended = 0;

		/* The leader and the script share stdout and stderr, the
		 * pipe. */
		child_setup(out, 1);
		prctl(PR_SET_CHILD_SUBREAPER, 1);
		if (out > 2)
			close(out);
		child = fork();
		if (!child) {
			char *argv[] = { (char *)script, NULL };

			if (geteuid() == 0 && initgroups(pw->pw_name, pw->pw_gid))
				_exit(126);
			if (setgid(pw->pw_gid) || setuid(pw->pw_uid) || chdir(dir))
				_exit(126);
			setenv("HOME", pw->pw_dir, 1);
			setenv("USER", pw->pw_name, 1);
			setenv("AUTOEXEC_DIR", dir, 1);
			execv(script, argv);
			dprintf(1, "%s: %s\n", script, strerror(errno));
			_exit(127);
		}
		/* The script waited for, and meanwhile every orphan of it
		 * reaped as it ends: the leader is their subreaper, and a
		 * script may never end (the radio server's loop, ARCH-113), so
		 * an orphan waited for only after the script would stay a
		 * zombie as long as the card is in. A wait that fails leaves
		 * the script's status unknown: 127, as for one never run. */
		while (child > 0 && ended != child) {
			int any;

			ended = waitpid(-1, &any, 0);
			if (ended == child)
				status = any;
			else if (ended < 0 && errno != EINTR)
				break;
		}
		dprintf(1, "AUTOEXEC.BAT ended, exit status %d\n", ended != child ? 127 :
			WIFEXITED(status) ? WEXITSTATUS(status) : 128 + WTERMSIG(status));

		/* What it left running waited for, its orphans included. */
		while (wait(NULL) > 0 || errno == EINTR)
			;
		_exit(0);
	}
	close(out);
	card.script = pid;
}

/* The AUTOEXEC.BAT at path, from the card's root dir, unless it is off. */
static void autoexec(const char *path, const char *dir, const struct passwd *pw)
{
	char off[PATH_MAX], copy_dir[PATH_MAX], copy[PATH_MAX], head[2] = { 0 };
	struct stat st;
	FILE *in, *out;
	int c, copied;

	join(off, persistent, "etc/autoexec-off");
	if (!stat(off, &st)) {
		fprintf(stderr, "autoexec: off (%s): %s not run\n", off, path);
		return;
	}
	if (!(in = fopen(path, "rb"))) {
		fprintf(stderr, "autoexec: %s: %s: not run\n", path, strerror(errno));
		return;
	}
	if (fread(head, 1, 2, in) != 2 || memcmp(head, "#!", 2)) {
		fprintf(stderr, "autoexec: %s has no #! line: not run\n", path);
		fclose(in);
		return;
	}
	if (fstat(fileno(in), &st) || st.st_size > SCRIPT_MAX) {
		fprintf(stderr, "autoexec: %s is over %d bytes: not run\n", path, SCRIPT_MAX);
		fclose(in);
		return;
	}
	join(copy_dir, run_dir, "autoexec");
	mkdir(copy_dir, 0755);
	join(copy, copy_dir, "AUTOEXEC.BAT");
	unlink(copy);                           /* A new file: one still running keeps its own. */
	if (!(out = fopen(copy, "wb"))) {
		fprintf(stderr, "autoexec: %s: %s: %s not run\n", copy, strerror(errno), path);
		fclose(in);
		return;
	}
	rewind(in);
	while ((c = fgetc(in)) != EOF && (c == '\r' || fputc(c, out) != EOF))
		;
	copied = !ferror(in) && !ferror(out);
	fclose(in);
	if (fclose(out) || !copied) {
		fprintf(stderr, "autoexec: %s: %s: %s not run\n", copy, strerror(errno ? errno : EIO), path);
		unlink(copy);
		return;
	}
	if (chown(copy, pw->pw_uid, pw->pw_gid) && geteuid() == 0)
		fprintf(stderr, "autoexec: %s: %s\n", copy, strerror(errno));
	chmod(copy, 0755);
	fprintf(stderr, "autoexec: running %s\n", path);
	run_script(copy, dir, pw);
}

/* The first AUTOEXEC.BAT in the card's root dir, in any case, run as
 * autoexec() runs it: 1, or 0 when the card has none. */
static int card_script(const char *dir, const struct passwd *pw)
{
	DIR *d;
	struct dirent *e;
	int found = 0;

	if (!(d = opendir(dir)))
		return 0;
	while (!found && (e = readdir(d)))
		if (!strcasecmp(e->d_name, "autoexec.bat")) {
			char path[PATH_MAX];
			struct stat st;

			join(path, dir, e->d_name);
			if (!stat(path, &st) && S_ISREG(st.st_mode)) {
				autoexec(path, dir, pw);
				found = 1;
			}
		}
	closedir(d);
	return found;
}

/* The card goes in: its first VFAT partition mounted, its AUTOEXEC.BAT. */
static void inserted(void)
{
	char names[64][NAME_MAX + 1], dir[PATH_MAX], node[PATH_MAX], options[128];
	struct passwd *pw = getpwnam(user);
	int n, i, t;

	if (!pw) {
		fprintf(stderr, "sd: no user %s\n", user);
		return;
	}
	n = partitions(names, 64);
	if (!n) {
		snprintf(names[0], NAME_MAX + 1, "%s", CARD);
		n = 1;
	}
	mount_point(dir);
	mkdir(dir, 0755);
	snprintf(options, sizeof(options), "ro,uid=%u,gid=%u,fmask=0022,dmask=0022",
		 (unsigned)pw->pw_uid, (unsigned)pw->pw_gid);
	for (i = 0; i < n && !card.mounted; i++) {
		struct stat st;
		char *argv[] = { "mount", "-t", "vfat", "-o", options, node, dir, NULL };
		int null = open("/dev/null", O_WRONLY);

		join(node, devices, names[i]);
		for (t = 0; t < 20 && stat(node, &st); t++)
			sleep_ms(100);                  /* mdev makes the node. */
		if (!run(argv, null, NULL, 0)) {
			fprintf(stderr, "sd: %s at %s\n", names[i], dir);
			card.mounted = 1;
		} else
			fprintf(stderr, "sd: %s is no VFAT file system: skipped\n", names[i]);
		close(null);
	}
	if (!card.mounted) {
		rmdir(dir);
		fprintf(stderr, "sd: no VFAT partition on the card\n");
		return;
	}
	card_script(dir, pw);
}

/* The session of the card's AUTOEXEC.BAT ended, if one runs: TERM to its
 * group, KILL to what ignored it after TERM_GRACE_MS, the leader reaped. */
static void end_script(void)
{
	pid_t group = card.script;      /* Its session: the leader and the script. */
	int waited;

	if (!group)
		return;
	kill(-group, SIGTERM);
	for (waited = 0; waited < TERM_GRACE_MS; waited += 100) {
		reap(0);
		if (kill(-group, 0) && errno == ESRCH)
			break;
		sleep_ms(100);
	}
	kill(-group, SIGKILL);          /* What ignored TERM. */
	reap(1);
}

/* autoexec's request, from the process `from`, queued (code SI_QUEUE), of
 * the kind `what`: REQUEST_RUN the card's AUTOEXEC.BAT run as at an
 * insertion when a card is mounted and no session of its script runs,
 * REQUEST_STOP the session that runs ended and nothing else (ARCH-113);
 * the answer queued back to `from`. A signal that was not queued, from
 * kill, or of another kind gets no answer, which could end its sender. */
static void requested(pid_t from, int code, int what)
{
	char dir[PATH_MAX];
	struct passwd *pw;
	enum answer answer;

	if (code != SI_QUEUE || from <= 1) {
		fprintf(stderr, "autoexec: a request from %d not made with sigqueue: not answered\n", (int)from);
		return;
	}
	if (what != REQUEST_RUN && what != REQUEST_STOP) {
		fprintf(stderr, "autoexec: a request from %d of no kind it knows (%d): not answered\n",
			(int)from, what);
		return;
	}
	reap(0);                                /* A session that has just ended. */
	mount_point(dir);
	if (what == REQUEST_STOP) {
		answer = card.script ? AUTOEXEC_STOPPED : AUTOEXEC_NONE_RUNNING;
		end_script();
		if (answer == AUTOEXEC_STOPPED)
			fprintf(stderr, "autoexec: stopped on request\n");
	} else if (!card.mounted)
		answer = AUTOEXEC_NO_CARD;
	else if (card.script)
		answer = AUTOEXEC_RUNNING;
	else if (!(pw = getpwnam(user))) {
		fprintf(stderr, "sd: no user %s\n", user);
		answer = AUTOEXEC_NOT_RUN;
	} else {
		if (!card_script(dir, pw))
			fprintf(stderr, "autoexec: no AUTOEXEC.BAT in %s: nothing run\n", dir);
		answer = card.script ? AUTOEXEC_RUN : AUTOEXEC_NOT_RUN;
	}
	if (sigqueue(from, AUTOEXEC_SIGNAL, (union sigval){ .sival_int = answer }))
		fprintf(stderr, "autoexec: the answer to %d: %s\n", (int)from, strerror(errno));
}

/* A card that umount cannot release (it is in use): remounted read-only,
 * which writes everything out, and left mounted. */
static enum release in_use(const char *dir)
{
	char *read_only[] = { "mount", "-o", "remount,ro", (char *)dir, NULL };

	if (run(read_only, -1, NULL, 0)) {
		fprintf(stderr, "sd: the card is in use: left mounted, and it does not remount read-only\n");
		return IN_USE_WRITABLE;
	}
	fprintf(stderr, "sd: the card is in use: left mounted, read-only\n");
	return IN_USE_READ_ONLY;
}

/* The line `name` of the GPIO chip at fd: its number, or -1. */
static int line_by_name(int fd, const char *name)
{
	struct gpiochip_info chip;
	unsigned int i;

	if (ioctl(fd, GPIO_GET_CHIPINFO_IOCTL, &chip))
		return -1;
	for (i = 0; i < chip.lines; i++) {
		struct gpio_v2_line_info info = { .offset = i };

		if (!ioctl(fd, GPIO_V2_GET_LINEINFO_IOCTL, &info) && !strcmp(info.name, name))
			return (int)i;
	}
	return -1;
}

/* The line `offset` of the GPIO chip at fd driven low, as an output (a
 * requested output starts inactive, 0), and let go; 0 or -1. */
static int drive_low(int fd, int offset)
{
	struct gpio_v2_line_request req = { .offsets = { (unsigned int)offset }, .num_lines = 1,
					    .config = { .flags = GPIO_V2_LINE_FLAG_OUTPUT } };

	snprintf(req.consumer, sizeof(req.consumer), "zesdr-launch");
	if (ioctl(fd, GPIO_V2_GET_LINE_IOCTL, &req))
		return -1;
	close(req.fd);
	return 0;
}

/* The AD9361 held in reset once the card's containers are stopped
 * (ARCH-108, -113): under the radio's lock, taken within LOCK_WAIT_MS, its
 * reset line found by name and driven low; one console line. */
static void hold_chip(void)
{
	char path[PATH_MAX];
	int lock, chip, line, waited = 0;

	/* The radio's lock, which a server just killed may hold for a while;
	 * then the chip left to whoever still holds it. */
	join(path, dev_zesdr, "rfic");
	if ((lock = open(path, O_RDWR | O_CLOEXEC)) < 0) {
		fprintf(stderr, "sd: no %s: the AD9361 left as it is\n", path);
		return;
	}
	while (flock(lock, LOCK_EX | LOCK_NB) && waited < LOCK_WAIT_MS) {
		sleep_ms(LOCK_POLL_MS);
		waited += LOCK_POLL_MS;
	}
	if (waited >= LOCK_WAIT_MS && flock(lock, LOCK_EX | LOCK_NB)) {
		fprintf(stderr, "sd: the radio's lock is held: the AD9361 left to its holder\n");
		close(lock);
		return;
	}

	/* RESETB low, through its line found by name; the lock let go. */
	join(path, dev_zesdr, "gpio");
	if ((chip = open(path, O_RDWR | O_CLOEXEC)) < 0)
		fprintf(stderr, "sd: no %s: the AD9361 left as it is\n", path);
	else if ((line = line_by_name(chip, RESET_LINE)) < 0)
		fprintf(stderr, "sd: no line %s on %s: the AD9361 left as it is\n", RESET_LINE, path);
	else if (drive_low(chip, line))
		fprintf(stderr, "sd: %s's line %s: %s: the AD9361 left as it is\n", path, RESET_LINE, strerror(errno));
	else
		fprintf(stderr, "sd: the AD9361 held in reset\n");
	if (chip >= 0)
		close(chip);
	close(lock);
}

/* The card at dir unmounted cleanly: 1, or 0 when it is still in use after
 * UMOUNT_BUSY_MS. A container stopped just before lets go of the card a
 * moment after crun reports it stopped (its mount namespace's last
 * references), so a card busy at the first try is tried again. */
static int unmounted(const char *dir)
{
	char *now[] = { "umount", (char *)dir, NULL };
	int waited;

	for (waited = 0; run(now, -1, NULL, 0); waited += UMOUNT_POLL_MS) {
		if (waited >= UMOUNT_BUSY_MS)
			return 0;
		sleep_ms(UMOUNT_POLL_MS);
	}
	return 1;
}

/* The card goes out (clean 0) or is ejected (clean 1): the script's
 * session stopped, the containers, the chip held in reset, the mount:
 * lazily for a card that is gone, cleanly for one ejected, which stays
 * mounted when it is in use. */
static enum release released(int clean)
{
	char dir[PATH_MAX];
	int lock;

	end_script();
	lock = lock_containers();       /* Stopped as stop --all would. */
	stop_all();
	if (lock >= 0)
		close(lock);
	hold_chip();
	if (card.mounted) {
		char *lazy[] = { "umount", "-l", dir, NULL };

		mount_point(dir);
		if (clean && !unmounted(dir))
			return in_use(dir);
		if (!clean)
			run(lazy, -1, NULL, 0);
		rmdir(dir);
		card.mounted = 0;
	}
	fprintf(stderr, clean ? "sd: the card can be removed\n" : "sd: card removed\n");
	return RELEASED;
}

/* A uevent's fields: whether it is about the card (the disk or one of its
 * partitions), what happened and to which. */
static int card_event(const char *msg, size_t len, char *action, char *name, int *disk)
{
	const char *p = msg, *end = msg + len;
	int block = 0;

	*action = *name = 0;
	*disk = 0;
	for (; p < end; p += strlen(p) + 1) {
		if (!strncmp(p, "ACTION=", 7))
			snprintf(action, 16, "%s", p + 7);
		else if (!strcmp(p, "SUBSYSTEM=block"))
			block = 1;
		else if (!strncmp(p, "DEVNAME=", 8))
			snprintf(name, NAME_MAX + 1, "%s", strrchr(p, '/') ? strrchr(p, '/') + 1 : p + 8);
		else if (!strcmp(p, "DEVTYPE=disk"))
			*disk = 1;
	}
	return block && !strncmp(name, CARD, sizeof(CARD) - 1);
}

/* A kernel event, `msg` of `len` bytes, taken: a card's partition or disk
 * added starts its settling, its disk removed releases it. */
static void event(const char *msg, size_t len)
{
	char action[16], name[NAME_MAX + 1];
	int disk;

	if (!card_event(msg, len, action, name, &disk))
		return;
	if (!strcmp(action, "add") && !card.mounted && (!disk || !card.present)) {
		card.present = 1;
		card.settle = !card.ejected;
		card.settle_at = now_ms() + SETTLE_MS;
	} else if (!strcmp(action, "remove") && disk) {
		card.settle = 0;
		if (card.present && !card.ejected && (card.mounted || card.script))
			released(0);
		card.present = card.ejected = 0;
	}
}

/* A socket of the kernel's events (netlink's uevents): its descriptor,
 * or -1. */
static int open_events(void)
{
	struct sockaddr_nl addr = { .nl_family = AF_NETLINK, .nl_groups = 1 };
	int fd;

	fd = socket(AF_NETLINK, SOCK_DGRAM | SOCK_CLOEXEC, NETLINK_KOBJECT_UEVENT);
	if (fd >= 0 && bind(fd, (struct sockaddr *)&addr, sizeof(addr))) {
		close(fd);
		return -1;
	}
	return fd;
}

/* The events at fd, a datagram each, its fields NUL-separated; a NUL
 * after the last, so that no field is read past the datagram. */
static void read_events(int fd)
{
	char buf[EVENT_SIZE];
	ssize_t n;

	while ((n = recv(fd, buf, sizeof(buf) - 1, MSG_DONTWAIT)) > 0) {
		buf[n] = '\0';
		event(buf, n);
	}
}

/* eject's answer: the outcome of its release as the value of SIGUSR1. */
static void answer(pid_t ejector, enum release outcome)
{
	union sigval value = { .sival_int = outcome };

	if (ejector > 0)
		sigqueue(ejector, SIGUSR1, value);
}

int watch(void)
{
	char pidfile[PATH_MAX], card_dir[PATH_MAX];
	sigset_t mask;
	struct pollfd fds[2];
	FILE *f;
	int sfd;

	char *modprobe[] = { "modprobe", "-a", "sdhci-of-arasan", "mmc_block", NULL };
	if (run(modprobe, -1, NULL, 0))
		fprintf(stderr, "sd: no drivers for the card's slot\n");

	sigemptyset(&mask);
	sigaddset(&mask, SIGCHLD);
	sigaddset(&mask, SIGUSR1);
	sigaddset(&mask, AUTOEXEC_SIGNAL);
	sigaddset(&mask, SIGTERM);
	sigaddset(&mask, SIGINT);
	sigprocmask(SIG_BLOCK, &mask, NULL);
	sfd = signalfd(-1, &mask, SFD_CLOEXEC | SFD_NONBLOCK);
	fds[0].fd = open_events();
	fds[1].fd = sfd;
	if (fds[0].fd < 0 || sfd < 0)
		fail("no kernel events (%s)", strerror(errno));
	fds[0].events = fds[1].events = POLLIN;

	join(pidfile, run_dir, "zesdr-launch.pid");
	if ((f = fopen(pidfile, "w"))) {
		fprintf(f, "%d\n", (int)getpid());
		fclose(f);
	}
	join(card_dir, sys_block, CARD);
	if (!access(card_dir, F_OK)) {          /* In already. */
		card.present = card.settle = 1;
		card.settle_at = now_ms();
	}

	for (;;) {
		long long wait = card.settle ? card.settle_at - now_ms() : -1;

		if (card.settle && wait <= 0) {
			card.settle = 0;
			inserted();
			continue;
		}
		if (poll(fds, 2, (int)wait) < 0 && errno != EINTR)
			fail("poll: %s", strerror(errno));
		if (fds[0].revents & POLLIN)
			read_events(fds[0].fd);
		if (fds[1].revents & POLLIN) {
			struct signalfd_siginfo si;

			while (read(sfd, &si, sizeof(si)) == sizeof(si)) {
				if (si.ssi_signo == SIGCHLD)
					reap(0);
				else if (si.ssi_signo == SIGUSR1) {
					enum release outcome = RELEASED;

					if (card.mounted && (outcome = released(1)) == RELEASED)
						card.ejected = 1;
					answer(si.ssi_pid, outcome);
				} else if (si.ssi_signo == (uint32_t)AUTOEXEC_SIGNAL)
					requested((pid_t)si.ssi_pid, si.ssi_code, si.ssi_int);
				else if (si.ssi_signo == SIGTERM || si.ssi_signo == SIGINT) {
					unlink(pidfile);
					return 0;
				}
			}
		}
	}
}

/* The watcher, by its pid file, sent `sig`, queued with `value`: its
 * pid, or the run ended. */
static pid_t signal_watcher(int sig, int value)
{
	char pidfile[PATH_MAX];
	FILE *f;
	int pid = 0;

	join(pidfile, run_dir, "zesdr-launch.pid");
	if (!(f = fopen(pidfile, "r")) || fscanf(f, "%d", &pid) != 1 || pid <= 0 ||
	    sigqueue(pid, sig, (union sigval){ .sival_int = value })) {
		if (f)
			fclose(f);
		fail("no card watcher runs (zesdr-launch watch)");
	}
	fclose(f);
	return pid;
}

/* The watcher asked to release the card, and its answer awaited: 0 when
 * the card can be removed, 1 when it is in use and stays mounted. */
int eject(void)
{
	struct timespec wait = { EJECT_WAIT_S, 0 };
	char dir[PATH_MAX];
	siginfo_t info;
	sigset_t reply;
	struct stat st;
	pid_t pid;
	int got;

	mount_point(dir);
	if (stat(dir, &st)) {
		fprintf(stderr, "zesdr-launch: no card is mounted\n");
		return 0;
	}

	/* The answer held for sigtimedwait from before the request. */
	sigemptyset(&reply);
	sigaddset(&reply, SIGUSR1);
	sigprocmask(SIG_BLOCK, &reply, NULL);
	pid = signal_watcher(SIGUSR1, 0);

	/* The watcher's answer, from the watcher alone. */
	do
		got = sigtimedwait(&reply, &info, &wait);
	while ((got < 0 && errno == EINTR) || (got > 0 && info.si_pid != pid));
	if (got < 0)
		fail("the card watcher did not answer within %d s", EJECT_WAIT_S);
	if (info.si_value.sival_int == RELEASED) {
		fprintf(stderr, "zesdr-launch: the card can be removed\n");
		return 0;
	}
	fprintf(stderr, "zesdr-launch: the card is in use and stays mounted, %s: leave %s and end "
		"what uses it, then eject again\n", info.si_value.sival_int == IN_USE_READ_ONLY ?
		"read-only" : "and it does not remount read-only", dir);
	return 1;
}

/* The watcher asked to run the card's AUTOEXEC.BAT, or with `stop` to end
 * its session, and its answer said: 0 when a script runs, or after a stop,
 * 1 otherwise. */
int request_autoexec(int stop)
{
	struct timespec wait = { ANSWER_WAIT_S, 0 };
	sigset_t mask;
	siginfo_t si;
	pid_t pid;
	int got;

	/* The answer, the request's signal, blocked before the request so that
	 * it waits for sigtimedwait; only the watcher's queued one counts. */
	sigemptyset(&mask);
	sigaddset(&mask, AUTOEXEC_SIGNAL);
	sigprocmask(SIG_BLOCK, &mask, NULL);
	pid = signal_watcher(AUTOEXEC_SIGNAL, stop ? REQUEST_STOP : REQUEST_RUN);
	do
		got = sigtimedwait(&mask, &si, &wait);
	while ((got < 0 && errno == EINTR) || (got > 0 && (si.si_pid != pid || si.si_code != SI_QUEUE)));
	if (got < 0)
		fail("no answer from the card watcher within %d s", ANSWER_WAIT_S);

	/* The answer said. */
	switch (si.si_value.sival_int) {
	case AUTOEXEC_RUN:
		fprintf(stderr, "zesdr-launch: the card's AUTOEXEC.BAT runs\n");
		return 0;
	case AUTOEXEC_RUNNING:
		fprintf(stderr, "zesdr-launch: the card's AUTOEXEC.BAT runs already\n");
		return 0;
	case AUTOEXEC_STOPPED:
		fprintf(stderr, "zesdr-launch: the card's AUTOEXEC.BAT stopped\n");
		return 0;
	case AUTOEXEC_NONE_RUNNING:
		fprintf(stderr, "zesdr-launch: no AUTOEXEC.BAT of the card runs\n");
		return 0;
	case AUTOEXEC_NOT_RUN:
		fail("the card's AUTOEXEC.BAT was not run: the console says why");
	default:
		fail("no card is mounted");
	}
}
