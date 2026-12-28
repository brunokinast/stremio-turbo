//! mpv, drawing on the backdrop under the web view (backdrop.rs), driven by the UI's mpv-* messages.
//! apps/windows' stremio_player/player.rs does the same for Windows.

use flume::{Receiver, Sender};
use libmpv2::{
    events::{Event, PropertyData},
    Format, Mpv, SetData,
};
use std::{
    collections::HashMap,
    convert::TryFrom,
    sync::{
        atomic::{AtomicU64, Ordering::Relaxed},
        Arc, Mutex,
    },
    thread,
    time::Duration,
};
use turbo_shared::{
    bridge::RPCResponse,
    contract, mpv_config,
    player::{
        messages::{
            CmdVal, InMsg, InMsgArgs, InMsgFn, PlayerEnded, PlayerEvent, PlayerProprChange, PlayerResponse,
            PropKey, PropVal,
        },
        subtitles::{create_subtitle_thread, SubtitleCommand, SubtitleWorkerRequest},
        video_ready::VideoReadyState,
    },
};

use crate::stremio_app::gpu;

/// The app's own observers (the UI's start at 1).
const APP_OBSERVER: u64 = 0;
/// How long mpv may take to close its video output. It needs a few hundredths of a second.
const STOP_TIMEOUT: Duration = Duration::from_secs(3);

struct ObserveProperty {
    name: String,
    format: Format,
}

enum Message {
    /// An mpv-* message of the UI, as it sent it.
    Ui(String),
    /// The video area's size.
    Resize(i32, i32),
    Seek(f64),
}

/// Seconds into the video, as mpv last said (an f64's bits).
type Position = Arc<AtomicU64>;

/// What the app itself needs to know: media controls and keeping the screen on.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Facts {
    pub loaded: bool,
    pub paused: bool,
    /// Seconds.
    pub duration: f64,
}

/// mpv's own calls wait for its core, which waits for the graphics driver: the app's main thread,
/// which these methods are for, makes none.
pub struct Player {
    messages: Sender<Message>,
    position: Position,
    mpv: Arc<Mpv>,
}

impl Player {
    /// `surface` is a `wl_surface *` that outlives the player, `gpu` the device number of the one
    /// the desktop draws with. The UI's messages (mpv-prop-change and the like) go to `to_ui`, the
    /// app's own facts to `facts`.
    pub fn new(
        surface: i64,
        gpu: Option<libc::dev_t>,
        to_ui: Sender<String>,
        facts: Sender<Facts>,
    ) -> Result<Self, String> {
        // mpv reads and writes numbers with a point, and refuses to start with any other locale;
        // GTK has set the user's.
        unsafe { libc::setlocale(libc::LC_NUMERIC, c"C".as_ptr()) };
        let mpv = Arc::new(create_mpv(surface, gpu.and_then(gpu::find)).map_err(|error| format!("{error}"))?);
        let client = || mpv.create_client(None).map_err(|error| format!("{error}"));
        let ready = Arc::new(Mutex::new(VideoReadyState::default()));
        let position = Position::default();
        let (observe, observe_receiver) = flume::unbounded();
        let (subtitles, subtitles_receiver) = flume::unbounded();
        create_subtitle_thread(client()?, subtitles_receiver);
        create_event_thread(client()?, observe_receiver, to_ui.clone(), facts, position.clone(), ready.clone());
        let (messages, receiver) = flume::unbounded();
        create_message_thread(mpv.clone(), receiver, observe, subtitles, to_ui, ready);
        Ok(Self { messages, position, mpv })
    }

    pub fn send(&self, message: String) {
        self.messages.send(Message::Ui(message)).ok();
    }

    pub fn resize(&self, width: i32, height: i32) {
        self.messages.send(Message::Resize(width, height)).ok();
    }

    pub fn seek(&self, seconds: f64) {
        self.messages.send(Message::Seek(seconds)).ok();
    }

    /// Seconds.
    pub fn position(&self) -> f64 {
        f64::from_bits(self.position.load(Relaxed))
    }

