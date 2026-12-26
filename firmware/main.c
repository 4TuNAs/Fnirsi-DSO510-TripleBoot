#include <stdint.h>
#define R(x) (*(volatile uint32_t *)(uintptr_t)(x))
#define B(x) (*(volatile uint16_t *)(uintptr_t)(x))
#define RCC 0x40021000u
#define A 0x40010800u
#define P 0x40010c00u
#define C 0x40011000u
#define D 0x40011400u
#define E 0x40011800u
#define CMD B(0x6001fffeu)
#define DATA B(0x60020000u)
#define STOCK 0x08007185u
#define APRE 0x0809e183u
#define OPEN_BASE 0x08058000u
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
static void bootScreen(int focus) {
    clear();
    text(14, 15, "DSO-510", 2, WHITE);
    text(228, 19, "SELECT APP", 1, TEAL);
    rect(14, 39, 292, 1, GRID);
    static const char *const names[] = {"FNIRSI 1.0.3", "APRE-510", "OPEN FIRMWARE"};
    static const char *const sub[] = {"OSCILLOSCOPE + GENERATOR", "V0.49  /  SERIAL + LOGGER",
                                      "SCOPE + GEN  /  CSV + USB STREAM"};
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
static int rotate(int n, int amount, int count) { return (n + count + amount) % count; }
// Called after the factory SystemInit, before the stock C runtime.
// Preserve the live power latch on all paths. The menu never writes flash.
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
    else if (first & MODE)
        choice = 2;
    else {
        set(A, 2, 0);
        pin(A, 2, 3);
        lcd();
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
        set(A, 2, 0);
        R(0xa0000000) &= ~1u;
        R(0x40010030) = mux;
    }
    if (choice == 2) {
        while (keys() & (MODE | POWER))
            feed();
        waitms(30);
        if (R(OPEN_BASE) != 0x20018000u || !(R(OPEN_BASE+4) & 1u) ||
            R(OPEN_BASE+4) < OPEN_BASE+400 || R(OPEN_BASE+4) >= 0x08080000u)
            choice = 0;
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
    return choice == 2 ? OPEN_BASE : choice ? APRE : STOCK;
}
