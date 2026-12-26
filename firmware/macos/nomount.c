/* Blocks automatic mounting of new USB disks for the given time and prints what appeared.
   Writes nothing to disk. Usage: ./nomount [seconds] [--any]  (--any: disk images too, for testing) */
#include <CoreFoundation/CoreFoundation.h>
#include <DiskArbitration/DiskArbitration.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
static int any;
static void str(CFDictionaryRef d, CFStringRef k, char *b, size_t n) {
    b[0] = 0; CFTypeRef v = d ? CFDictionaryGetValue(d, k) : NULL;
    if (v && CFGetTypeID(v) == CFStringGetTypeID()) CFStringGetCString(v, b, n, kCFStringEncodingUTF8);
}
static int match(DADiskRef disk, const char *what) {
    CFDictionaryRef d = DADiskCopyDescription(disk);
    char p[64], v[64], m[64], n[128];
    str(d, kDADiskDescriptionDeviceProtocolKey, p, sizeof p);
    str(d, kDADiskDescriptionDeviceVendorKey, v, sizeof v);
    str(d, kDADiskDescriptionDeviceModelKey, m, sizeof m);
    str(d, kDADiskDescriptionVolumeNameKey, n, sizeof n);
    int hit = any || !strcmp(p, "USB");
    const char *b = DADiskGetBSDName(disk);
    if (hit) { printf("%s %s protocol='%s' vendor='%s' model='%s' volume='%s'\n", what, b ? b : "?", p, v, m, n); fflush(stdout); }
    if (d) CFRelease(d);
    return hit;
}
static void appeared(DADiskRef k, void *c) { (void)c; match(k, "DISK"); }
static DADissenterRef approve(DADiskRef k, void *c) {
    (void)c;
    return match(k, "MOUNT BLOCKED") ? DADissenterCreate(NULL, kDAReturnNotPermitted, CFSTR("DSO-510 update in progress")) : NULL;
}
int main(int argc, char **argv) {
    double t = 300;
    for (int i = 1; i < argc; i++) { if (!strcmp(argv[i], "--any")) any = 1; else t = atof(argv[i]); }
    DASessionRef s = DASessionCreate(NULL);
    if (!s) return 1;
    DARegisterDiskMountApprovalCallback(s, NULL, approve, NULL);
    DARegisterDiskAppearedCallback(s, NULL, appeared, NULL);
    DASessionScheduleWithRunLoop(s, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
    puts("READY"); fflush(stdout);
    CFRunLoopRunInMode(kCFRunLoopDefaultMode, t, false);
    puts("DONE"); return 0;
}
