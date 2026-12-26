# Installation

[По-русски](install_RU.md)

There are two parts: the firmware on the scope and DSO-510 Studio on the computer. Studio works only with Open Firmware, which is inside the combined image.

## 1. Check the stock version first

In the stock firmware open the settings, then **About**, and write the version down.

| About shows | What to do |
| --- | --- |
| **V1.0.x** | Continue with step 2. Tested by the author on V1.0.3; other V1.0.x versions were not checked. |
| **V2.0.x or any other V2** | **Stop.** The combined image contains stock V1.0.3, which [damages V2.0.x calibration](calibration.md). This repository has no combined image for V2 yet. |
| **V1.0.3, but the scope had V2.0.x before** | The calibration may already be damaged. Read [the repair notes](calibration.md#repair) before going back to V2.0.x. |
| **The stock firmware does not start** | Use the last version you know it had. If you do not know it, do not write an image with V1.0.3. |

## 2. Prepare the files

1. Download the stock BIN **of the version you have now** from [FNIRSI](https://www.fnirsi.com/pages/manuals-firmwares?category=digital-oscilloscope) and keep it for recovery.
2. Build `DSO510_103_APRE_OPEN.bin` on Linux or WSL: [instructions](../README.md#build-the-firmware-locally-linux--wsl). A ready-made file is not distributed, because the stock and APRE binaries belong to their authors.
3. Compare its SHA-256 with the one in the README.

## 3. Write the firmware

Charge the scope and disconnect the probe.

### macOS

1. Turn on Full Disk Access for Terminal in System Settings > Privacy & Security and restart Terminal.
2. Switch the scope off, unplug USB and run:

   ```bash
   ./firmware/macos/flash.sh path/to/DSO510_103_APRE_OPEN.bin
   ```

3. Type the version from About, then the Mac password.
4. When asked, hold OK (press the wheel) and press POWER **without the cable**. When `Firmware upgrade` appears, plug in USB.
5. Do not touch the scope until the script ends.

### Windows

**Nothing checks the version here, so step 1 is the only protection.** Follow [Updating the instrument](../README.md#updating-the-instrument).

### How the macOS script handles versions

The script cannot read the version from the scope in update mode, so it relies on what you type.

1. It identifies the file by SHA-256 and knows which stock version is inside. Unknown files are refused.
2. It asks for the version from About, for example `2.0.5` or `V2.0.5`.
3. It compares the first number of both versions and decides before anything is written:

| On the scope | File | Result |
| --- | --- | --- |
| V1.x | combined image or stock V1.0.3 | continues |
| V2.x | combined image or stock V1.0.3 | **refused** |
| V2.x | stock V2.0.5 | continues |
| V1.x | stock V2.0.5 | warning, continues only after `yes` |
| empty or not a version | any | **refused** |

`--check` writes nothing. It compares the versions only if you add `--stock-version`; otherwise it just warns if the file contains V1.0.3.

A wrong answer defeats the check, so do not guess. The question was tested with simulated input, not in a real update.

### If an AI agent runs the script

Without a terminal to type in, the script does not guess: it stops and says what is missing. The agent has to:

1. **Ask the owner to read the version in About** on the scope. Not guess it, and not take it from a file name, this guide or an earlier session.
2. Pass the answer:

   ```bash
   ./firmware/macos/flash.sh --stock-version 1.0.3 path/to/DSO510_103_APRE_OPEN.bin
   ```

3. Let the owner enter the Mac password and press the buttons on the scope. If `sudo` cannot ask for the password, give the owner the command to run in Terminal.

| Exit code | Meaning | What the agent does |
| --- | --- | --- |
| 3 | version missing or not recognised | asks the owner |
| 4 | V1.0.3 refused on a V2.x scope | stops and explains; there is no override |
| 5 | V2.0.5 on a V1.x scope needs consent | explains the risk; adds `--accept-calibration-risk` only if the owner agrees |
| 1, 2 | other error, wrong arguments | reads the message |

Code 4 must not be worked around by passing another version or copying the BIN by hand.

## 4. Check the scope

1. Press POWER and choose the stock firmware in the menu.
2. Connect the probe to the 1 kHz output and press AUTO **briefly**. Expect a still square wave of about 3 V.
3. If the voltage is far off, stop and read [calibration](calibration.md).

Holding AUTO starts auto-correction. Do that only with the probe fully disconnected from the scope.

## 5. Install DSO-510 Studio

- **macOS:** run `./studio/install_macos.sh`. If macOS blocks the app, build it with `./studio/install_macos.sh --build` (Go 1.25+ and Command Line Tools).
- **Windows:** unzip `downloads/DSO510_Studio_Win64.zip` and run `DSO510_Studio.exe`.

Start the scope with **MODE + POWER**, plug in USB, open Studio and press Start («Старт»).

## Going back

Write the stock BIN of the version the scope had originally, the same way as in step 3. After the combined image the script should be told what About shows now. Going back from macOS has not been tested on hardware, and recovery is not guaranteed.
