# FNIRSI DSO-510 Triple Boot

**An unofficial experimental launcher for the original DSO-510 firmware, APRE-510 and DSO-510 Open Firmware, plus a desktop oscilloscope application.**

I really liked the community projects for this little oscilloscope and wanted other owners to try them without giving up the original firmware. On my early DSO-510, the official V2.0.5 update stopped displaying a known 1 kHz test signal. Factory reset did not help; reverting to V1.0.3 restored normal operation. That is why this project keeps the V1.0.3 application.

This is primarily a community integration and experiment, not a rewrite of the upstream projects. Very little of the implementation was written manually: AI-assisted development was used extensively to assemble, adapt and test the code. Credit for the existing firmware belongs to the original authors.

> **Experimental:** the combined image has been checked in software and a Cortex-M4 emulator, but not fully tested on real hardware. Compatibility with other revisions and recovery are not guaranteed. Do not use this for safety-critical measurements.

> **Do not install this image on a scope that has stock V2.0.x.** It contains stock V1.0.3, which overwrites half of the calibration that V2.0.x keeps in flash at `0x08006000`. On one device that ran V2.0.5, a 3.1 V signal then read as 37.6 V, AUTO chose the wrong range, and the stock auto-correction hung until the saved calibration was restored. Check the version in the stock firmware under About first. [Details, cause and repair](docs/calibration.md).

**[Installation guide](docs/install.md)**: which firmware version is safe, writing the image, installing Studio.

## Three firmware modes

| Power-on key | Mode |
| --- | --- |
| POWER | Graphical boot menu |
| UP + POWER | Original FNIRSI V1.0.3 oscilloscope and generator |
| RUN + POWER | APRE-510 v0.49 serial/line analyzer |
| MODE + POWER | Open Firmware 1.0.1: oscilloscope, generator, CSV, USB streaming |
| OK + POWER | Original firmware update mode |

Choose from the menu with the arrow keys or wheel, confirm with OK or RUN. To change applications, power off and restart. The following menu captures are **rendered by the emulator**, not photographs of a physical device.

<p align="center">
<img src="docs/images/menu-stock.png" width="270" alt="FNIRSI menu selection">
<img src="docs/images/menu-apre.png" width="270" alt="APRE selection">
<img src="docs/images/menu-open.png" width="270" alt="Open Firmware selection">
</p>

## DSO-510 Studio (Windows x64)

[Download Studio 1.0 (ZIP)](downloads/DSO510_Studio_Win64.zip) · [Source code](studio/src/) · [Russian user guide](studio/README_RU.txt)

![DSO-510 Studio running with a synthetic demo signal](docs/images/studio-demo.png)

A standalone Go desktop companion for **Open Firmware**. It uses a local browser UI on loopback; Python and Qt are not needed. Supports live and single-frame capture, logging up to 500 kS/s (firmware protocol), FFT up to 65,536 points, four windows, Max Hold, voltage/time cursors, UART 8N1 decoding, reference overlay, trackpad pinch zoom, measurements on a selected fragment, one-click CSV + PNG saving and demo mode. Hardware input settings remain on the device. Do not use it with stock/APRE modes.

Unzip, run `DSO510_Studio.exe`, then try the demo. For hardware use, close any competing serial client, start Open Firmware on the scope, attach a USB data cable, choose the correct COM port and start acquisition. The executable is unsigned; native Windows + physical-device operation still needs validation. SHA-256: `eb8eeda34b6d0497b9c31ba7d5afe68015cf273579af6ae9fa55864ff5ae2c82`.

### Scope control and signal generator

With an Open Firmware built with `firmware/open-remote.patch`, Studio also controls the instrument. With the earlier Open Firmware it still shows and records the signal, but the controls are disabled.

