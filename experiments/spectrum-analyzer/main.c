#include "tables.h"
#include <stdint.h>
#define R(x) (*(volatile uint32_t *)(uintptr_t)(x))
#define B(x) (*(volatile uint16_t *)(uintptr_t)(x))
#define RCC 0x40021000u
#define A 0x40010800u
#define P 0x40010c00u
#define C 0x40011000u
#define D 0x40011400u
#define E 0x40011800u
#define DMA 0x40020000u
#define CH (DMA + 0x80)
#define T4 0x40000800u
#define T9 0x40014c00u
#define T14 0x40002000u
#define ADC 0x40012400u
#define CMD B(0x6001fffeu)
#define DATA B(0x60020000u)
#define STOCK 0x08007185u
#define APRE 0x0809e183u
#define N 4096
#define W 320
#define H 240
extern uint32_t __begin[], __end[];
static inline void feed(void) { R(0x40003000) = 0xaaaa; }
static void pin(unsigned port, unsigned n, unsigned v) {
    unsigned addr = port + 4 * (n / 8), s = (n % 8) * 4;
    R(addr) = (R(addr) & ~(15u << s)) | (v << s);
}
static void set(unsigned port, unsigned n, int on) { R(port + 16) = 1u << (on ? n : n + 16); }
static void input(unsigned port, unsigned n) {
    set(port, n, 1);
    pin(port, n, 8);
}
static int pressed(unsigned port, unsigned n) { return !(R(port + 8) & (1u << n)); }
enum {
    UP = 1,
    DOWN = 2,
    LEFT = 4,
    RIGHT = 8,
    OK = 16,
    MODE = 32,
    RUN = 64,
    AUTO = 128,
    POWER = 256
};
__attribute__((noinline)) unsigned keys(void) {
    unsigned c = ~R(C + 8), b = ~R(P + 8), d = ~R(D + 8);
    return ((c >> 7) & 3) | ((b >> 11) & 4) | ((b >> 12) & 8) | ((b >> 10) & 16) | ((c >> 1) & 32) |
           ((c >> 3) & 64) | ((d >> 6) & 128) | ((d << 6) & 256);
}
static unsigned mhz;
static void waitms(unsigned ms) {
    while (ms--) {
        feed();
        unsigned n = mhz * 335;
        __asm__ volatile("1: subs %0,#1\n bne 1b" : "+r"(n)::"cc");
    }
}
static void shut(void) {
    set(A, 2, 0);
    pin(A, 2, 3);
    set(D, 3, 0);
    while (pressed(D, 2))
        feed();
    waitms(65);
    R(0xe000ed0c) = 0x05fa0004;
    for (;;) {
    }
}
static int ready(unsigned a, unsigned mask, unsigned value) {
    for (unsigned n = 0; n < 2000000; n++) {
        if ((R(a) & mask) == value)
            return 1;
        if (!(n & 4095))
            feed();
    }
    return 0;
}
static void lcd(void) {
    R(RCC + 0x14) |= 1u << 8;
    R(0x40010030) |= 1u << 27;
    for (int i = 0; i < 16; i++) {
        if (0xcfb3 & (1 << i))
            pin(D, i, 11);
        if (i >= 7)
            pin(E, i, 11);
    }
    pin(D, 6, 3);
    R(0xa0000000) = 0x5010;
    R(0xa0000004) = 0x02020424;
    R(0xa0000104) = 0x707;
    R(0xa0000220) = (R(0xa0000220) & 0xffff0000u) | 8;
    R(0xa0000000) |= 1;
    set(D, 6, 1);
    waitms(16);
    set(D, 6, 0);
    waitms(30);
    set(D, 6, 1);
    waitms(30);
    CMD = 0x11;
    waitms(220);
    static const uint8_t seq[] = {
        0x36, 1,    0,  0x3a, 1,    5,  0xb2, 5,    12,   12,   0,    51,  51,   0xb7, 1,
        53,   0xbb, 1,  40,   0xc0, 1,  44,   0xc2, 1,    1,    0xc3, 1,   11,   0xc4, 1,
        32,   0xc6, 1,  15,   0xd0, 2,  164,  161,  0xe0, 14,   208,  1,   8,    15,   17,
        42,   54,   85, 68,   58,   11, 6,    17,   32,   0xe1, 14,   208, 2,    7,    10,
        11,   24,   52, 67,   74,   43, 27,   28,   34,   31,   0x29, 0,   0x36, 1,    0x60};
    for (unsigned i = 0; i < sizeof(seq);) {
        CMD = seq[i++];
        int k = seq[i++];
        while (k--)
            DATA = seq[i++];
    }
}
static uint8_t fb[H][W];
enum { BG, WHITE, MUTED, TEAL, NAVY, GRID, AMBER, RED, BLUE, DEEP };
static const uint16_t pal[] = {0x0863, 0xf7df, 0x9719, 0x2f58, 0x1126,
                               0x21ea, 0xfdaa, 0xfb2b, 0x4d9f, 0x0209};
