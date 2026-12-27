//! The window's size between runs. (Wayland never tells an app where its window is, nor lets it
//! choose: the compositor places it.)

use serde::{Deserialize, Serialize};
use std::{fs, path::PathBuf};

use crate::stremio_app::constants::{WINDOW_MIN_HEIGHT, WINDOW_MIN_WIDTH};

#[derive(Serialize, Deserialize, Debug, Clone, Copy, PartialEq)]
pub struct WindowSettings {
    pub width: i32,
    pub height: i32,
    pub maximized: bool,
}

impl Default for WindowSettings {
    fn default() -> Self {
        Self { width: 1280, height: 760, maximized: false }
    }
}

/// The app's own data: this file and the web view's storage (the engine's is api_key.rs' folder).
pub fn data_dir() -> Option<PathBuf> {
    Some(dirs::data_local_dir()?.join("stremio-turbo"))
}

fn file() -> Option<PathBuf> {
    Some(data_dir()?.join("window.json"))
}

impl WindowSettings {
    fn parse(json: &str) -> Option<Self> {
        let mut settings: Self = serde_json::from_str(json).ok()?;
        settings.width = settings.width.max(WINDOW_MIN_WIDTH);
        settings.height = settings.height.max(WINDOW_MIN_HEIGHT);
        Some(settings)
    }
    pub fn load() -> Self {
        file()
            .and_then(|file| fs::read_to_string(file).ok())
            .and_then(|json| Self::parse(&json))
            .unwrap_or_default()
    }
    pub fn save(&self) {
        let saved = file().ok_or(std::io::ErrorKind::NotFound.into()).and_then(|file| {
            fs::create_dir_all(file.parent().unwrap())?;
            fs::write(file, serde_json::to_string(self)?)
        });
        if let Err(error) = saved {
            eprintln!("Cannot save window settings: {error}");
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn restores_what_it_saved_but_never_smaller_than_the_minimum() {
        let settings = WindowSettings { width: 1600, height: 900, maximized: true };
        assert_eq!(WindowSettings::parse(&serde_json::to_string(&settings).unwrap()), Some(settings));
        let small = WindowSettings::parse(r#"{"width":10,"height":10,"maximized":false}"#).unwrap();
        assert_eq!((small.width, small.height), (WINDOW_MIN_WIDTH, WINDOW_MIN_HEIGHT));
        assert_eq!(WindowSettings::parse("not json"), None);
    }
}