    /// Ends playback and waits until mpv has closed its video output, which draws over the window's
    /// Wayland connection: after this, the process can end. False if it's still open after
    /// STOP_TIMEOUT: the graphics driver hangs.
    pub fn stop(&self) -> bool {
        let mpv = self.mpv.clone();
        let (closed, wait) = flume::bounded(1);
        thread::spawn(move || {
            mpv.command("stop", &[]).ok();
            while mpv.get_property("vo-configured").unwrap_or(false) {
                thread::sleep(Duration::from_millis(10));
            }
            closed.send(()).ok();
        });
        wait.recv_timeout(STOP_TIMEOUT).is_ok()
    }
}

/// `gpu` is the desktop's, None if Vulkan doesn't have it.
fn create_mpv(surface: i64, gpu: Option<gpu::Gpu>) -> libmpv2::Result<Mpv> {
    Mpv::with_initializer(|initializer| {
        initializer.set_property("wid", surface)?;
        initializer.set_property("title", "Stremio")?;
        initializer.set_property("audio-client-name", "Stremio")?;
        initializer.set_property("terminal", "yes")?;
        initializer.set_property(
            "msg-level",
            if cfg!(debug_assertions) { "all=no,cplayer=debug" } else { "all=no" },
        )?;
        initializer.set_property("quiet", "yes")?;
        // hwdec, reconnects: shared by every app (apps/contract/player-defaults.json).
        for (name, value) in contract::player_init() {
            initializer.set_property(&name, value.as_str())?;
        }
        // gpu-next: libplacebo's, with modern HDR tone mapping and HDR output (mpv describes its
        // surface to the compositor); gpu is the fallback.
        initializer.set_property("vo", "gpu-next,gpu,")?;
        let mut options = vec![
            ("target-colorspace-hint", "auto"),
            ("target-colorspace-hint-mode", "target"),
            ("tone-mapping", "bt.2390"),
            ("dither-depth", "auto"),
        ];
        // Vulkan, which HDR output needs, on the desktop's GPU (gpu.rs). Else OpenGL, which Wayland
        // puts on that GPU by itself.
        match &gpu {
            Some(gpu) => options.extend([("vulkan-device", gpu.uuid.as_str()), ("gpu-context", "waylandvk,wayland,")]),
            None => options.push(("gpu-context", "wayland,")),
        }
        if gpu.as_ref().is_some_and(|gpu| !gpu.integrated) {
            options.extend([("deband", "yes"), ("scale", "spline36"), ("cscale", "spline36")]);
        } else {
            options.push(("profile", "fast"));
        }
        for (name, value) in options {
            if let Err(error) = initializer.set_property(name, value) {
                eprintln!("mpv: cannot set {name}={value}: {error:?}");
            }
        }
        if let Some(path) = mpv_config::path() {
            if let Err(error) = initializer.load_config(&path) {
                eprintln!("mpv: cannot load {path}: {error:?}");
            }
        }
        // After the user's mpv.conf: the bridge depends on them (apps/contract).
        for (name, value) in contract::player_enforced() {
            initializer.set_property(&name, value.as_str())?;
        }
        Ok(())
    })
}

/// The value this app gives mpv for one the UI sets, or None for what the app decides. The UI asks
/// for what Stremio's own Linux app needs, whose player draws through a web view's OpenGL: output
/// "libmpv" and a decoder that copies every frame to memory and back.
fn ui_property(name: &str, value: PropVal) -> Option<PropVal> {
    match (name, value) {
        ("vo", _) => None,
        // This libmpv has no Lua, so no on-screen controller to turn off.
        ("osc", _) => None,
        ("hwdec", PropVal::Str(value)) if value == "auto-copy" => Some(PropVal::Str("auto".to_string())),
        (_, value) => Some(value),
    }
}

/// glibc keeps what mpv frees at the end of a video, hundreds of MB and more with every one, until
/// it's told to give it back. Once at the end of each, when the next may follow at once, and once
/// more when none does: mpv closes its output after the end.
fn return_freed_memory() {
    unsafe { libc::malloc_trim(0) };
}

