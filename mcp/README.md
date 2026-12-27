# DSO-510 MCP server

Lets Claude read and control the scope: capture and measure, change the range, run the generator, listen to and send UART, measure a frequency response. Windows x64, one file, no Python. [На русском](README_RU.md).

It talks to **Open Firmware** over USB. Capture and UART receive work with any Open Firmware; everything else needs the build with `firmware/open-remote.patch`. For correct voltages use the build with `firmware/open-offset-cal.patch` too.

## Install

1. Download and unpack [DSO510_MCP_Win64.zip](../downloads/DSO510_MCP_Win64.zip).
2. Quit the Claude desktop app completely (tray icon, Quit).
3. Run `DSO510_MCP_Setup.exe` and press Enter. It copies itself to `%LOCALAPPDATA%\DSO510-MCP` and adds one entry, `dso510`, to `claude_desktop_config.json`. Other entries stay; the previous file is kept next to it.
4. Start Claude. Switch the scope on with MODE + POWER, connect USB and press Stop in DSO-510 Studio: only one program can use the port.

The file is not signed, so Windows may warn. Another MCP client can start the same program over stdio, without arguments.

To remove it, delete the `dso510` entry and the folder.

## Tools

| Tool | What it does |
| --- | --- |
| `scope_status` | range, timebase, trigger, generator, battery, firmware |
| `scope_capture` | one capture: Vpp, RMS, frequency, duty, spectrum lines, clipping, outline; optional CSV |
| `scope_configure` | V/div, time/div, offset, trigger, AC/DC, ×1/×10, run |
| `scope_auto` | same as a short press of AUTO |
| `generator_set` | waveform, frequency, amplitude, output on or off |
| `uart_receive` | decode the probe signal, up to 115200 baud |
| `uart_send` | send up to 256 bytes from the generator output |
| `frequency_response` | sweep and −3 dB point; restores the settings |

**The generator output is 0 to 3.1 V and unprotected. Connect it only to inputs.**

Frequency is reported only when all periods agree or one spectral line clearly dominates. CSV files go to `DSO510 Studio` in the home folder.

## Build and test

`build.cmd` builds the program (Go 1.25+). `test.sh` runs the server against a simulated scope compiled from the real Open Firmware sources; prepare `firmware/upstream` with both patches first.

Checked on one DSO-510 with firmware 1.0.1: status, settings, AUTO, capture and CSV. Generator, UART and frequency response were checked only in the simulator.
