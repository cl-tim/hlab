# Stock QIDI fixes and rollback

## Stock QIDI fixes

`hlab printer firmware fixes` applies maintenance to the **installed stock QIDI
Plus4 firmware**. You can run it independently of an upgrade, including after
using QIDI's own updater. The command changes host-side Klipper files, printer
configuration and Linux services. It does not flash a controller or install a
new firmware version.

Use `--target` with existing SSH access and noninteractive root sudo, or supply
a saved printer with `model: plus4` and `firmware: stock`. The command uses the
stock `mks` layout and accepts the same connection options as the
[firmware updater](stock-updates.md). Klipper must be ready and idle with every
heater target at zero. If a Klippee agent is running, it must report that no
configuration operation is in progress.

### Check and apply

Run these commands from your computer:

```powershell
hlab printer firmware fixes --target printer.local --check
hlab printer firmware fixes --target printer.local -y -o json
```

Use the same optional flags on both runs. For example, to add persistent USB
events and speed up repeated variable saves:

```powershell
hlab printer firmware fixes --target printer.local --usb-event-log --fast-variable-saves --check
hlab printer firmware fixes --target printer.local --usb-event-log --fast-variable-saves -y -o json
```

Read `changes` for the planned file paths and service actions, and `notes` for
skipped fixes. Include paths depend on the printer's active configuration.
Check mode stages temporary files on the printer without changing live
configuration or restarting services. hlab checks the active include graph
and refuses unsafe paths, unexpected duplicate sections and unsupported
power-loss recovery layouts. In-home add-on symlinks are resolved to the real
files.

