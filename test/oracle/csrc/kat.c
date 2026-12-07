/*
 * kat.c prints known answer vectors from the cipher code of vlmcsd, which is
 * crypto.c at the reference commit. The Go ciphers must give the same
 * answers. See D13 and D21.
 *
 * Each line is a kind, then fields in hex:
 *
 *   block <key> <v6> <plain> <cipher>
 *   cmac <message> <mac>
 *   cbc <key> <v6> <iv> <plain> <cipher>
 */
#include <stdio.h>
#include <string.h>
#include "crypto.h"

extern const BYTE AesKeyV4[];

static void hex(const BYTE *p, size_t n)
{
	size_t i;
	putchar(' ');
	if (!n) putchar('-');
	for (i = 0; i < n; i++) printf("%02x", p[i]);
}

static void fill(BYTE *p, size_t n, int mul, int add)
{
	size_t i;
	for (i = 0; i < n; i++) p[i] = (BYTE)((int)i * mul + add);
}

int main(void)
{
	BYTE keys[6][20];
	int sizes[6] = { 20, 16, 16, 16, 20, 16 };
	int v6[6] = { 0, 0, 1, 0, 0, 1 };
	BYTE plain[3][16];
	int k, p;
	size_t n;
	size_t lens[] = { 0, 1, 15, 16, 17, 31, 32, 100, 236 };

	memcpy(keys[0], AesKeyV4, 20);
	memcpy(keys[1], AesKeyV5, 16);
	memcpy(keys[2], AesKeyV6, 16);
	fill(keys[3], 16, 17, 1);
	fill(keys[4], 20, -13, 255);
	fill(keys[5], 16, 31, 5);
	memset(plain[0], 0, 16);
	fill(plain[1], 16, 1, 0);
	fill(plain[2], 16, 29, 7);

	for (k = 0; k < 6; k++)
	{
		AesCtx ctx;
		AesInitKey(&ctx, keys[k], (int_fast8_t)v6[k], sizes[k]);
		for (p = 0; p < 3; p++)
		{
			BYTE block[16];
			memcpy(block, plain[p], 16);
			AesEncryptBlock(&ctx, block);
			printf("block");
			hex(keys[k], (size_t)sizes[k]);
			printf(" %d", v6[k]);
			hex(plain[p], 16);
			hex(block, 16);
			putchar('\n');
		}
	}

	for (n = 0; n < sizeof(lens) / sizeof(lens[0]); n++)
	{
		BYTE msg[256 + 16];
		BYTE mac[16];
		fill(msg, lens[n], 7, 3);
		BYTE copy[256 + 16];
		memcpy(copy, msg, lens[n]);
		AesCmacV4(copy, lens[n], mac);
		printf("cmac");
		hex(msg, lens[n]);
		hex(mac, 16);
		putchar('\n');
	}

	for (k = 1; k <= 2; k++)
	{
		AesCtx ctx;
		AesInitKey(&ctx, keys[k], (int_fast8_t)v6[k], 16);
		for (n = 0; n < sizeof(lens) / sizeof(lens[0]); n++)
		{
			int z;
			for (z = 0; z < 2; z++)
			{
				BYTE iv[16], ivcopy[16], data[256 + 16];
				size_t len = lens[n];
				if (z) fill(iv, 16, 11, 9); else memset(iv, 0, 16);
				memcpy(ivcopy, iv, 16);
				fill(data, len, 5, 1);
				printf("cbc");
				hex(keys[k], 16);
				printf(" %d", v6[k]);
				hex(iv, 16);
				hex(data, len);
				AesEncryptCbc(&ctx, ivcopy, data, &len);
				hex(data, len);
				putchar('\n');
			}
		}
	}
	return 0;
}
