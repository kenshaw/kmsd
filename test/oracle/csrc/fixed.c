/*
 * fixed.c replaces the clock and the random numbers of vlmcsd and vlmcs, so
 * that they write the same bytes on every run. The oracle loads it with
 * LD_PRELOAD. See D21.
 *
 * KMSD_ORACLE_TIME holds the time in seconds since 1970. KMSD_ORACLE_RAND
 * holds the value that every call of rand returns. Because each call returns
 * the same value, the order in which C evaluates the calls inside the rand32
 * macro of types.h does not change the result.
 */
#define _GNU_SOURCE
#include <stdlib.h>
#include <sys/time.h>
#include <time.h>

static long fixed(const char *name, long def)
{
	const char *s = getenv(name);
	return s ? strtol(s, NULL, 0) : def;
}

time_t time(time_t *t)
{
	time_t v = (time_t)fixed("KMSD_ORACLE_TIME", 1767225600L);
	if (t) *t = v;
	return v;
}

int gettimeofday(struct timeval *tv, void *tz)
{
	(void)tz;
	tv->tv_sec = (time_t)fixed("KMSD_ORACLE_TIME", 1767225600L);
	tv->tv_usec = 0;
	return 0;
}

int rand(void)
{
	return (int)fixed("KMSD_ORACLE_RAND", 0);
}

void srand(unsigned int seed)
{
	(void)seed;
}
