"""Keeps this PC and/or an adb-connected phone awake during a test run.

  python research/lab/android/keepawake.py            # both
  python research/lab/android/keepawake.py --pc       # only this PC
  python research/lab/android/keepawake.py --phone    # only the phone
  options: --minutes N (stop after N minutes; default: until stopped), --serial S (adb device)

Stop it with Ctrl+C, by ending the process, or by creating the stop file it prints
(`touch <file>`), for example just before a "screen locked" phase.

- PC (Windows): SetThreadExecutionState keeps the system and the display awake while this runs;
  Windows drops the request when the process ends.
- Phone: a Shift key press every 15 s counts as user activity, so the screen stays on and unlocked.
  Raising `screen_off_timeout` does nothing on the S25 (a work-profile policy caps it at 5 min), and
  KEYCODE_WAKEUP isn't user activity. Once the phone has locked, the key only lights the lock screen:
  start this while the phone is unlocked. Nothing on the phone is changed, so there is nothing to undo.
"""
import argparse
import ctypes
import os
import subprocess
import sys
import tempfile
import time

ES_CONTINUOUS, ES_SYSTEM_REQUIRED, ES_DISPLAY_REQUIRED = 0x80000000, 0x00000001, 0x00000002
PHONE_EVERY = 15


def pc_awake(on):
    if sys.platform != 'win32':
        return
    flags = ES_CONTINUOUS | (ES_SYSTEM_REQUIRED | ES_DISPLAY_REQUIRED if on else 0)
    ctypes.windll.kernel32.SetThreadExecutionState(flags)


def phone_tap(serial):
    cmd = ['adb'] + (['-s', serial] if serial else []) + ['shell', 'input', 'keyevent', 'KEYCODE_SHIFT_LEFT']
    try:
        return subprocess.run(cmd, capture_output=True, timeout=10).returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument('--pc', action='store_true')
    ap.add_argument('--phone', action='store_true')
    ap.add_argument('--minutes', type=float, default=0)
    ap.add_argument('--serial')
    a = ap.parse_args()
    pc, phone = (a.pc, a.phone) if (a.pc or a.phone) else (True, True)
    stop = os.path.join(tempfile.gettempdir(), 'keepawake.stop')
    if os.path.exists(stop):
        os.remove(stop)
    end = time.monotonic() + a.minutes * 60 if a.minutes else None
    print(f'keeping awake: {"PC " if pc else ""}{"phone" if phone else ""}; stop file: {stop}', flush=True)
    if pc:
        pc_awake(True)
    failing = False
    try:
        while not os.path.exists(stop) and (end is None or time.monotonic() < end):
            if phone:
                ok = phone_tap(a.serial)
                if ok == failing:  # report only changes
                    print('phone: ' + ('reachable again' if ok else 'adb failed (disconnected?), retrying'), flush=True)
                    failing = not ok
            time.sleep(PHONE_EVERY)
    except KeyboardInterrupt:
        pass
    finally:
        if pc:
            pc_awake(False)
        if os.path.exists(stop):
            os.remove(stop)
    print('stopped', flush=True)


if __name__ == '__main__':
    main()
