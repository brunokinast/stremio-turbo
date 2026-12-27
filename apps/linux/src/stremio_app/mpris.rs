//! The desktop's media controls (MPRIS): media keys, headset buttons and the controls GNOME and KDE
//! show in their panels and on the lock screen, which reach the app only this way. The UI gives the
//! title (media.metadata) and takes the buttons (media-key), as it does from Windows' media keys.

use gtk4::{
    gio::{self, prelude::*},
    glib::{variant::ObjectPath, Variant, VariantDict},
};
use std::{
    cell::{Cell, RefCell},
    rc::Rc,
};

use super::stremio_player::Facts;

const NAME: &str = "org.mpris.MediaPlayer2.stremio-turbo";
const PATH: &str = "/org/mpris/MediaPlayer2";
const PLAYER: &str = "org.mpris.MediaPlayer2.Player";
const TRACK: &str = "/br/com/kinast/stremioturbo/video";
const MICROSECONDS: f64 = 1_000_000.0;
const INTERFACES: &str = r#"<node>
  <interface name="org.mpris.MediaPlayer2">
    <method name="Raise"/>
    <method name="Quit"/>
    <property name="CanQuit" type="b" access="read"/>
    <property name="CanRaise" type="b" access="read"/>
    <property name="HasTrackList" type="b" access="read"/>
    <property name="Identity" type="s" access="read"/>
    <property name="DesktopEntry" type="s" access="read"/>
    <property name="SupportedUriSchemes" type="as" access="read"/>
    <property name="SupportedMimeTypes" type="as" access="read"/>
  </interface>
  <interface name="org.mpris.MediaPlayer2.Player">
    <method name="Next"/>
    <method name="Previous"/>
    <method name="Pause"/>
    <method name="PlayPause"/>
    <method name="Stop"/>
    <method name="Play"/>
    <method name="Seek"><arg direction="in" name="Offset" type="x"/></method>
    <method name="SetPosition"><arg direction="in" name="TrackId" type="o"/><arg direction="in" name="Position" type="x"/></method>
    <method name="OpenUri"><arg direction="in" name="Uri" type="s"/></method>
    <signal name="Seeked"><arg name="Position" type="x"/></signal>
    <property name="PlaybackStatus" type="s" access="read"/>
    <property name="Rate" type="d" access="read"/>
    <property name="Metadata" type="a{sv}" access="read"/>
    <property name="Volume" type="d" access="read"/>
    <property name="Position" type="x" access="read"/>
    <property name="MinimumRate" type="d" access="read"/>
    <property name="MaximumRate" type="d" access="read"/>
    <property name="CanGoNext" type="b" access="read"/>
    <property name="CanGoPrevious" type="b" access="read"/>
    <property name="CanPlay" type="b" access="read"/>
    <property name="CanPause" type="b" access="read"/>
    <property name="CanSeek" type="b" access="read"/>
    <property name="CanControl" type="b" access="read"/>
  </interface>
</node>"#;

pub enum Action {
    Raise,
    Quit,
    /// A media-key action, for the UI.
    Key(&'static str),
    /// Seconds from the start.
    Seek(f64),
}

#[derive(Clone, Default, PartialEq)]
pub struct Metadata {
    pub title: String,
    pub artist: Option<String>,
    pub art_url: Option<String>,
}

struct Shared {
    facts: Cell<Facts>,
    metadata: RefCell<Metadata>,
    desktop_entry: String,
    act: Box<dyn Fn(Action)>,
    /// Seconds.
    position: Box<dyn Fn() -> f64>,
}

pub struct Mpris {
    shared: Rc<Shared>,
    connection: Option<gio::DBusConnection>,
    /// Held while a video is loaded: the desktop shows controls for as long.
    name: RefCell<Option<gio::OwnerId>>,
}

impl Mpris {
    pub fn new(
        app: &gio::Application,
        act: impl Fn(Action) + 'static,
        position: impl Fn() -> f64 + 'static,
    ) -> Self {
        let shared = Rc::new(Shared {
            facts: Cell::default(),
            metadata: RefCell::default(),
            desktop_entry: app.application_id().unwrap_or_default().into(),
            act: Box::new(act),
            position: Box::new(position),
        });
        let connection = app.dbus_connection();
        if let Some(connection) = &connection {
            let node = gio::DBusNodeInfo::for_xml(INTERFACES).expect("the MPRIS interfaces are invalid");
            for interface in node.interfaces() {
                let (calls, reads) = (shared.clone(), shared.clone());
                let registered = connection
                    .register_object(PATH, interface)
                    .method_call(move |_, _, _, _, method, arguments, invocation| {
                        calls.call(method, &arguments);
                        invocation.return_value(None);
                    })
                    .property(move |_, _, _, _, name| reads.property(name))
                    .build();
                if let Err(error) = registered {
                    eprintln!("media controls: {error}");
                }
            }
        }
        Self { shared, connection, name: RefCell::default() }
    }

