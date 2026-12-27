//! play-external: a vlc: link, or an M3U playlist for the desktop's player. The same checks as
//! apps/windows/src/stremio_app/external_player.rs: only an HTTP(S) stream ever reaches a player.

use base64::{engine::general_purpose::STANDARD as BASE64, Engine as _};
use gtk4::gio::{self, prelude::*};
use std::fs;
use url::Url;

const M3U_DATA_URI_PREFIX: &str = "data:application/octet-stream;charset=utf-8;base64,";
// The distribution's package, Flathub's, and the Snap.
const VLC_IDS: [&str; 3] = ["vlc.desktop", "org.videolan.VLC.desktop", "vlc_vlc.desktop"];

#[derive(Debug, PartialEq)]
enum Request {
    Vlc(Url),
    Playlist(Url),
}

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

fn parse(input: &str) -> Result<Request, &'static str> {
    if let Some(encoded) = input.strip_prefix(M3U_DATA_URI_PREFIX) {
        return parse_playlist(encoded).map(Request::Playlist);
    }
    match input.split_once("://") {
        Some((scheme, rest)) if scheme.eq_ignore_ascii_case("vlc") => stream_url(rest).map(Request::Vlc),
        _ => Err("unsupported external player"),
    }
}

fn parse_playlist(encoded: &str) -> Result<Url, &'static str> {
    const ERROR: &str = "invalid playlist";
    let decoded = BASE64.decode(encoded).map_err(|_| ERROR)?;
    let playlist = String::from_utf8(decoded).map_err(|_| ERROR)?;
    match playlist.lines().collect::<Vec<_>>()[..] {
        ["#EXTM3U", "#EXTINF:0", url] => stream_url(url),
        _ => Err(ERROR),
    }
}

fn stream_url(input: &str) -> Result<Url, &'static str> {
    const ERROR: &str = "stream URL must be absolute HTTP(S)";
    if input.bytes().any(|byte| byte.is_ascii_whitespace()) {
        return Err(ERROR);
    }
    let url = Url::parse(input).map_err(|_| ERROR)?;
    if !matches!(url.scheme(), "http" | "https") || url.host().is_none() {
        return Err(ERROR);
    }
    Ok(url)
}

fn open_playlist(url: &Url) -> Result<(), String> {
    let directory = dirs::download_dir().ok_or("Downloads directory is unavailable")?.join("Stremio");
    fs::create_dir_all(&directory).map_err(|_| "cannot create playlist directory")?;
    let path = directory.join("playlist.m3u");
    fs::write(&path, format!("#EXTM3U\n#EXTINF:0\n{url}")).map_err(|_| "cannot save M3U playlist")?;
    gio::AppInfo::launch_default_for_uri(&gio::File::for_path(&path).uri(), gio::AppLaunchContext::NONE)
        .map_err(|error| format!("Cannot open the playlist: {error}"))
}

#[cfg(test)]
mod tests {
    use super::*;

    const STREAM_URL: &str = "https://example.com/video.mkv?token=secret%2Bvalue";

    fn data_uri(playlist: &str) -> String {
        format!("{}{}", M3U_DATA_URI_PREFIX, BASE64.encode(playlist))
    }

    #[test]
    fn accepts_core_forms() {
        let stream = Url::parse(STREAM_URL).unwrap();
        assert_eq!(parse(&format!("vlc://{STREAM_URL}")), Ok(Request::Vlc(stream.clone())));
        assert_eq!(
            parse(&data_uri(&format!("#EXTM3U\n#EXTINF:0\n{STREAM_URL}"))),
            Ok(Request::Playlist(stream))
        );
    }

    #[test]
    fn rejects_unsafe_values() {
        for input in [
            "",
            "xdg-open",
            "file:///usr/bin/true",
            "mpv://https://example.com/video.mkv",
            "vlc://file:///etc/passwd",
            "vlc://https://example.com/video.mkv\n--script=attack.lua",
            "vlc://javascript:alert(1)",
            "iina://weblink?url=https%3A%2F%2Fexample.com%2Fvideo.mkv",
            &data_uri("#EXTM3U\n#EXTINF:0\nfile:///etc/passwd"),
            &data_uri("#EXTM3U\n#EXTINF:0\nhttps://example.com/one\nhttps://example.com/two"),
            &data_uri("#EXTM3U\n#EXTINF:-1\nhttps://example.com/video.mkv"),
            "data:application/octet-stream;charset=utf-8;base64,not base64",
        ] {
            assert!(parse(input).is_err(), "{input}");
        }
    }
}