- **Oscilloscope:** AUTO, V/div, time/div, vertical and horizontal position, trigger level, edge and mode, AC/DC, ×1/×10. Drag the trace or the markers; changes made with the buttons on the scope appear in Studio.
- **Generator:** 18 waveforms, including all 13 from the stock firmware, noise, ECG, servo pulses, a hand-drawn shape and a copy of the captured signal. 1 Hz to 50 kHz, 0 to 3.1 V. The probe signal can be overlaid on the requested one.
- **UART TX:** sends text or hex bytes from the generator output at 300 to 921600 baud, with parity, stop bits, inversion and repeat. Up to 115200 baud Studio can read the message back through the probe and compare it.
- **Sweep and frequency response:** linear or logarithmic sweep, and a Bode magnitude plot of a circuit between the generator and the probe with the −3 dB point.

The output gives 3.1 V at most. Treat it as unprotected: connect it only to inputs, never to a powered output.

![Generator with the probe signal overlaid, demo](docs/images/studio-generator.png)
![UART transmitter, demo](docs/images/studio-uart-tx.png)

## MCP server for Claude (Windows)

[Download (ZIP)](downloads/DSO510_MCP_Win64.zip) · [Description and source](mcp/)

Lets Claude capture and measure signals, change the settings and use the generator and UART. Stop acquisition in Studio first: only one program can use the port.

## DSO-510 Studio (macOS)

[Download Studio 1.0 for macOS (ZIP)](downloads/DSO510_Studio_macOS.zip): Apple Silicon and Intel, macOS 12 or later. The same application in its own window, no browser needed.

```bash
./studio/install_macos.sh           # install the ready-made app to /Applications
./studio/install_macos.sh --build   # or build it from source first (Go 1.25+, Command Line Tools)
```

Start Open Firmware on the scope (MODE + POWER), attach a USB data cable, open DSO-510 Studio and press Start. The port is found automatically. The app is not signed or notarized by Apple, so macOS may block the first launch of a downloaded copy; building from source avoids that. Recordings go to `~/DSO510 Studio`.

## Build the firmware locally (Linux / WSL)

The stock and APRE binary images are **not distributed in this repository**. Obtain the exact donor files from their original sources and keep a known-good stock file for recovery.

