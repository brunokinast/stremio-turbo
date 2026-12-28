//! What the UI asks to open in another player (play-external): a vlc: link, or an M3U playlist of
//! one stream. Only an HTTP(S) stream ever reaches a player; each app starts them its own way.

use base64::{engine::general_purpose::STANDARD as BASE64, Engine as _};
use url::Url;

const M3U_DATA_URI_PREFIX: &str = "data:application/octet-stream;charset=utf-8;base64,";

#[derive(Debug, PartialEq)]
pub enum Request {
    Vlc(Url),
    Playlist(Url),
}

pub fn parse(input: &str) -> Result<Request, &'static str> {
    if let Some(encoded) = input.strip_prefix(M3U_DATA_URI_PREFIX) {
        return parse_playlist(encoded).map(Request::Playlist);
    }
    let (scheme, rest) = input
        .split_once("://")
        .ok_or("unsupported external player")?;
    match scheme.to_ascii_lowercase().as_str() {
        "vlc" => stream_url(rest).map(Request::Vlc),
        _ => Err("unsupported external player"),
    }
}

fn parse_playlist(encoded: &str) -> Result<Url, &'static str> {
    let decoded = BASE64.decode(encoded).map_err(|_| "invalid playlist")?;
    let playlist = String::from_utf8(decoded).map_err(|_| "invalid playlist")?;
    let mut lines = playlist.lines();
    if lines.next() != Some("#EXTM3U") || lines.next() != Some("#EXTINF:0") {
        return Err("invalid playlist");
    }
    let url = lines.next().ok_or("invalid playlist")?;
    if lines.next().is_some() {
        return Err("invalid playlist");
    }
    stream_url(url)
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
        assert_eq!(
            parse(&format!("vlc://{}", STREAM_URL)),
            Ok(Request::Vlc(stream.clone()))
        );
        assert_eq!(
            parse(&data_uri(&format!("#EXTM3U\n#EXTINF:0\n{}", STREAM_URL))),
            Ok(Request::Playlist(stream))
        );
    }

    #[test]
    fn rejects_unsafe_values() {
        for input in [
            "",
            "calc",
            "file:///C:/Windows/System32/calc.exe",
            "file:///usr/bin/true",
            "mpv://https://example.com/video.mkv",
            "vlc://file:///C:/Windows/System32/calc.exe",
            "vlc://file:///etc/passwd",
            "vlc://https://example.com/video.mkv\n--script=attack.lua",
            "vlc://javascript:alert(1)",
            "potplayer://https://example.com/video.mkv",
            "iina://weblink?url=https%3A%2F%2Fexample.com%2Fvideo.mkv",
            &data_uri("#EXTM3U\n#EXTINF:0\nfile:///C:/Windows/System32/calc.exe"),
            &data_uri("#EXTM3U\n#EXTINF:0\nhttps://example.com/one\nhttps://example.com/two"),
            &data_uri("#EXTM3U\n#EXTINF:-1\nhttps://example.com/video.mkv"),
            "data:application/octet-stream;charset=utf-8;base64,not base64",
        ] {
            assert!(parse(input).is_err(), "{}", input);
        }
    }
}
