ZZZ Wallpaper Companion 1.4.2 is a security update. It limits what a website open in your browser can ask the companion to do.

- **Settings and games are off limits to websites:** The companion already answered only your own PC, but a website made for the purpose could still reach it through your browser. It could have changed the game keys or companion settings, or deleted removed games for good. Those requests are now refused.
- **Disguised addresses are refused:** A website can no longer pose as your own PC to read from the companion.
- **Companion pages can't be hidden inside a website** to trick you into clicking them.
- **Newer Go version:** The companion is now built with Go 1.26, which still gets security fixes.

Everything the wallpaper uses works as before, so you don't need to update the wallpaper.

Download **windows-amd64** for most Intel/AMD Windows PCs, or **windows-arm64** for ARM Windows devices (Surface Pro X, Snapdragon laptops). Quit the existing companion before running the new executable. Your settings are kept.

The default port is **8765**. If you change it, use the same port in the wallpaper settings and restart the companion.

The update manifest includes SHA-256 checksums for both executables. Protocol version 2 remains supported.