1. Download `APP_DSO-510_V1.0.3_241009.bin` from [FNIRSI firmware downloads](https://www.fnirsi.com/pages/manuals-firmwares?category=digital-oscilloscope).
2. Download `DSO510_V2.0.5_APRE-510_v0.49.bin` from [APRE-510's original repository](https://github.com/zeromem0/apre-510/tree/main/bin).
3. From this repository's root, place those files in `inputs/`, then run:

```bash
python3 firmware/prepare_donor.py inputs/APP_DSO-510_V1.0.3_241009.bin inputs/DSO510_V2.0.5_APRE-510_v0.49.bin inputs/dual.bin
git -c core.autocrlf=false clone https://github.com/jRossel0310/FNIRSIDSO510-Firmware.git firmware/upstream
git -C firmware/upstream checkout --detach 7fccb303e37f990ffef4888f9dc6dbfa55d68431
cd firmware
python3 -m venv .venv
source .venv/bin/activate
pip install -r requirements.txt
python3 check.py
git -C upstream apply ../open-remote.patch
git -C upstream apply ../open-offset-cal.patch
python3 build.py ../inputs/dual.bin
python3 test.py --preview
make -C upstream/tests run
sha256sum DSO510_103_APRE_OPEN.bin
```

The expected SHA-256 of the combined image is `af18cbc61ae1703989ee1f51166b10d491dc72be1e52072d0eb8ee4c338c9846` (670632 bytes). `open-remote.patch` adds USB remote control, generator shape upload and the UART transmitter to Open Firmware; `open-offset-cal.patch` [corrects voltages](docs/calibration.md#open-firmware-wrong-voltage-when-the-trace-is-shifted) on scopes whose factory calibration Open Firmware cannot read, and marks the firmware 1.0.1. Earlier images built without them have other hashes (`04f7e94bab5e31b959e64c4e27659bcf963dff4c89735382805bd4a05dfa5c0e`, `244e8e9d79586082cff7ec07234c268161b38b6f5a8f0908fc1b82e546b7afe9`); `flash.sh` accepts all three. The donor preparation script verifies the two input hashes and the resulting donor hash before writing anything. Build instructions in [Russian](firmware/README_RU.md). Requires Bash, make, GNU sed, a host C compiler and Python 3.

### Updating the instrument

**Check About in the stock firmware first: if it shows V2.0.x, stop** (see the warning at the top). This applies to copying the BIN from Windows too, where nothing checks the version for you.

Only after checking that the hardware and stock version match: charge the device, unplug the probe, retain a working original BIN and use a data-capable USB cable. With the instrument off, hold OK (wheel press) while switching on. Copy only your locally generated BIN to the DSO-510 update volume with Ready.TXT, then wait for the update to finish without disconnecting power. If the stock updater is still available and the new firmware does not work, use the known-good stock file. Recovery is not guaranteed. The original bootloader is not included in the combined image.

### Updating from macOS

Do not copy the BIN with Finder or `cp`: macOS writes service files and data in an order the bootloader does not expect. Use the script, which blocks mounting of new USB disks while it runs and writes the sectors in the order the bootloader needs:

```bash
./firmware/macos/flash.sh --check path/to/DSO510_103_APRE_OPEN.bin   # check only, writes nothing
./firmware/macos/flash.sh path/to/DSO510_103_APRE_OPEN.bin
```

1. Turn on Full Disk Access for Terminal in System Settings > Privacy & Security, then restart Terminal. Without it macOS refuses raw disk access. You can turn it off afterwards.
2. Read the stock version in About, then switch the scope off, unplug USB and start the script. It asks for that version before writing and refuses to put V1.0.3 on a scope with V2.0.x.
3. When asked, hold OK (press the wheel) and press POWER **without the cable**. When `Firmware upgrade` appears, plug in USB.
4. Leave the scope alone until the script finishes.

The script accepts only files with a known SHA-256: the combined image above and stock V1.0.3 and V2.0.5. The same command with a stock file is the way back. Tested on one device running V2.0.5: the combined image was written from macOS and read back identical, but using its V1.0.3 mode is what damaged the calibration there. The version question was added after that and was tested without a scope. Going back to stock from macOS has not been tested on hardware.

## Earlier experiment: on-device FFT

The earlier [Spectrum Analyzer experiment](experiments/spectrum-analyzer/) is documented separately; it is **not part of the current triple-boot image**. 4096-point FFT, selectable spans and windows, marker, averaging and max hold. Frequency and amplitude accuracy have not been verified on hardware.

![Experimental FFT screen, emulator preview](docs/images/fft-spectrum.png)

SDR/radio experiments were removed; receiving a usable radio signal was not demonstrated.

## Credits and related projects

- [Jacob Rossel / jRossel0310 — FNIRSIDSO510-Firmware](https://github.com/jRossel0310/FNIRSIDSO510-Firmware), [pinned source revision](https://github.com/jRossel0310/FNIRSIDSO510-Firmware/tree/7fccb303e37f990ffef4888f9dc6dbfa55d68431), MIT. The original [PC tools](https://github.com/jRossel0310/FNIRSIDSO510-Firmware/tree/main/tools) are also available there.
- [zeromem0 — APRE-510 protocol analyzer](https://github.com/zeromem0/apre-510), [web analyzer](https://zeromem0.github.io/apre/), [firmware files](https://github.com/zeromem0/apre-510/tree/main/bin).
- [ArteryTek AT32F403A/407 firmware library](https://github.com/ArteryTek/AT32F403A_407_Firmware_Library) and [FNIRSI](https://www.fnirsi.com/) for the original instrument, firmware and hardware references.
- [haku90 — DSO-510-signals](https://github.com/haku90/DSO-510-signals), MIT: the macOS mount blocker and the approach used in [firmware/macos](firmware/macos/).
- Third-party notices are retained in the source files and included license files. The original stock/APRE binaries remain subject to their authors' terms. No affiliation or endorsement is implied.

Feedback from owners of different DSO-510 hardware revisions is welcome. Please include the original firmware version, hardware revision if known, and what you tested. 