__attribute__((noinline)) void show(void) {
    CMD = 42;
    DATA = 0;
    DATA = 0;
    DATA = 1;
    DATA = 63;
    CMD = 43;
    DATA = 0;
    DATA = 0;
    DATA = 0;
    DATA = 239;
    CMD = 44;
    for (int y = 0; y < H; y++) {
        feed();
        for (int x = 0; x < W; x++)
            DATA = pal[fb[y][x]];
    }
}
static void rect(int x, int y, int w, int h, int color) {
    for (int i = y; i < y + h; i++)
        for (int j = x; j < x + w; j++)
            if ((unsigned)i < H && (unsigned)j < W)
                fb[i][j] = color;
}
static void clear(void) {
    for (int y = 0; y < H; y++) {
        feed();
        for (int x = 0; x < W; x++)
            fb[y][x] = BG;
    }
}
static const uint8_t glyph[][5] = {
    {0, 0, 0, 0, 0},       {62, 81, 73, 69, 62},   {0, 66, 127, 64, 0},   {66, 97, 81, 73, 70},
    {33, 65, 69, 75, 49},  {24, 20, 18, 127, 16},  {39, 69, 69, 69, 57},  {60, 74, 73, 73, 48},
    {1, 113, 9, 5, 3},     {54, 73, 73, 73, 54},   {6, 73, 73, 41, 30},   {126, 9, 9, 9, 126},
    {127, 73, 73, 73, 54}, {62, 65, 65, 65, 34},   {127, 65, 65, 34, 28}, {127, 73, 73, 73, 65},
    {127, 9, 9, 9, 1},     {62, 65, 73, 73, 122},  {127, 8, 8, 8, 127},   {0, 65, 127, 65, 0},
    {32, 64, 65, 63, 1},   {127, 8, 20, 34, 65},   {127, 64, 64, 64, 64}, {127, 2, 12, 2, 127},
    {127, 4, 8, 16, 127},  {62, 65, 65, 65, 62},   {127, 9, 9, 9, 6},     {62, 65, 81, 33, 94},
    {127, 9, 25, 41, 70},  {70, 73, 73, 73, 49},   {1, 1, 127, 1, 1},     {63, 64, 64, 64, 63},
    {31, 32, 64, 32, 31},  {127, 32, 24, 32, 127}, {99, 20, 8, 20, 99},   {7, 8, 112, 8, 7},
    {97, 81, 73, 69, 67},  {8, 8, 8, 8, 8},        {0, 96, 96, 0, 0},     {32, 16, 8, 4, 2},
    {8, 8, 62, 8, 8},      {0, 65, 34, 20, 8},     {8, 20, 34, 65, 0},    {0, 0, 54, 0, 0}};
