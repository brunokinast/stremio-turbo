//! play-external: VLC, or the desktop's player for a playlist.

use gtk4::gio::{self, prelude::*};
use std::fs;
use turbo_shared::external_player::{parse, Request};
use url::Url;

// The distribution's package, Flathub's, and the Snap.
const VLC_IDS: [&str; 3] = ["vlc.desktop", "org.videolan.VLC.desktop", "vlc_vlc.desktop"];

pub fn play(input: &str) -> Result<(), String> {
    match parse(input)? {
        Request::Vlc(url) => {
            let vlc = gio::AppInfo::all()
                .into_iter()
                .find(|app| app.id().is_some_and(|id| VLC_IDS.contains(&id.as_str())))
                .ok_or("VLC was not found on this computer. Install it and try again.")?;
            vlc.launch_uris(&[url.as_str()], gio::AppLaunchContext::NONE)
                .map_err(|error| format!("Cannot start VLC: {error}"))
        }
        Request::Playlist(url) => open_playlist(&url),
    }
}

fn open_playlist(url: &Url) -> Result<(), String> {
    let directory = dirs::download_dir().ok_or("Downloads directory is unavailable")?.join("Stremio");
    fs::create_dir_all(&directory).map_err(|_| "cannot create playlist directory")?;
    let path = directory.join("playlist.m3u");
    fs::write(&path, format!("#EXTM3U\n#EXTINF:0\n{url}")).map_err(|_| "cannot save M3U playlist")?;
    gio::AppInfo::launch_default_for_uri(&gio::File::for_path(&path).uri(), gio::AppLaunchContext::NONE)
        .map_err(|error| format!("Cannot open the playlist: {error}"))
}
