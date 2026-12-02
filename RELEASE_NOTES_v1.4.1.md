ZZZ Wallpaper Companion 1.4.1 changes how the game station reads the keyboard, so antivirus software stops mistaking the companion for malware.

- **Antivirus false positive:** Windows Defender and some other antivirus apps flagged 1.4.0 as `Trojan:Win32/Pomal!rfn`. The companion is not malware. To read game keys, 1.4.0 used a system-wide keyboard hook, and antivirus apps treat that as a sign of a keylogger. 1.4.1 uses Windows Raw Input instead, and only while you are playing.
- **What the keyboard does now:** Nothing listens until a game is playing. While a game has the keys, the companion reads only the game keys and Pause/Break, and other apps don't act on them. Every other key, and any key pressed with Ctrl, Alt, Shift or the Windows key, works as normal. Keys typed by on-screen keyboards are ignored.
- **If Windows says "This app can't run on your PC":** you downloaded the ARM version. Download **windows-amd64**.

Download **windows-amd64** for most Intel/AMD Windows PCs, or **windows-arm64** for ARM Windows devices (Surface Pro X, Snapdragon laptops). Quit the existing companion before running the new executable. Your settings are kept.

The default port is **8765**. If you change it, use the same port in the wallpaper settings and restart the companion.

The update manifest includes SHA-256 checksums for both executables. Protocol version 2 remains supported.