static int text(int x, int y, const char *s, int k, int col) {
    while (*s) {
        int c = *s++, i = (c >= '0' && c <= '9')   ? c - '0' + 1
                          : (c >= 'A' && c <= 'Z') ? c - 'A' + 11
                          : c == '-'               ? 37
                          : c == '.'               ? 38
                          : c == '/'               ? 39
                          : c == '+'               ? 40
                          : c == '>'               ? 41
                          : c == '<'               ? 42
                          : c == ':'               ? 43
                                                   : 0;
        for (int j = 0; j < 5; j++)
            for (int l = 0; l < 7; l++)
                if (glyph[i][j] & (1 << l))
                    rect(x + j * k, y + l * k, k, k, col);
        x += 6 * k;
    }
    return x;
}
static int num(int x, int y, int v, int k, int col) {
    char buf[14], *p = buf + 13;
    *p = 0;
    unsigned u = v < 0 ? -v : v;
    do {
        *--p = '0' + u % 10;
        u /= 10;
    } while (u);
    if (v < 0)
        *--p = '-';
    return text(x, y, p, k, col);
}
static void bootScreen(int focus) {
    clear();
    text(14, 15, "DSO-510", 2, WHITE);
    text(228, 19, "SELECT APP", 1, TEAL);
    rect(14, 39, 292, 1, GRID);
    static const char *const names[] = {"OSCILLOSCOPE", "APRE-510", "SPECTRUM"};
    static const char *const sub[] = {"FNIRSI 1.0.3  /  GENERATOR", "V0.49  /  SERIAL + LOGGER",
                                      "FFT 4096  /  PEAK + HOLD"};
    for (int i = 0; i < 3; i++) {
        int y = 50 + 52 * i, sel = focus == i;
        rect(14, y, 292, 45, sel ? TEAL : NAVY);
        text(27, y + 10, names[i], 2, sel ? BG : WHITE);
        text(27, y + 30, sub[i], 1, sel ? DEEP : MUTED);
        if (sel)
            text(280, y + 15, ">", 2, BG);
    }
    text(15, 217, "UP/DOWN  SELECT", 1, MUTED);
    text(224, 217, "OK  START", 1, TEAL);
    show();
}
// DMA samples are read from the parallel converter. Skip the first 64 clocks.
static unsigned latched;
static volatile uint8_t raw[N + 64] __attribute__((aligned(4)));
static int32_t re[N], im[N];
static uint32_t levels[N / 2 + 1];
static int span, win, range, dc, trace, pauseRun, valid, clip, peak, peakHz, peakDb, viewMax,
    marker, cal;
static const unsigned fs[] = {48000,   100000,  200000,   500000,  1000000,
                              2000000, 4000000, 10000000, 24000000};
static const char *const spans[] = {"24 KHZ", "50 KHZ", "100 KHZ", "250 KHZ", "500 KHZ",
                                    "1 MHZ",  "2 MHZ",  "5 MHZ",   "10 MHZ"};
static const char *const volts[] = {"10 MV",  "20 MV", "50 MV", "100 MV", "200 MV",
                                    "500 MV", "1 V",   "2 V",   "5 V",    "10 V"};