fn create_event_thread(
    mpv: Mpv,
    observe_receiver: Receiver<ObserveProperty>,
    to_ui: Sender<String>,
    facts_sender: Sender<Facts>,
    position: Position,
    ready: Arc<Mutex<VideoReadyState>>,
) {
    thread::spawn(move || {
        mpv.disable_deprecated_events().expect("failed to disable deprecated MPV events");
        for (name, format) in [
            ("audio-device-list", Format::String),
            ("pause", Format::Flag),
            ("duration", Format::Double),
            ("time-pos", Format::Double),
            ("idle-active", Format::Flag),
        ] {
            mpv.observe_property(name, format, APP_OBSERVER).expect("failed to observe MPV property");
        }
        let mut facts = Facts::default();

        // One observer per property: the UI asks again on every player open, and mpv keeps every
        // observer it's given. Observing again replaces it, and mpv sends the current value to the
        // new one, as in the other apps.
        let mut observed: HashMap<String, u64> = HashMap::new();
        loop {
            for ObserveProperty { name, format } in observe_receiver.drain() {
                let next = observed.len() as u64 + 1;
                let id = *observed.entry(name.clone()).or_insert(next);
                if id != next {
                    mpv.unobserve_property(id).ok();
                }
                if let Err(error) = mpv.observe_property(&name, format, id) {
                    eprintln!("mpv: cannot observe {name}: {error:?}");
                }
            }

            let event = match mpv.wait_event(0.1) {
                Some(Ok(event)) => event,
                Some(Err(error)) => {
                    eprintln!("Event errored: {error:?}");
                    continue;
                }
                // A wake up call, or the timeout.
                None => continue,
            };

            let before = facts;
            let response = match event {
                Event::PropertyChange { name, change, reply_userdata: APP_OBSERVER } => {
                    match (name, change) {
                        ("pause", PropertyData::Flag(paused)) => facts.paused = paused,
                        ("duration", PropertyData::Double(duration)) => facts.duration = duration,
                        ("time-pos", PropertyData::Double(seconds)) => position.store(seconds.to_bits(), Relaxed),
                        ("idle-active", PropertyData::Flag(true)) => return_freed_memory(),
                        // An audio device came back: leave the null output mpv fell back to.
                        ("audio-device-list", _) => {
                            if matches!(mpv.get_property::<String>("current-ao").as_deref(), Ok("null")) {
                                if let Err(error) = mpv.command("ao-reload", &[]) {
                                    eprintln!("failed to reload MPV audio output: '{error:#}'");
                                }
                            }
                        }
                        _ => {}
                    }
                    None
                }
                Event::PropertyChange { name, change, .. } => Some(PlayerResponse(
                    "mpv-prop-change",
                    PlayerEvent::PropChange(PlayerProprChange::from_name_value(name.to_string(), change)),
                )),
                Event::StartFile => {
                    ready.lock().unwrap().start_file();
                    None
                }
                Event::FileLoaded => {
                    ready.lock().unwrap().file_loaded();
                    facts.loaded = true;
                    None
                }
                Event::PlaybackRestart => {
                    let load_id = ready.lock().unwrap().playback_restarted();
                    load_id.map(|load_id| PlayerResponse::video_ready(load_id, true))
                }
                Event::EndFile(reason) => {
                    facts = Facts { paused: facts.paused, ..Default::default() };
                    position.store(0, Relaxed);
                    return_freed_memory();
                    Some(PlayerResponse(
                        "mpv-event-ended",
                        PlayerEvent::End(PlayerEnded::from_end_reason(reason)),
                    ))
                }
                Event::Shutdown => break,
                _ => None,
            };
            if facts != before {
                facts_sender.send(facts).ok();
            }
            if let Some(response) = response {
                if to_ui.send(RPCResponse::response_message(response.to_value())).is_err() {
                    break;
                }
            }
        }
    });
}

