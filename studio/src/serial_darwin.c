#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOKitLib.h>
#include <IOKit/serial/IOSerialKeys.h>
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/select.h>
#include <termios.h>
#include <unistd.h>

int serialOpen(const char *path) {
	int fd = open(path, O_RDWR | O_NOCTTY | O_NONBLOCK | O_CLOEXEC);
	if (fd < 0) return -1;
	struct termios t;
	if (fd >= FD_SETSIZE || ioctl(fd, TIOCEXCL) || tcgetattr(fd, &t)) goto fail;
	cfmakeraw(&t);
	cfsetspeed(&t, B115200);
	t.c_cflag |= CLOCAL | CREAD;
	t.c_cflag &= ~(CRTSCTS | HUPCL);
	t.c_cc[VMIN] = 1;
	t.c_cc[VTIME] = 0;
	if (tcsetattr(fd, TCSANOW, &t)) goto fail;
	int lines = TIOCM_DTR | TIOCM_RTS;
	ioctl(fd, TIOCMBIS, &lines);
	tcflush(fd, TCIOFLUSH);
	return fd;
fail:;
	int e = errno;
	close(fd);
	errno = e;
	return -1;
}

static int ready(int fd, int ms, int wr) {
	fd_set s;
	FD_ZERO(&s);
	FD_SET(fd, &s);
	struct timeval tv = {ms / 1000, ms % 1000 * 1000};
	int r = select(fd + 1, wr ? NULL : &s, wr ? &s : NULL, NULL, &tv);
	return r < 0 && errno == EINTR ? 0 : r;
}

/* Число байт, 0 при тайм-ауте, -1 при отключении. */
int serialRead(int fd, void *buf, int n, int ms) {
	int r = ready(fd, ms, 0);
	if (r <= 0) return r;
	r = (int)read(fd, buf, n);
	if (r > 0) return r;
	return r < 0 && (errno == EAGAIN || errno == EINTR) ? 0 : -1;
}

int serialWrite(int fd, const void *buf, int n, int ms) {
	int done = 0;
	while (done < n) {
		if (ready(fd, ms, 1) <= 0) break;
		int r = (int)write(fd, (const char *)buf + done, n - done);
		if (r < 0 && errno != EAGAIN && errno != EINTR) return -1;
		if (r > 0) done += r;
	}
	return done;
}

static int number(io_object_t o, CFStringRef key) {
	int v = -1;
	CFTypeRef r = IORegistryEntrySearchCFProperty(o, kIOServicePlane, key, NULL,
		kIORegistryIterateRecursively | kIORegistryIterateParents);
	if (r) {
		if (CFGetTypeID(r) == CFNumberGetTypeID()) CFNumberGetValue(r, kCFNumberIntType, &v);
		CFRelease(r);
	}
	return v;
}

/* Строки «vid:pid /dev/cu.имя» для USB-портов; память освобождает вызывающий. */
char *serialPorts(void) {
	char *out = calloc(1, 16384);
	io_iterator_t it;
	if (!out || IOServiceGetMatchingServices(0, IOServiceMatching(kIOSerialBSDServiceValue), &it)) return out;
	for (io_object_t o; (o = IOIteratorNext(it)); IOObjectRelease(o)) {
		int vid = number(o, CFSTR("idVendor")), pid = number(o, CFSTR("idProduct"));
		CFTypeRef p = IORegistryEntryCreateCFProperty(o, CFSTR(kIOCalloutDeviceKey), NULL, 0);
		char path[512];
		if (vid >= 0 && p && CFStringGetCString(p, path, sizeof path, kCFStringEncodingUTF8)) {
			size_t n = strlen(out);
			snprintf(out + n, 16384 - n, "%04x:%04x %s\n", vid, pid, path);
		}
		if (p) CFRelease(p);
	}
	IOObjectRelease(it);
	return out;
}