    pub fn set_facts(&self, facts: Facts) {
        self.shared.facts.set(facts);
        let mut name = self.name.borrow_mut();
        match (&self.connection, facts.loaded) {
            (Some(connection), true) if name.is_none() => {
                *name = Some(gio::bus_own_name_on_connection(
                    connection,
                    NAME,
                    gio::BusNameOwnerFlags::NONE,
                    |_, _| {},
                    |_, _| {},
                ));
            }
            (_, false) => {
                if let Some(name) = name.take() {
                    gio::bus_unown_name(name);
                }
            }
            _ => {}
        }
        drop(name);
        self.changed(&["PlaybackStatus", "Metadata"]);
    }

    pub fn set_metadata(&self, metadata: Metadata) {
        if self.shared.metadata.replace(metadata.clone()) != metadata {
            self.changed(&["Metadata"]);
        }
    }

    fn changed(&self, properties: &[&str]) {
        let Some(connection) = &self.connection else { return };
        let values = VariantDict::new(None);
        for name in properties {
            values.insert_value(name, &self.shared.property(name));
        }
        connection
            .emit_signal(
                None,
                PATH,
                "org.freedesktop.DBus.Properties",
                "PropertiesChanged",
                Some(&(PLAYER, values.end(), Vec::<String>::new()).to_variant()),
            )
            .ok();
    }
}

impl Shared {
    fn call(&self, method: &str, arguments: &Variant) {
        let duration = self.facts.get().duration;
        let act = match method {
            "Raise" => Action::Raise,
            "Quit" => Action::Quit,
            "PlayPause" => Action::Key("play-pause"),
            "Play" => Action::Key("play"),
            "Pause" | "Stop" => Action::Key("pause"),
            "Next" => Action::Key("next-track"),
            "Previous" => Action::Key("previous-track"),
            "Seek" => match arguments.get::<(i64,)>() {
                Some((offset,)) => {
                    Action::Seek(((self.position)() + offset as f64 / MICROSECONDS).clamp(0.0, duration))
                }
                None => return,
            },
            // One for another track, or past the end, is an old one: ignored, says the specification.
            "SetPosition" => match arguments.get::<(ObjectPath, i64)>() {
                Some((track, position))
                    if track.as_str() == TRACK
                        && (0.0..=duration).contains(&(position as f64 / MICROSECONDS)) =>
                {
                    Action::Seek(position as f64 / MICROSECONDS)
                }
                _ => return,
            },
            _ => return,
        };
        (self.act)(act);
    }