static const char *const windows[] = {"HANN", "RECT", "BLACKMAN"};
static const char *const traces[] = {"LIVE", "AVG 4", "MAX HOLD"};
static int db10(uint32_t p) {
    if (!p)
        return -1200;
    int n = 31 - __builtin_clz(p);
    unsigned u = n >= 8 ? p >> (n - 8) : p << (8 - n);
    return (n * 30103 + 500) / 1000 + logtab[u - 256];
}
static int freq(int i) { return (int)(((fs[span] / 16u) * i + 128) / 256); }
static int db(int i) {
    int ref = win == 0 ? 2048 : win == 1 ? 4096 : 1720;
    return levels[i] ? db10(levels[i]) - db10(ref * ref) : -1200;
}
static inline int mul(int a, int b) { return (a * b + 16384) >> 15; }
__attribute__((noinline)) void analyze(void) {
    // Q6 centered ADC values, Q15 twiddles. Each butterfly divides by 2.
    // The positive half is stored as power, prior to logarithmic conversion.
    int total = 0;
    clip = 0;
    for (int i = 0; i < N; i++) {
        int v = raw[64 + i];
        total += v;
        if (v < 2 || v > 253)
            clip = 1;
    }
    int avg = (total + 32) >> 6;
    for (unsigned i = 0, j = 0; i < N; i++) {
        int x = raw[64 + i] * 64 - avg;
        if (win == 0)
            x = mul(x, (32767 - sine[(i + 1024) & 4095]) / 2);
        if (win == 2)
            x = mul(x, black[i]);
        re[j] = x;
        im[j] = 0;
        unsigned k = N / 2;
        while (k && (j & k)) {
            j ^= k;
            k >>= 1;
        }
        j ^= k;
    }
    for (int size = 2; size <= N; size *= 2) {
        feed();
        int step = N / size;
        for (int j = 0; j < size / 2; j++) {
            int c = sine[(j * step + 1024) & 4095], s = sine[j * step];
            for (int a = j; a < N; a += size) {
                int b = a + size / 2;
                int x = mul(re[b], c) + mul(im[b], s), y = mul(im[b], c) - mul(re[b], s);
                int u = re[a], v = im[a];
                re[a] = (u + x + 1) >> 1;
                im[a] = (v + y + 1) >> 1;
                re[b] = (u - x + 1) >> 1;
                im[b] = (v - y + 1) >> 1;
            }
        }
    }
    viewMax = span == 8 ? 1706 : N / 2;
    peak = 1;
    for (int i = 1; i <= viewMax; i++) {
        uint32_t p = re[i] * re[i] + im[i] * im[i];
        if (valid && trace == 1)
            p = (3 * levels[i] + p + 2) / 4;
        if (valid && trace == 2 && p < levels[i])
            p = levels[i];
        levels[i] = p;
        if (p > levels[peak])
            peak = i;
    }
    valid = 1;
    peakDb = db(peak);
    peakHz = freq(peak);
    if (peak > 1 && peak < viewMax && levels[peak - 1] && levels[peak + 1] && win != 1) {
        int a = db(peak - 1), b = db(peak + 1), den = 2 * (2 * peakDb - a - b);
        if (den > 0)
            peakHz += ((b - a) * 1024 / den) * (int)(fs[span] / 16) / (1024 * 256);
    }
}
// HSE 8 MHz / 2 x 60. Use auto step for the 240 MHz transition.
static int waitClock(void) {
    R(RCC) |= 1u << 16;
    if (!ready(RCC, 1u << 17, 1u << 17))
        return 0;
    R(RCC) &= ~(1u << 24);
    if (!ready(RCC, 1u << 25, 0))
        return 0;
    R(RCC + 0x54) &= ~0x3000u;
    R(RCC + 4) = 0xe02f2400u;
    R(RCC) |= 1u << 24;
    if (!ready(RCC, 1u << 25, 1u << 25))
        return 0;
    R(RCC + 0x54) |= 0x30;
    R(RCC + 4) |= 2;
    if (!ready(RCC + 4, 12, 8))
        return 0;
    R(RCC + 0x54) &= ~0x30u;
    mhz = 240;
    return 1;
}
// Read the device calibration only if the expected offset pair looks plausible.
static void setGain(void) {
    static const uint8_t taps[] = {0, 1, 3, 4, 5, 0, 1, 2, 4, 5};
    unsigned t = taps[range];
    set(C, 4, range < 5);
    set(C, 5, dc);
    set(E, 6, t & 1);
    set(E, 5, t & 2);
    set(E, 4, t & 4);
    unsigned lo = B(0x08006020 + 2 * range), hi = B(0x0800605c + 2 * range);
    unsigned flag = *(volatile uint8_t *)0x08006000;
    unsigned offset = (flag == 85 || flag == 170) && lo >= 0x300 && hi <= 0xd00 && lo + 256 <= hi
                          ? ((lo + hi + 1) / 2 - 16)
                          : 0x7ec;
    R(T14 + 0x34) = offset;
    waitms(45);
}
static void calOut(void) {
    R(T9 + 0x20) = cal ? 0x13 : 3;
    pin(A, 3, cal ? 11 : 4);
}
static void front(void) {
    R(RCC + 0x14) |= 1;
    R(RCC + 0x18) |= (1 << 19) | (1 << 9);
    R(RCC + 0x1c) |= 0x104;
    pin(C, 4, 3);
    pin(C, 5, 3);
    for (int i = 4; i <= 6; i++)
        pin(E, i, 3);
    pin(A, 7, 11);
    R(T14) = 0;
    R(T14 + 0x28) = 0;
    R(T14 + 0x2c) = 4094;
    R(T14 + 0x18) = 0x70;
    R(T14 + 0x20) = 3;
    R(T14 + 0x34) = 0x7ec;
    R(T14 + 0x44) |= 0x8000;
    R(T14 + 20) = 1;
    R(T14) = 1;
    R(T9) = 0;
    R(T9 + 0x28) = 2399;
    R(T9 + 0x2c) = 99;
    R(T9 + 0x18) = 0x6070;
    R(T9 + 0x34) = 68;
    R(T9 + 0x38) = 50;
    R(T9 + 0x44) |= 0x8000;
    R(T9 + 20) = 1;
    pin(A, 2, 11);
    calOut();
    R(T9) = 1;
    R(P) = 0x44444444;
    pin(P, 8, 11);
    R(T4) = 0;
    R(T4 + 4) = 32;
    R(T4 + 0x1c) = 0x68;
    R(T4 + 0x20) = 0x300;
    R(T4 + 0x28) = 0;
    R(DMA + 0xa4) = (R(DMA + 0xa4) & 0xff00ffffu) | 0x014f0000u;
    R(CH) = 0;
    R(CH + 8) = P + 8;
    R(CH + 12) = (uintptr_t)raw;
    setGain();
}
__attribute__((noinline)) int capture(void) {
    unsigned div = 240000000u / fs[span];
    R(T4) = 0;
    R(T4 + 12) = 0;
    R(CH) = 0;
    R(T4 + 0x2c) = div - 1;
    R(T4 + 0x3c) = div / 2;
    R(T4 + 20) = 1;
    R(T4 + 16) = 0;
    R(DMA + 4) = 15u << 24;
    R(CH + 4) = N + 64;
    R(CH) = 0x3081;
    R(T4 + 12) = 0x100;
    R(T4) = 0x81;
    int good = 0;
    for (unsigned n = 0; n < 6000000; n++) {
        unsigned f = R(DMA);
        if (f & (8u << 24))
            break;
        if (f & (2u << 24)) {
            good = R(CH + 4) == 0;
            break;
        }
        if (!(n & 4095)) {
            feed();
            latched |= keys() & ~POWER;
        }
    }
    R(T4) = 0;
    R(CH) = 0;
    __asm__ volatile("dmb" ::: "memory");
    return good;
}
static int batValid;
static void batteryInit(void) {
    pin(C, 3, 0);
    R(RCC + 4) = (R(RCC + 4) & ~0x1000c000u) | 0xc000;
    R(ADC + 4) = 0;
    R(ADC + 8) = 1;
    waitms(1);
    R(ADC + 8) |= 8;
    if (!ready(ADC + 8, 8, 0))
        return;
    R(ADC + 8) |= 4;
    if (!ready(ADC + 8, 4, 0))
        return;
    R(ADC + 12) = (7 << 9) | (7 << 21);
    R(ADC + 44) = 0;
    R(ADC + 8) |= 0x9e0000;
    waitms(1);
    batValid = 1;
}
static unsigned readADC(int ch) {
    R(ADC + 52) = ch;
    unsigned s = 0;
    for (int i = 0; i < 8; i++) {
        R(ADC + 8) |= 1 << 22;
        if (!ready(ADC, 2, 2)) {
            batValid = 0;
            return 0;
        }
        s += R(ADC + 76) & 4095;
    }
    return s / 8;
}
static int battery(void) {
    if (!batValid)
        return 0;
    unsigned x = readADC(13), v = readADC(17);
    return v >= 100 ? (int)(x * 2400 / v) : 0;
}
static int bat;
static void display(void) {
    clear();
    text(8, 7, "FFT", 2, TEAL);
    text(58, 10, windows[win], 1, MUTED);
    text(119, 10, traces[trace], 1, WHITE);
    if (clip)
        text(184, 10, "CLIP", 1, RED);
    if (pauseRun)
        text(222, 10, "STOP", 1, AMBER);
    if (bat > 2700 && bat < 5000) {
        int x = num(266, 10, bat, 1, bat < 3350 ? RED : MUTED);
        text(x, 10, "MV", 1, MUTED);
    }
    rect(8, 26, 304, 1, GRID);
    int idx = marker ? marker : peak;
    int x = text(8, 34, marker ? "M" : "PK", 2, marker ? AMBER : TEAL);
    if (valid && (marker || peakDb >= -650)) {
        x = num(x + 7, 34, marker ? freq(idx) : peakHz, 2, WHITE);
        text(x + 3, 34, "HZ", 2, MUTED);
        int d = db(idx);
        x = num(188, 34, (d + (d >= 0 ? 5 : -5)) / 10, 2, WHITE);
        text(x + 4, 34, "DBFS", 2, MUTED);
    } else
        text(x + 8, 34, "---", 2, MUTED);
    for (int i = 0; i <= 4; i++) {
        int y = 59 + i * 32;
        rect(33, y, 279, 1, GRID);
        num(i ? 6 : 18, y - 3, -20 * i, 1, MUTED);
    }
    for (int i = 0; i <= 8; i++)
        rect(33 + i * 278 / 8, 59, 1, 129, GRID);
    if (valid) {
        int ylast = 187;
        for (int j = 0; j < 279; j++) {
            int m = 1 + j * viewMax / 279, end = (j + 1) * viewMax / 279;
            for (int k = m + 1; k <= end; k++)
                if (levels[k] > levels[m])
                    m = k;
            int level = db(m);
            int y = level > 0 ? 59 : level < -800 ? 187 : 59 - level * 128 / 800;
            if (y < 187)
                rect(33 + j, y + 1, 1, 187 - y, DEEP);
            if (!j)
                ylast = y;
            rect(33 + j, y < ylast ? y : ylast, 1, (y < ylast ? ylast - y : y - ylast) + 1, TEAL);
            ylast = y;
        }
        if (marker || peakDb >= -650) {
            int px = 33 + (idx * 279 - 1) / viewMax;
            rect(px, 58, 1, 131, AMBER);
            rect(px - 2, 57, 5, 3, AMBER);
        }
    }
    text(33, 195, "0 HZ", 1, MUTED);
    text(258, 195, spans[span], 1, WHITE);
    x = text(106, 195, "BIN ", 1, MUTED);
    x = num(x, 195, (fs[span] + 2048) / 4096, 1, MUTED);
    text(x, 195, " HZ", 1, MUTED);
    rect(0, 211, 320, 29, NAVY);
    x = text(8, 221, dc ? "DC" : "AC", 1, TEAL);
    x = text(x + 9, 221, volts[range], 1, WHITE);
    text(x, 221, "/DIV", 1, MUTED);
    text(128, 221, marker ? "WHEEL MARK" : "WHEEL SPAN", 1, WHITE);
    text(224, 221, "MODE OPTIONS", 1, TEAL);
    show();
}
static void options(int row) {
    clear();
    text(12, 10, "FFT OPTIONS", 2, WHITE);
    text(243, 14, "4096 PTS", 1, TEAL);
    const char *labels[] = {"SPAN",  "INPUT / DIV", "COUPLING", "WINDOW",
                            "TRACE", "1 KHZ OUT",   "BACK"};
    const char *values[] = {spans[span],  volts[range],  dc ? "DC" : "AC",
                            windows[win], traces[trace], cal ? "ON" : "OFF",
                            ">"};
    for (int i = 0; i < 7; i++) {
        int y = 35 + 25 * i;
        rect(9, y, 302, 23, row == i ? TEAL : NAVY);
        text(15, y + 5, labels[i], 2, i == row ? BG : WHITE);
        text(194, y + 5, values[i], 2, i == row ? BG : TEAL);
    }
    text(12, 222, "UP/DOWN SELECT   WHEEL CHANGE   MODE BACK", 1, MUTED);
    show();
}
static unsigned cycles(void) { return R(0xe0001004); }
static unsigned elapsed(unsigned base) { return (cycles() - base) / (mhz * 1000u); }
static void startTimer(void) {
    R(0xe000edfc) |= 1u << 24;
    R(0xe0001000) |= 1;
}
static int rotate(int n, int amount, int count) { return (n + count + amount) % count; }
// Standalone polling application. No reliance on APRE or factory interrupt handlers.
static void spectrum(void) {
    clear();
    text(18, 92, "SPECTRUM", 3, TEAL);
    text(20, 133, "4096 POINT FFT", 1, WHITE);
    show();
    while (keys() & POWER) {
        feed();
    }
    waitms(500);
    if (!waitClock()) {
        clear();
        text(20, 107, "CLOCK ERROR", 2, RED);
        show();
        waitms(2200);
        shut();
    }
    startTimer();
    span = 0;
    range = 6;
    dc = 1;
    cal = 1;
    front();
    batteryInit();
    bat = battery();
    int row = -1, dirty = 1, err = 0, repeat = 0;
    unsigned last = keys(), pwr = cycles(), battick = cycles(), keytime = cycles(), low = 0,
             seconds = 0;
    for (;;) {
        feed();
        unsigned now = keys() | latched, hit = now & ~last;
        latched = 0;
        if (!(now & POWER))
            pwr = cycles();
        else if (elapsed(pwr) > 1500)
            shut();
        if (now != last) {
            keytime = cycles();
            repeat = 0;
        }
        if ((now & (LEFT | RIGHT)) && elapsed(keytime) > (repeat ? 95u : 420u)) {
            hit |= now & (LEFT | RIGHT);
            keytime = cycles();
            repeat++;
        }
        last = now;
        if (elapsed(battick) >= 1000) {
            battick = cycles();
            bat = battery();
            seconds++;
            low = (bat >= 2800 && bat < 3300) ? low + 1 : 0;
            if (low >= 15 || seconds >= 900)
                shut();
        }
        if (hit)
            seconds = 0;
        int dir = hit & RIGHT ? 1 : hit & LEFT ? -1 : 0, change = 0;
        if (row >= 0) {
            if ((hit & MODE) || ((hit & OK) && row == 6)) {
                row = -1;
                dirty = 1;
            } else if (hit & (UP | DOWN)) {
                row = rotate(row, hit & UP ? -1 : 1, 7);
                dirty = 1;
            } else if (dir || (hit & OK)) {
                if (!dir)
                    dir = 1;
                if (row == 0)
                    span = rotate(span, dir, 9);
                if (row == 1)
                    range = rotate(range, dir, 10);
                if (row == 2)
                    dc = !dc;
                if (row == 3)
                    win = rotate(win, dir, 3);
                if (row == 4)
                    trace = rotate(trace, dir, 3);
                if (row == 5) {
                    cal = !cal;
                    calOut();
                }
                if (row == 1 || row == 2)
                    setGain();
                if (row < 6)
                    change = 1;
                dirty = 1;
            }
        } else if (hit & MODE) {
            row = 0;
            dirty = 1;
        } else if (hit & RUN) {
            pauseRun = !pauseRun;
            dirty = 1;
        } else if (hit & OK) {
            marker = marker ? 0 : (valid ? peak : 1);
            dirty = 1;
        } else if (hit & AUTO) {
            trace = rotate(trace, 1, 3);
            change = 1;
        } else if (dir) {
            if (marker && valid) {
                marker += dir * (repeat > 5 ? 16 : 1);
                if (marker < 1)
                    marker = 1;
                if (marker > viewMax)
                    marker = viewMax;
                dirty = 1;
            } else {
                span = rotate(span, dir, 9);
                change = 1;
            }
        } else if (hit & (UP | DOWN)) {
            if ((hit & UP) && range > 0)
                range--;
            if ((hit & DOWN) && range < 9)
                range++;
            setGain();
            change = 1;
        }
        if (change) {
            valid = 0;
            pauseRun = 0;
            marker = 0;
            dirty = 1;
        }
        if (row >= 0) {
            if (dirty)
                options(row);
        } else if (!pauseRun) {
            if (capture()) {
                analyze();
                display();
                err = 0;
            } else {
                if (!err) {
                    clear();
                    text(17, 90, "ADC / DMA TIMEOUT", 2, RED);
                    text(18, 125, "CHECK INPUT CLOCK  /  MODE OPTIONS", 1, WHITE);
                    show();
                }
                err = 1;
                valid = 0;
                waitms(35);
            }
        } else if (dirty)
            display();
        dirty = 0;
        waitms(hit ? 26 : 6);
    }
}
// Called after the factory SystemInit, before the stock C runtime.
// The two returns preserve the live power latch. Neither writes flash.
uint32_t chooser(void) {
    unsigned old2 = R(RCC + 0x18), oldh = R(RCC + 0x14);
    R(RCC + 0x18) |= 0x7d;
    unsigned saved[5][3];
    for (int i = 0; i < 5; i++) {
        unsigned port = A + 1024 * i;
        saved[i][0] = R(port);
        saved[i][1] = R(port + 4);
        saved[i][2] = R(port + 12);
    }
    set(D, 3, 1);
    pin(D, 3, 3);
    feed();
    input(C, 6);
    input(C, 7);
    input(C, 8);
    input(C, 9);
    input(P, 13);
    input(P, 14);
    input(P, 15);
    input(D, 2);
    input(D, 13);
    for (volatile uint32_t *p = __begin; p < __end; p++) {
        *p = 0;
        if (!((uintptr_t)p & 1023))
            feed();
    }
    mhz = 8;
    waitms(4);
    unsigned first = keys(), choice = 0;
    unsigned mux = R(0x40010030);
    if (first & UP)
        choice = 0;
    else if (first & RUN)
        choice = 1;
    else {
        set(A, 2, 0);
        pin(A, 2, 3);
        lcd();
        if (first & MODE) {
            set(A, 2, 1);
            spectrum();
        }
        bootScreen(0);
        set(A, 2, 1);
        unsigned prev = first, idle = 0, hold = 0, armed = 0;
        for (;;) {
            waitms(10);
            unsigned key = keys(), hit = key & ~prev;
            prev = key;
            if (!(key & POWER)) {
                hold = 0;
                armed = 1;
            } else if (armed && ++hold > 170)
                shut();
            if (hit & (OK | RUN)) {
                while (keys() & (OK | RUN))
                    feed();
                waitms(35);
                break;
            }
            if (hit & (UP | DOWN | LEFT | RIGHT)) {
                choice = rotate(choice, hit & (UP | LEFT) ? -1 : 1, 3);
                bootScreen(choice);
                idle = 0;
            }
            if (++idle >= 6000)
                shut();
        }
        if (choice == 2)
            spectrum();
        set(A, 2, 0);
        R(0xa0000000) &= ~1u;
        R(0x40010030) = mux;
    }
    for (int i = 0; i < 5; i++) {
        unsigned port = A + 1024 * i;
        unsigned v = saved[i][0], od = saved[i][2];
        if (port == D) {
            v = (v & ~0xf000u) | 0x3000u;
            od |= 8;
        }
        R(port + 12) = od;
        R(port) = v;
        R(port + 4) = saved[i][1];
    }
    R(RCC + 0x14) = oldh;
    R(RCC + 0x18) = old2;
    feed();
    return choice ? APRE : STOCK;
}
