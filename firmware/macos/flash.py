#!/usr/bin/env python3
"""Update an FNIRSI DSO-510 from macOS through its update mode (OK + POWER).

  python3 flash.py FILE.bin        check the file and the device, write nothing
  python3 flash.py FILE.bin -w     write the file, asks for the Mac password

Exit codes: 1 error, 2 wrong arguments, 3 version needed, 4 version refused, 5 consent needed.
Normally started by flash.sh. Based on tools/macos from haku90/DSO-510-signals (MIT).
"""
import argparse, fcntl, hashlib, os, re, struct, subprocess, sys, time

SEC, ROOT, DATA = 2048, 8, 17            # directory at 0x4000, data from 0x8800
APP, END = 0x08007000, 0x080FF800
NEED_VERSION, REFUSED, NEED_CONSENT = 3, 4, 5
HERE = os.path.dirname(os.path.abspath(__file__))
KNOWN = {
    "af18cbc61ae1703989ee1f51166b10d491dc72be1e52072d0eb8ee4c338c9846": "FNIRSI 1.0.3 + APRE-510 + Open Firmware 1.0.1 with USB control and offset calibration fix",
    "04f7e94bab5e31b959e64c4e27659bcf963dff4c89735382805bd4a05dfa5c0e": "FNIRSI 1.0.3 + APRE-510 + Open Firmware with USB control",
    "244e8e9d79586082cff7ec07234c268161b38b6f5a8f0908fc1b82e546b7afe9": "FNIRSI 1.0.3 + APRE-510 + Open Firmware",
    "0afd2b1153f66920edfe763f714e3455751ee4d326d6dc852082a8e5c9394d28": "FNIRSI 2.0.5 (stock)",
    "ae8b83a5428da4aa660ef7033111316c4bdbd8d8bae218538e29b20d8aff4351": "FNIRSI 1.0.3 (stock)",
}

# Stock application inside each image: V1.0.3 and V2.0.x store calibration differently.
STOCK = {
    "af18cbc61ae1703989ee1f51166b10d491dc72be1e52072d0eb8ee4c338c9846": 1,
    "04f7e94bab5e31b959e64c4e27659bcf963dff4c89735382805bd4a05dfa5c0e": 1,
    "244e8e9d79586082cff7ec07234c268161b38b6f5a8f0908fc1b82e546b7afe9": 1,
    "0afd2b1153f66920edfe763f714e3455751ee4d326d6dc852082a8e5c9394d28": 2,
    "ae8b83a5428da4aa660ef7033111316c4bdbd8d8bae218538e29b20d8aff4351": 1,
}


def die(msg):
    sys.exit("STOP: " + msg)


def check_image(d):
    sha = hashlib.sha256(d).hexdigest()
    if sha not in KNOWN:
        die("file is not on the known list, sha256 " + sha)
    sp, rst = struct.unpack_from("<2I", d)
    if not (0x20000000 < sp <= 0x20038000 and rst & 1 and APP < rst < APP + len(d) <= END):
        die("not a DSO-510 image")
    return KNOWN[sha]


def stop(code, msg):
    print("STOP: " + msg, file=sys.stderr)
    sys.exit(code)


def check_version(img, text, accept):
    """Compare the stock version on the scope with the one in the file. Returns (version, accept)."""
    new = STOCK[hashlib.sha256(img).hexdigest()]
    if text is None:
        if not sys.stdin.isatty():
            stop(NEED_VERSION, "the stock version on the scope is required, nothing was written.\n"
                 "Ask the owner to open the stock firmware settings, then About, and read the version.\n"
                 "Do not guess it and do not take it from a file name. Then run again with\n"
                 "  --stock-version X.Y.Z")
        print("\nOn the scope, open the stock firmware settings, then About, and read the version.")
        print("If the stock firmware does not start, enter the last version you know it had.")
        try:
            text = input("Stock version on the scope (for example 2.0.5): ")
        except EOFError:
            text = ""
    text = text.strip()
    m = re.fullmatch(r"[vV]?([12])\.(\d+)(\.\d+)?", text)
    if not m:
        stop(NEED_VERSION, "version not recognised: %r. Nothing was written" % text)
    old = int(m[1])
    print("Stock version on the scope: %s" % text)
    if new == 1 and old != 1:
        stop(REFUSED, "this file contains stock V1.0.3 and the scope has %s. V1.0.3 overwrites half of the\n"
             "V2.0.x calibration, after which voltages and AUTO are wrong. Nothing was written.\n"
             "There is no option to override this. See docs/calibration.md" % text)
    if new == 2 and old != 2 and not accept:
        print("WARNING: V1.0.3 does not store the second half of the calibration that V2.0.x reads.\n"
              "After this update voltages and AUTO may be wrong.")
        if not sys.stdin.isatty():
            stop(NEED_CONSENT, "the owner has to agree to this risk, nothing was written.\n"
                 "If they do, run again with --accept-calibration-risk")
        try:
            accept = input("Type yes to continue: ").strip().lower() == "yes"
        except EOFError:
            accept = False
        if not accept:
            stop(NEED_CONSENT, "cancelled, nothing was written")
    return text, accept


