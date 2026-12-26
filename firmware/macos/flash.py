#!/usr/bin/env python3
"""Update an FNIRSI DSO-510 from macOS through its update mode (OK + POWER).

  python3 flash.py FILE.bin             check the file and the device, write nothing
  sudo python3 flash.py FILE.bin -w     write the file

Normally started by flash.sh. Based on tools/macos from haku90/DSO-510-signals (MIT).
"""
import fcntl, hashlib, os, re, struct, subprocess, sys, time

SEC, ROOT, DATA = 2048, 8, 17            # directory at 0x4000, data from 0x8800
APP, END = 0x08007000, 0x080FF800
HERE = os.path.dirname(os.path.abspath(__file__))
KNOWN = {
    "244e8e9d79586082cff7ec07234c268161b38b6f5a8f0908fc1b82e546b7afe9": "FNIRSI 1.0.3 + APRE-510 + Open Firmware",
    "0afd2b1153f66920edfe763f714e3455751ee4d326d6dc852082a8e5c9394d28": "FNIRSI 2.0.5 (stock)",
    "ae8b83a5428da4aa660ef7033111316c4bdbd8d8bae218538e29b20d8aff4351": "FNIRSI 1.0.3 (stock)",
}

# Stock application inside each image: V1.0.3 and V2.0.x store calibration differently.
STOCK = {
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


def check_version(img):
    """Ask for the installed stock version and refuse a mix that damages calibration."""
    new = STOCK[hashlib.sha256(img).hexdigest()]
    print("\nOn the scope, open the stock firmware settings, then About, and read the version.")
    print("If the stock firmware does not start, enter the last version you know it had.")
    try:
        text = input("Stock version on the scope (for example 2.0.5): ").strip()
    except EOFError:
        die("the version is required, nothing was written")
    m = re.fullmatch(r"[vV]?(\d+)\.(\d+)(\.\d+)?", text)
    if not m:
        die("version not recognised: %r. Nothing was written" % text)
    old = int(m[1])
    if new == 1 and old != 1:
        die("this file contains stock V1.0.3 and the scope has %s. V1.0.3 overwrites half of the\n"
            "V2.0.x calibration, after which voltages and AUTO are wrong. Nothing was written." % text)
    if new == 2 and old != 2:
        print("WARNING: V1.0.3 does not store the second half of the calibration that V2.0.x reads.\n"
              "After this update voltages and AUTO may be wrong.")
        try:
            ok = input("Type yes to continue: ").strip().lower() == "yes"
        except EOFError:
            ok = False
        if not ok:
            die("cancelled, nothing was written")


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
    args = [a for a in sys.argv[1:] if a != "-w"]
    write = "-w" in sys.argv
    if len(args) != 1:
        sys.exit(__doc__)
    img = open(args[0], "rb").read()
    print("File: %s, %d bytes, %s" % (os.path.basename(args[0]), len(img), check_image(img)))
    if write and os.geteuid() != 0:
        die("writing needs sudo")
    if write:
        check_version(img)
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