Before a changed apply, hlab records the original bytes, owner, group and mode
of the tracked files, and records which files are new. It copies the recovery
archive to your computer and verifies its SHA-256 before it stops Klipper or
installs the fixes. Keep the [rollback paths and receipt](#undo-fixes).

After installing, hlab restarts Klipper and checks controller readiness and
the applicable loaded fixes. A successful apply reports `applied` or
`unchanged` with `startup_verified: true`. Run the same `--check` again to
confirm the `changes` list is empty. Startup verification checks loaded
configuration and services without running a print, homing, loading filament,
heating, or triggering power-loss recovery.

### Firmware support

Default fixes run when their version and layout checks pass. Each optional fix
requires the corresponding flag.

| Fix | Stock 1.6.0 | Stock 1.8.2 | Stock 2.1.1 and 2.1.3 |
| --- | --- | --- | --- |
| [Box output-clock guard and RFID insertion](#box-output-clock-guard-and-rfid-insertion) | Skipped | Default | Default |
| [Hardened power-loss recovery](#hardened-power-loss-recovery) | Skipped | Default | Default |
| [System log limits and cleanup](#system-log-limits-and-cleanup) | Default on small Armbian ramlog | Same | Same |
| [Recovery-screen loop restart](#recovery-screen-loop-restart) | Skipped | Default when detected | Same |
| [Box tool-change status shim](#box-tool-change-status-shim) | Skipped | Default | Keeps an existing shim |
| [Box motion-sensor polling](#box-motion-sensor-polling) | Refused | `--box-motion-polling` | Same |
| [Remove runout-flag delays](#remove-runout-flag-delays) | Skipped | `--trim-runout-waits` | Same |
| [Persistent USB event log](#persistent-usb-event-log) | `--usb-event-log` | Same | Same |
| [Faster tilt and mesh moves](#faster-tilt-and-mesh-moves) | `--fast-probing` | Same | Same |
| [Faster durable variable saves](#faster-durable-variable-saves) | `--fast-variable-saves` | Same | Same |
| [Timed Box drying](#timed-box-drying) | Refused | `--box-drying` | Same |

#### Firmware 1.6.0

The 1.6.0 profile requires a non-Box installation. It refuses the Box extras
module, Box configuration sections and Box controllers. The exact two
vendor `[resonance_tester]` stanzas may remain together in one file.
Changed stanzas, extra duplicates and duplicates split across includes are
refused.

The official USB archive adds a Z tilt step before mesh generation in
`PRINT_START`. The fixes preserve that macro and its chamber-heating
sequence. `--fast-probing` adjusts the reviewed tilt and mesh speeds in the
configuration. [USB package analysis](https://github.com/timo-quinn/qidi-plus4-firmware/blob/05dd0b7876fb79cf27750df17f7113de6cc65a53/docs/firmware/FIRMWARE-1.6.0.md)

The archive supplies the same recovery wrapper as 1.4.3 and omits base-image
files including `plr.cfg` and `virtual_sdcard.py`. The 1.6.0 fixes preserve
the existing recovery setup. Upgrading to 2.1.3 through hlab requires at
least 1.8.2.

## Default fixes

### Box output-clock guard and RFID insertion

Stock Box code on 1.8.2 and 2.1.1 can calculate the timing for `b_output` and
`e_output` using the main printer MCU's clock even when the pins belong to a
Box MCU. That mismatch can cause a `Timer too close` shutdown. At Klipper
startup, the guard validates both outputs and points each output at the MCU
that owns its pin.

2.1.3 ships the same Box extras binary as 2.1.1, so hlab uses the same guard.
[Firmware comparison](https://github.com/timo-quinn/qidi-plus4-firmware/blob/518c5d6a6b371c2c02ed880e8dae38efd09f614c/docs/firmware/FIRMWARE-2.1.3.md)

The guard also wraps QIDI's `RELOAD_ALL` command. It blocks automatic RFID
insertion (`RFID=1`) by default. A printer whose saved
`qidi_box_auto_insert` value is already `1` still accepts automatic insertion,
and manual loading continues to use QIDI's original handler. On printers
without an active Box, the guard loads as `inactive-no-box`.

**Files changed**

- `/home/mks/klipper/klippy/extras/box_output_clock_guard.py` is installed or updated.
- `/home/mks/printer_data/config/printer.cfg` gets `[box_output_clock_guard]`
  if that section is missing from the active configuration.

For an active Box, hlab verifies that both outputs report a Box-owned pin and
that `reload_all_guarded` is true. USB disconnects and MCU watchdog resets
still need separate diagnosis. [Clock guard mechanism](https://github.com/timo-quinn/qidi-plus4-firmware/blob/main/docs/fixes/QIDI-BOX-OUTPUT-CLOCK-GUARD.md)
and [2.1.1 live review](https://github.com/timo-quinn/qidi-plus4-firmware/blob/main/docs/firmware/FIRMWARE-2.1.1-LIVE-REVIEW.md).

### Hardened power-loss recovery

The legacy builder can replay a long history of fan commands during nozzle
cleanup, enough to stall host processing and cause a motion MCU
`Timer too close` shutdown. The hardened generator restores only the effective
fan state, waits for nozzle cleanup motion to finish, restores the checkpointed
position and print settings, and streams the remaining G-code.

The patched virtual SD card binds each checkpoint to the original G-code file
and publishes it through a bounded background writer after the corresponding
motion is due. A generated recovery print cannot overwrite its source
checkpoint. During startup and probing, a nozzle target below 150 °C defers
checkpoints. A later cold phase invalidates an earlier candidate. After a writer
failure, a new print can rearm checkpoints only after a durable line-zero reset.
A durable checkpoint can lag the motion the printer completed, so resuming
can repeat part of the print.

**Files changed**

- `/home/mks/klipper/klippy/extras/virtual_sdcard.py` is patched and
  `/home/mks/klipper/klippy/extras/plr_checkpoint.py` is installed or updated.
- Under `/home/mks/scripts/plr/`, hlab installs or updates `plr.sh`,
  `generate_recovery.py`, `plr_checkpoint.py` and
  `plr-hardening-runtime.json`.
- The installer can normalize the owner, group and write permissions of
  `/home/mks/scripts/plr/` and create
  `/home/mks/printer_data/gcodes/.plr/` if missing.

On 1.8.2, 2.1.1 and 2.1.3, the installer requires the reviewed vendor source and the
existing `POWER_LOSS_RESUME` command to point to
`bash /home/mks/scripts/plr/plr.sh`. It keeps that configuration command in
place. During subsequent printing and recovery, the runtime can update
`/home/mks/scripts/plr/plr_checkpoint.json`, the legacy `plr_record` in the same
directory and `/home/mks/printer_data/gcodes/.plr/plr.gcode`.
[Power-loss recovery failure analysis](https://github.com/timo-quinn/qidi-plus4-firmware/blob/main/docs/fixes/PLR-TIMER-TOO-CLOSE.md).

### System log limits and cleanup

A full RAM-backed `/var/log` can prevent new system and kernel messages from
being recorded. hlab enables this fix when `/var/log` is at most 128 MiB and
`/var/log.hdd/journal` exists. The journald policy caps persistent usage at
16 MiB and runtime usage at 8 MiB and sets a seven-day retention limit. A
one-minute cleanup timer also vacuums archived journals. The rsyslog filter
suppresses the known QIDI recovery-page message in the system logs while the
screen client continues to write its own rotating `qidi.log`.

**Files changed**

- `/etc/systemd/journald.conf.d/zz-qidi-log-limits.conf` sets the journal policy.
- `/etc/rsyslog.d/00-hlab-screen-noise.conf` installs the screen-message filter.
- `/etc/systemd/system/qidi-journal-archive-cleanup.service` and
  `/etc/systemd/system/qidi-journal-archive-cleanup.timer` schedule cleanup.
- `/usr/local/lib/hlab/log_limits.py` trims `syslog`, `daemon.log`,
  `kern.log`, `messages`, `debug`, `user.log` and their `.1` rotations
  under both `/var/log/` and `/var/log.hdd/`. A file over 1 MiB keeps the
  newest complete lines within 512 KiB, preserving its inode, owner and mode.
  Cleanup also expires archived journals in both locations.

The first cleanup runs during apply to recover space. Log lines written during
truncation can be lost. Preserve important logs beforehand because rollback
restores the logging policy and timer, while expired log contents are gone.

### Recovery-screen loop restart

On 1.8.2, 2.1.1 and 2.1.3, hlab checks
`/home/mks/printer_data/logs/qidi.log` for a fresh burst of at least 50
consecutive page 56 entries spanning one second or less. If
`makerbase-client.service` is already active, the plan adds a restart of that
client after Klipper is ready and idle. Within 30 seconds, the client must
produce fresh output and remain stable for three seconds.

**Files changed** — This action reads `qidi.log` and restarts the screen
service. It edits no screen configuration or recovery marker and starts no
print. The [system log fix](#system-log-limits-and-cleanup) handles duplicate
messages independently.

### Box tool-change status shim

On 1.8.2, QIDI's status adapter can fail with
`'ToolChange' object has no attribute 'is_tool_change'`. The shim supplies
that read-only property when missing, taking its value from the saved flag
maintained by QIDI's `TOOL_CHANGE_START` and `TOOL_CHANGE_END` handlers.
With no active Box, the shim waits for a Klipper start with Box configuration.
On 2.1.1 and 2.1.3, hlab keeps any existing shim because the rewritten controller's
continued need for it is unproven.

**Files changed on 1.8.2**

- `/home/mks/klipper/klippy/extras/box_status_compat.py` is installed or updated.
- `/home/mks/printer_data/config/printer.cfg` gets `[box_status_compat]` if the
  section is missing from the active configuration.

## Optional fixes

### Box motion-sensor polling

`--box-motion-polling` bypasses the stock PB0 interrupt path, where the
configured debounce interval is stored but never enforced. An interrupt storm
can starve the Box MCU's watchdog task. Polling keeps the motion sensor enabled
and avoids that interrupt path. The IRQ configuration remains present in 2.1.1 and 2.1.3.
The watchdog failure was observed on earlier firmware. [Watchdog investigation](https://github.com/timo-quinn/qidi-plus4-firmware/blob/main/docs/fixes/QIDI-BOX-WATCHDOG-RESET.md).

**Files changed** — The active configuration files containing the reviewed
`[filament_motion_sensor box_motion_sensor]` sections, including numbered
variants, and any existing `/home/mks/cfg_with_1` through
`/home/mks/cfg_with_4` Box templates. hlab sets `use_irq: False` and
removes `debounce_us`. The option requires at least one supported active
sensor. It verifies the loaded setting after restart and leaves MCU firmware
untouched.

### Remove runout-flag delays

`--trim-runout-waits` removes the `G4 P100` from the reviewed `PRINT_START`
loop that clears 16 saved runout flags. This removes 16 programmed 100 ms
dwells, totaling 1.6 seconds. The 16 synchronous `SAVE_VARIABLE` calls and
other waits remain in place. A missing or unfamiliar loop is skipped with a
note, and an already-trimmed loop is left as it is.

**Files changed** — The active file containing the recognized
`[gcode_macro PRINT_START]` block. The file can be `gcode_macro.cfg` or another
file in the include graph. QIDI's reset templates are outside this edit.
Keep the same change in your managed configuration if you use one.

### Persistent USB event log

`--usb-event-log` records USB device add and remove events across reboots so
they can be correlated with controller failures. The udev sender queues events
on a root-only socket. A separate writer flushes each record to disk and
reports ready only after its first record is persisted. Records include the
kernel port, vendor and product IDs, boot UUID, Unix time and monotonic time.
USB serial numbers are omitted.

**Files changed**

- `/etc/udev/rules.d/99-hlab-usb-events.rules`
- `/etc/systemd/system/hlab-usb-events.socket`
- `/etc/systemd/system/hlab-usb-events.service`
- `/usr/local/lib/hlab/usb_events.py`

The writer maintains `events.jsonl` and `events.jsonl.1` in
`/var/lib/hlab-usb-events/`, at most 256 KiB each. Klippee CLI 2026.11.23 or
later includes these files in diagnostics. A missing event is inconclusive
because the queue can overflow or the host can lose power first. Rollback
retains the collected records.

### Faster tilt and mesh moves

`--fast-probing` changes reviewed `speed` values of 150 or 200 mm/s to
300 mm/s in `[z_tilt]` and `[bed_mesh]`. This speeds up travel between
points and the Beacon scan when it uses the mesh speed. Positions, probe
sample counts and acceleration are preserved. Other custom speeds are skipped
with a note.

**Files changed** — The files in the active include graph that define the
matching `[z_tilt]` and `[bed_mesh]` settings. hlab checks the loaded speeds
after restart. Verify repeatability and mesh quality on the target printer
before relying on the faster settings.

### Faster durable variable saves

`--fast-variable-saves` avoids rewriting the saved-variable file when a value
is already present and unchanged. For changed values, the extension writes to
a unique sibling file, flushes it to disk, replaces the original atomically,
and flushes the directory. It preserves the saved file's owner, permissions
and QIDI's value format. Unsupported input falls back to the vendor handler.
A write failure is reported without trying the vendor's truncating writer.

**Files changed**

- `/home/mks/klipper/klippy/extras/save_variables_fast.py` is installed or updated.
- `/home/mks/printer_data/config/printer.cfg` gets `[save_variables_fast]` if
  the section is missing from the active configuration.

The fix requires `[save_variables]` and matching fingerprints for the reviewed
vendor files. On 1.8.2, 2.1.1 and 2.1.3 it also hooks direct saves when the Box module
is loaded. On 1.6.0, the `legacy-1.6.0` profile optimizes `SAVE_VARIABLE`
and leaves the separate `save_variable(section, option, value)` helper in
place. Installing or rolling back leaves the saved-variable data file alone.

### Timed Box drying

`--box-drying` adds drying commands for use while the printer is idle. It
requires an active Box heater and valid vendor drying limits in
`/home/mks/printer_data/config/officiall_filas_list.cfg`. Each Box has its
own timer. Every two seconds the extension checks occupied slots against the
lowest applicable filament limit, capped at 65 °C. A cycle stops if a limit
falls below the target or the relevant filament or humidity data becomes
unavailable. Installation leaves all drying cycles inactive.

**Files changed**

- `/home/mks/klipper/klippy/extras/box_drying.py` is installed or updated.
- `/home/mks/printer_data/config/printer.cfg` gets `[box_drying]` if the section
  is missing from the active configuration. The vendor filament file is read only.

For example, from the printer console:

```text
KLIPPEE_BOX_DRY BOX=1 TEMP=45 HOURS=4 HUMIDITY=20
KLIPPEE_BOX_DRY_STOP BOX=1
```

`HOURS` accepts fractional values up to 48. Zero means untimed. With a
`HUMIDITY` target, heat pauses at or below that reading and resumes five
percentage points above it. Printing, restarting Klipper and
`TURN_OFF_HEATERS` cancel managed cycles. Changing the target through another
controller ends the managed cycle without overriding the new target. Use the
stop command to cancel a humidity-paused cycle, when its heater target is
already zero. [Box heater refresh review](../research/plus4-box-heater-refresh.md).

If a configuration manager controls your printer, keep the added sections and
selected configuration changes in its source of truth. After Box maintenance,
supervise the first Box print start. Test USB logging only while idle.

The runout-delay, USB logging, probing and drying options draw on
[Plus4-Grease](https://github.com/JarvisAKF/Plus4-Grease).

## Homing timeouts and recovery-screen loops

`Communication timeout during homing` means a homing communication deadline was
missed. It does not identify the failed controller or establish a USB fault by
itself. Compare the nearby controller statistics, host load and logs before
changing probe timeouts or replacing hardware. A printer returning to ready
also does not prove that the interrupted homing operation succeeded.

The recovery-screen and checkpoint-startup fixes were added in
[9cffc01](https://github.com/cl-tim/hlab/commit/9cffc01a2540cfb5c1c0447efc9bb18cc1fcfdfa).
Update an older hlab binary before checking or applying them. See
[installation and source builds](../getting-started.md#install).
The checkpoint and screen-recovery workflow below applies to stock 1.8.2, 2.1.1 and 2.1.3.
Stock 1.6.0 supports the applicable system log limits and optional persistent USB logging.

### Preserve and inspect evidence

Before restarting services or applying log cleanup, retain recent printer logs
privately. The maintenance transaction backs up configuration and installed
files; it does not preserve every log that retention cleanup may expire.

In the printer's SSH session, these read-only commands inspect the relevant
signals without loading entire large logs:

```sh
df -h /var/log
sudo dmesg | tail -50
tail -n 2000 /home/mks/printer_data/logs/klippy.log | grep -E 'Communication timeout during homing|PLR checkpoint .*failed|CheckpointError'
tail -n 500 /home/mks/printer_data/logs/moonraker.log | grep -a 'EVENT LOOP BLOCKED'
tail -n 200 /home/mks/printer_data/logs/qidi.log | grep -a 'page_to : page_id = 56'
```

Look for these patterns together:

| Evidence | Interpretation |
| --- | --- |
| Many recovery-page transitions per second in `qidi.log`, alongside repeated screen messages in `syslog` and `daemon.log` | The screen client may be stuck in its recovery-page loop and adding host load. |
| A full `/var/log` and journald `No space left on device` messages | The small ramlog filesystem is exhausted; kernel history may already have been overwritten by the error flood. |
| Moonraker `EVENT LOOP BLOCKED` near startup | Moonraker was delayed; correlate this with Klipper timing rather than treating it as proof of an MCU disconnect. |
| `checkpoint heaters.extruder is outside 150..400` during cold startup | An older checkpoint runtime treated the cold target as an error instead of deferring recovery snapshots. |
| `checkpoint writer did not flush` on a later print | An older runtime can retain an earlier writer error across prints; this message alone does not prove a new storage timeout. |

An absence of recorded USB disconnects is inconclusive when logging was full or
the persistent recorder was not active. Preserve controller retransmit and
invalid-byte counters around the failure where available. Checkpoints remain
non-resumable during cold startup; a saved recovery-screen flag is not proof
that a valid checkpoint exists.

### Apply and verify

Exit SSH and run the following **on your computer**, substituting the printer's
address. The existing ready/idle, heater-target and backup checks still apply:

```sh
./hlab printer firmware fixes --target 192.168.1.50 --usb-event-log --check
./hlab printer firmware fixes --target 192.168.1.50 --usb-event-log -y -o json
./hlab printer firmware fixes --target 192.168.1.50 --usb-event-log --check -o json
```

For a saved printer, its name can replace `--target 192.168.1.50`.
Keep the same optional fix flags on the follow-up check. A successful apply
reports `applied` or `unchanged` with `startup_verified: true`; a subsequent check
should have an empty `changes` list. Check mode itself does not restart or verify
startup, so its `startup_verified: false` is expected.

After installation, inspect `/var/log` space again and confirm the rapid screen
messages have stopped. On the supported ramlog layout, the cleanup timer should
be active. With USB logging requested, both its socket and writer should be
active. From SSH:

```sh
df -h /var/log
systemctl is-active qidi-journal-archive-cleanup.timer
systemctl is-active hlab-usb-events.socket hlab-usb-events.service
```

Startup verification checks controllers and loaded fixes without running homing,
heating or a print. Follow with supervised homing and print startup. If the
timeout recurs, preserve the new logs and USB evidence for further diagnosis;
the log and checkpoint fixes do not establish that every timing or hardware
cause has been removed.

If activation fails, use the returned transaction's
[rollback command](#undo-fixes). Retain the failure receipt and backup rather
than retrying the same installation or manually starting Klipper over a partial
transaction. Rollback checks startup before a new plan is applied.

## Undo fixes

### Find the backup

Keep the output from the apply. In JSON, `backup` is the transaction directory
on the printer at `/var/lib/hlab/qidi-fixes/<transaction-id>`.
`local_backup` is the verified copy of `recovery.tar.gz` on your computer,
under `backups/qidi-fixes/<transaction-id>/` in `PLAB_HOME` or the default
Printerlab data directory. `backup_sha256` is the archive digest. In table
output, use the recovery path on the main result row. An `unchanged` apply
creates no new transaction, so keep the receipt from the apply you want to undo.

The archive contains a `manifest.json` and copies of the original files under
`files/`, organized by their printer paths. The live transaction manifest also
records service state and references the PLR installer's separate backup under
`/home/mks/scripts/plr/backups/`, which records PLR file and directory changes.
To list the archived paths, run `tar -tzf "path/to/recovery.tar.gz"` on your
computer. Keep the backups private because they contain printer configuration.

### Roll back the transaction

1. Use the same printer and connection settings as the apply. If Klipper is
   running, make sure it is ready and idle with all heater targets at zero.
   If an activation failure left Klipper stopped, leave it stopped for rollback.
2. Replace `TRANSACTION` below with the exact directory from the `backup` field.
   Use the remote directory without appending `recovery.tar.gz`. Run the command
   from your computer and omit `--check` and all optional fix flags.

   ```powershell
   hlab printer firmware fixes --target printer.local --rollback /var/lib/hlab/qidi-fixes/TRANSACTION -y -o json
   ```

3. Confirm `status: rolled_back` and `startup_verified: true`. If you copied
   configuration changes into a separate configuration manager, undo those
   changes there too so a later sync does not reapply them.

Rollback undoes the whole transaction. To undo several runs that touched the
same files, start with the newest one. Running `fixes` again with fewer flags
leaves earlier optional fixes installed.

Rollback restores original file contents, ownership and modes, removes files
created by the transaction, and restores the recorded journal timer and USB
logger service policies. It restarts Klipper and verifies controller readiness.
Collected USB evidence stays on the printer. Log history already expired by
journal vacuuming or plain-log trimming cannot be recovered from the archive.
Preserve logs before applying if you need that history.

Rollback refuses a changed firmware version, a corrupt archive, or changes to
tracked files after a successful apply. If the PLR installer created the
`.plr` directory, it must still be empty for automatic rollback. Keep the
receipt and backups and compare the current files with the archived copies if
rollback refuses. Use the desktop archive to inspect or recover individual
originals when the on-printer transaction is unavailable. The rollback command
uses the on-printer transaction and PLR backup for the full restore.

Run a fresh `--check` after firmware updates to see which fixes need applying
again. Firmware updates and fixes share a lock.

References: [Plus4-Grease](https://github.com/JarvisAKF/Plus4-Grease)
(reference for runout-delay removal, persistent USB logging, probing speeds and Box drying),
[2.1.1 live findings](https://github.com/timo-quinn/qidi-plus4-firmware/blob/main/docs/firmware/FIRMWARE-2.1.1-LIVE-REVIEW.md),
[PLR repair](https://github.com/timo-quinn/qidi-plus4-firmware/blob/main/docs/fixes/PLR-TIMER-TOO-CLOSE.md),
[clock guard](https://github.com/timo-quinn/qidi-plus4-firmware/blob/main/docs/fixes/QIDI-BOX-OUTPUT-CLOCK-GUARD.md),
[log limits](https://github.com/timo-quinn/qidi-plus4-firmware/blob/main/docs/fixes/INSTALL-LOG-AND-BOX-FIXES.md).