fn create_message_thread(
    mpv: Arc<Mpv>,
    messages: Receiver<Message>,
    observe: Sender<ObserveProperty>,
    subtitles: Sender<SubtitleWorkerRequest>,
    to_ui: Sender<String>,
    ready: Arc<Mutex<VideoReadyState>>,
) {
    fn set_property(mpv: &Mpv, name: &str, value: impl SetData) {
        if let Err(error) = mpv.set_property(name, value) {
            eprintln!("cannot set MPV property {name}: '{error:#}'");
        }
    }

    let send_command = move |mpv: &Mpv, command: CmdVal| {
        let command = match SubtitleCommand::try_from(command) {
            Ok(command) => {
                subtitles.send(SubtitleWorkerRequest::Command(command)).ok();
                return;
            }
            Err(command) => command,
        };
        // No subtitle of the last video may load into the next one.
        let (acknowledge, acknowledged) = flume::bounded(1);
        if subtitles.send(SubtitleWorkerRequest::BeginMediaChange(acknowledge)).is_err()
            || acknowledged.recv().is_err()
        {
            eprintln!("mpv: subtitle worker stopped before media change");
            return;
        }
        if let Some(loads_file) = command.media_transition() {
            let load_id = ready.lock().unwrap().begin_transition(loads_file);
            let response = PlayerResponse::video_ready(load_id, false);
            to_ui.send(RPCResponse::response_message(response.to_value())).ok();
        }
        let parts: Vec<String> = command.into();
        let args: Vec<&str> = parts.iter().map(String::as_str).collect();
        if let Err(error) = mpv.command(args[0], &args[1..]) {
            eprintln!("failed to execute MPV command: '{error:#}'");
        }
        subtitles.send(SubtitleWorkerRequest::EndMediaChange).ok();
    };

    thread::spawn(move || {
        for message in messages.iter() {
            let message = match message {
                // mpv takes the size of the surface it draws on as its --geometry (Wayland tells a
                // client nothing about another's surface).
                Message::Resize(width, height) => {
                    set_property(&mpv, "geometry", format!("{width}x{height}").as_str());
                    continue;
                }
                Message::Seek(seconds) => {
                    set_property(&mpv, "time-pos", seconds);
                    continue;
                }
                Message::Ui(message) => message,
            };
            let message: InMsg = match serde_json::from_str(&message) {
                Ok(message) => message,
                Err(error) => {
                    eprintln!("cannot parse InMsg:{message:?} {error:#}");
                    continue;
                }
            };
            match message {
                InMsg(InMsgFn::MpvObserveProp, InMsgArgs::ObProp(name)) => {
                    let format = match name {
                        PropKey::Bool(_) => Format::Flag,
                        PropKey::Int(_) => Format::Int64,
                        PropKey::Fp(_) => Format::Double,
                        PropKey::Str(_) => Format::String,
                    };
                    observe.send(ObserveProperty { name: name.to_string(), format }).ok();
                }
                InMsg(InMsgFn::MpvSetProp, InMsgArgs::StProp(name, value)) => {
                    let name = name.to_string();
                    match ui_property(&name, value) {
                        Some(PropVal::Bool(value)) => set_property(&mpv, &name, value),
                        Some(PropVal::Num(value)) => set_property(&mpv, &name, value),
                        Some(PropVal::Str(value)) => set_property(&mpv, &name, value.as_str()),
                        None => {}
                    }
                }
                InMsg(InMsgFn::MpvCommand, InMsgArgs::Cmd(command)) => send_command(&mpv, command),
                message => eprintln!("MPV unsupported message: '{message:?}'"),
            }
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_app_decides_the_output_and_keeps_frames_on_the_gpu() {
        let string = |value: &str| PropVal::Str(value.to_string());
        assert_eq!(ui_property("vo", string("libmpv")), None);
        assert_eq!(ui_property("hwdec", string("auto-copy")), Some(string("auto")));
        // Hardware decoding turned off in the settings stays off.
        assert_eq!(ui_property("hwdec", string("no")), Some(string("no")));
        assert_eq!(ui_property("pause", PropVal::Bool(true)), Some(PropVal::Bool(true)));
    }

    // The options above are ones this libmpv takes: a misspelt one would only show in a log.
    #[test]
    fn mpv_takes_every_option() {
        let mpv = create_mpv(0, None).unwrap();
        for (name, expected) in [("tone-mapping", "bt.2390"), ("target-colorspace-hint-mode", "target")] {
            assert_eq!(mpv.get_property::<String>(name).unwrap(), expected);
        }
        assert!(mpv.get_property::<String>("vo").unwrap().starts_with("gpu-next"));
    }
}
