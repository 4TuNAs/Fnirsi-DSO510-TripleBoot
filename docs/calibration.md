# Stock V1.0.3 can damage V2.0.x calibration

**Do not run an image that contains stock V1.0.3 on a scope that has stock V2.0.x.** That includes the combined image from this repository. Check the version in the stock firmware under About first.

[По-русски](calibration_RU.md)

## Symptoms

Seen on one DSO-510 that came with V2.0.5, after its V1.0.3 mode had been used:

- The built-in 1 kHz signal (3.1 V) read as 37.6 V.
- AUTO picked 10 V/div and put the trigger level above the signal, so the trace did not stay still.
- Installing V2.0.5 again did not help.
- The stock auto-correction (AUTO held) hung on "Awaiting auto-correction".

## Cause

Both versions keep settings and calibration in the flash page at `0x08006000`:

| Offset | Content | V1.0.3 | V2.0.5 |
| --- | --- | --- | --- |
| `0x00`-`0x1F` | settings | writes | reads and writes |
| `0x20`-`0x5B` | offset table, first half | writes | reads and writes |
| `0x5C`-`0x9B` | offset table, second half | **writes leftover RAM data** | reads and writes |

V1.0.3 fills its save buffer only up to `0x5B` but writes the whole buffer to flash. V2.0.5 then loads the second half without a range check.

On the affected scope all 32 halfwords from `0x5C` to `0x9B` were `0x3A29` (14889). Before V1.0.3 was used they ranged from 2476 to 2554, and the PWM maximum is 4095.

This comes from disassembly and from page dumps taken before and after. The write was not reproduced a second time on purpose, and other V2.0.x versions were not examined.

## Repair

What worked on that scope: a saved copy of the page was put back, using a temporary V2.0.5 image that loaded the copy and saved it at power-off. All 4096 bytes then matched the copy, and V2.0.5 read 3.12 V with a stable trace. That tool is not part of this repository, and the page is specific to each scope: do not use a page from another one.

- **Factory reset** is not expected to help: in the V2.0.5 code it saves the already loaded table again. This was not tried.
- **Auto-correction** starts from the stored values and has no timeout that we found. With the damaged page it hung. With the page restored it finished, but only with the probe fully disconnected from the scope.

## Moving from V1.0.x to V2.0.5

A page last saved by V1.0.3 may hold the same leftover data, so V2.0.5 may misread voltages after the update. This has not been confirmed on hardware.

## Protection in this repository

`firmware/macos/flash.sh` asks for the version shown in About before it writes:

| On the scope | File | Result |
| --- | --- | --- |
| V2.0.x | contains V1.0.3 | refused |
| V1.0.x | contains V1.0.3 | continues |
| V2.0.x | stock V2.0.5 | continues |
| V1.0.x | stock V2.0.5 | warning, asks for `yes` |
| not recognised | any | refused |

The question was tested with simulated input, not in a real update. Copying the BIN from Windows has no such check.