def plan(root, img):
    if root[:5].upper() != b"READY" or root[8:11] != b"TXT":
        die("the bootloader does not report Ready: %r" % bytes(root[:64]))
    if root[32:39] != b"DSO-510" or root[43] != 0x08:
        die("the volume label is not DSO-510: %r" % bytes(root[:64]))
    if any(root[64:]):
        die("unexpected files in the directory. Switch the scope off and start again")
    e = bytearray(32)
    e[0:11] = b"DSO510  BIN"
    e[11] = 0x20
    struct.pack_into("<HHHI", e, 22, 0x6000, 0x5D95, 3, len(img))
    out = [(ROOT, bytes(root[:64]) + bytes(e) + bytes(SEC - 96))]
    for i in range(0, len(img), SEC):
        out.append((DATA + i // SEC, img[i:i + SEC].ljust(SEC, b"\xff")))
    return out


def find_disk():
    t = subprocess.run(["ioreg", "-r", "-c", "IOUSBHostDevice", "-n", "AT32 Mass Storage", "-l", "-w0"],
                       capture_output=True, text=True).stdout
    if "msc iap" not in t.lower():
        return None
    n = set(re.findall(r'"BSD Name" = "(disk\d+)"', t))
    return n.pop() if len(n) == 1 else None


def mounted(disk):
    return "/dev/" + disk + " " in subprocess.run(["mount"], capture_output=True, text=True).stdout


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("file")
    ap.add_argument("-w", dest="write", action="store_true", help="write the file")
    ap.add_argument("--stock-version", metavar="X.Y.Z", help="version the owner read in About on the scope")
    ap.add_argument("--accept-calibration-risk", action="store_true",
                    help="the owner agreed to put V2.0.5 on a V1.0.x scope")
    a = ap.parse_args()
    write = a.write
    img = open(a.file, "rb").read()
    print("File: %s, %d bytes, %s" % (os.path.basename(a.file), len(img), check_image(img)), flush=True)
    if write or a.stock_version is not None:
        version, accept = check_version(img, a.stock_version, a.accept_calibration_risk)
        if write and os.geteuid() != 0:
            print("Enter the Mac password if asked.", flush=True)
            os.execvp("sudo", ["sudo", "/usr/bin/python3", os.path.abspath(__file__), os.path.abspath(a.file),
                               "-w", "--stock-version", version] + ["--accept-calibration-risk"] * accept)
    elif STOCK[hashlib.sha256(img).hexdigest()] == 1:
        print("WARNING: do not write this file to a scope that has stock V2.0.x, it damages the calibration.")
    if find_disk():
        die("the scope is already in update mode. Switch it off and run the script again")
    guard = subprocess.Popen([os.path.join(HERE, "nomount"), "600"], stdout=subprocess.DEVNULL)
    try:
        time.sleep(1)
        if guard.poll() is not None:
            die("the mount blocker did not start")
        print("New USB disks will not be mounted until the script ends.")
        print("Now, with the cable unplugged: hold OK (press the wheel) and press POWER.\nWhen \"Firmware upgrade\" appears, plug in the USB cable. Waiting up to 5 minutes...", flush=True)
        disk = None
        for _ in range(600):
            disk = find_disk()
            if disk:
                break
            time.sleep(0.5)
        if not disk:
            die("no scope in update mode found")
        time.sleep(2)
        if mounted(disk):
            die("macOS mounted the disk. Switch the scope off and start again")
        raw = "/dev/r" + disk
        print("Found a DSO-510 in update mode: " + raw)
        if not write:
            print("Check only, nothing was written.")
            return
        try:
            fd = os.open(raw, os.O_RDWR)
        except PermissionError:
            die("macOS denied access, nothing was written. Turn on Full Disk Access for Terminal in "
                "System Settings > Privacy & Security, quit Terminal and start again")
        bs = struct.unpack("I", fcntl.ioctl(fd, 0x40046418, b"\0" * 4))[0]    # DKIOCGETBLOCKSIZE
        if bs != SEC:
            die("unexpected sector size %d" % bs)
        if os.pread(fd, SEC, 0)[3:8] != b"MSDOS":
            die("unexpected boot sector")
        w = plan(os.pread(fd, SEC, ROOT * SEC), img)
        for k, (s, d) in enumerate(w):
            try:
                n = os.pwrite(fd, d, s * SEC)
            except OSError as x:
                if k == len(w) - 1:
                    print("\n(the scope disconnected on the last block, this is normal)")
                    break
                die("writing stopped at block %d/%d: %s. Start again from the beginning." % (k, len(w), x))
            if n != SEC:
                die("short write at block %d. Start again from the beginning." % k)
            print("\rWriting %d/%d" % (k + 1, len(w)), end="", flush=True)
        print()
        try:
            os.close(fd)
        except OSError:
            pass
        for _ in range(40):
            if not os.path.exists(raw):
                print("The disk is gone: the scope took the file and is restarting. Check its screen.")
                return
            time.sleep(0.5)
        print("The disk is still visible. Check the scope screen.")
    finally:
        time.sleep(3)
        guard.terminate()


if __name__ == "__main__":
    main()