    fn property(&self, name: &str) -> Variant {
        let facts = self.facts.get();
        match name {
            "Identity" => "Stremio Turbo".to_variant(),
            "DesktopEntry" => self.desktop_entry.to_variant(),
            "SupportedUriSchemes" | "SupportedMimeTypes" => Vec::<String>::new().to_variant(),
            "CanQuit" | "CanRaise" | "CanControl" => true.to_variant(),
            "CanPlay" | "CanPause" | "CanGoNext" => facts.loaded.to_variant(),
            "CanSeek" => (facts.duration > 0.0).to_variant(),
            // HasTrackList; the UI has no previous video.
            "HasTrackList" | "CanGoPrevious" => false.to_variant(),
            "Rate" | "MinimumRate" | "MaximumRate" | "Volume" => 1.0.to_variant(),
            "Position" => (((self.position)() * MICROSECONDS) as i64).to_variant(),
            "PlaybackStatus" => match facts {
                Facts { loaded: false, .. } => "Stopped",
                Facts { paused: true, .. } => "Paused",
                _ => "Playing",
            }
            .to_variant(),
            _ => self.metadata.borrow().to_variant(facts.duration),
        }
    }
}

impl Metadata {
    fn to_variant(&self, duration: f64) -> Variant {
        let values = VariantDict::new(None);
        values.insert_value("mpris:trackid", &ObjectPath::try_from(TRACK).unwrap().to_variant());
        values.insert("xesam:title", self.title.as_str());
        if duration > 0.0 {
            values.insert("mpris:length", (duration * MICROSECONDS) as i64);
        }
        if let Some(artist) = &self.artist {
            values.insert("xesam:artist", vec![artist.as_str()]);
        }
        if let Some(url) = &self.art_url {
            values.insert("mpris:artUrl", url.as_str());
        }
        values.end()
    }
}

impl From<&serde_json::Value> for Metadata {
    /// media.metadata's argument.
    fn from(value: &serde_json::Value) -> Self {
        let text = |name: &str| value[name].as_str().filter(|text| !text.is_empty()).map(str::to_string);
        Self {
            title: text("title").unwrap_or_default(),
            artist: text("artist"),
            art_url: text("artUrl").filter(|url| url.starts_with("http")),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn shared(actions: &Rc<RefCell<Vec<String>>>) -> Shared {
        let actions = actions.clone();
        Shared {
            facts: Cell::new(Facts { loaded: true, paused: false, duration: 100.0 }),
            metadata: RefCell::new(Metadata::from(&json!({ "title": "Episode", "artist": "Show", "artUrl": null }))),
            desktop_entry: "app".into(),
            act: Box::new(move |action| {
                actions.borrow_mut().push(match action {
                    Action::Key(key) => key.to_string(),
                    Action::Seek(to) => format!("seek {to}"),
                    Action::Raise => "raise".to_string(),
                    Action::Quit => "quit".to_string(),
                })
            }),
            position: Box::new(|| 95.0),
        }
    }

    #[test]
    fn buttons_and_seeks_reach_the_app() {
        let actions = Rc::default();
        let shared = shared(&actions);
        let track = |path: &str| ObjectPath::try_from(path).unwrap();
        shared.call("PlayPause", &().to_variant());
        shared.call("Seek", &(10_000_000i64,).to_variant());
        shared.call("Seek", &(-5_000_000i64,).to_variant());
        shared.call("SetPosition", &(track(TRACK), 42_000_000i64).to_variant());
        shared.call("SetPosition", &(track(TRACK), 101_000_000i64).to_variant());
        shared.call("SetPosition", &(track("/other"), 1_000_000i64).to_variant());
        assert_eq!(*actions.borrow(), ["play-pause", "seek 100", "seek 90", "seek 42"]);
    }

    // The desktop drops a player whose property has the wrong type.
    #[test]
    fn every_declared_property_has_its_type() {
        let shared = shared(&Rc::default());
        let declared = INTERFACES.lines().filter_map(|line| line.trim().strip_prefix("<property name=\""));
        for property in declared {
            let mut parts = property.split('"');
            let (name, signature) = (parts.next().unwrap(), parts.nth(1).unwrap());
            assert_eq!(shared.property(name).type_().as_str(), signature, "{name}");
        }
        let metadata = VariantDict::new(Some(&shared.property("Metadata")));
        assert_eq!(metadata.lookup::<String>("xesam:title").unwrap().as_deref(), Some("Episode"));
        assert_eq!(metadata.lookup::<i64>("mpris:length").unwrap(), Some(100_000_000));
        assert!(!metadata.contains("mpris:artUrl"));
    }
}
