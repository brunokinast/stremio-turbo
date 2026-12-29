//! The main window, and what the UI asks of the app (apps/contract/bridge.schema.json).
//! apps/windows' app.rs does the same for Windows.

use gtk4::{gdk, gio, glib, prelude::*};
use serde_json::{json, Value};
use std::{
    cell::{Cell, OnceCell, RefCell},
    collections::VecDeque,
    path::{Path, PathBuf},
    rc::Rc,
    time::Duration,
};
use turbo_shared::{
    bridge::{CacheDirectoryRequest, RPCRequest, RPCResponse},
    constants::{web_endpoint_with_streaming_server, APP_NAME, WEB_ENDPOINT, WINDOW_MIN_HEIGHT, WINDOW_MIN_WIDTH},
    discord::DiscordRpc,
    engine::process::ServerEvent,
    mpv_config, open_media,
};
use url::Url;

use super::{
    backdrop::Backdrop,
    external_player,
    handshake::handshake,
    mpris::{Action, Metadata, Mpris},
    stremio_player::{Facts, Player},
    stremio_server::StremioServer,
    web_view::{self, WebView},
    window_settings::WindowSettings,
};

const WEBUI_RETRY_DELAYS: [Duration; 2] = [Duration::from_secs(2), Duration::from_secs(5)];
const WEBUI_READY_TIMEOUT: Duration = Duration::from_secs(30);
const WEBUI_RETRY_READY_TIMEOUT: Duration = Duration::from_secs(15);
const WEBUI_UNREACHABLE: &str = "Stremio couldn't load its interface. \
    Check your internet connection, VPN or firewall, then click Retry.";
const SPLASH: &[u8] = include_bytes!("../../images/stremio.png");
const STYLE: &str = "
window.stremio-turbo { background: none; }
window.stremio-turbo headerbar { background: #15122b; color: #fff; border: none; box-shadow: none; }
window.stremio-turbo headerbar:backdrop { color: #aaa; }
.splash { background: #1b1126; }
";

pub struct Options {
    pub webui_url: String,
    pub no_splash: bool,
    pub start_hidden: bool,
}

pub struct App {
    application: gtk4::Application,
    window: gtk4::ApplicationWindow,
    /// Where the page and the video are: everything but the title bar.
    area: gtk4::DrawingArea,
    splash: gtk4::Box,
    web: WebView,
    webui_url: String,
    no_splash: bool,
    server: StremioServer,
    backdrop: RefCell<Option<Backdrop>>,
    player: OnceCell<Player>,
    to_ui: flume::Sender<String>,
    facts: flume::Sender<Facts>,
    discord: DiscordRpc,
    mpris: OnceCell<Mpris>,
    /// Keeps the screen on while a video plays.
    awake: Cell<Option<u32>>,
    local_server_url: RefCell<Option<String>>,
    webui_ready: Cell<bool>,
    webui_retries: Cell<usize>,
    /// The page load a timer belongs to: a later one makes it void.
    webui_generation: Cell<u64>,
    /// A link or file waiting for the UI.
    pending_input: RefCell<Option<String>>,
    picking_cache_directory: Cell<bool>,
    picking_mpv_config: Cell<bool>,
    /// The first one is on the screen.
    questions: RefCell<VecDeque<Question>>,
}

struct Question {
    message: String,
    dialog: gtk4::AlertDialog,
    then: Box<dyn FnOnce(bool)>,
}

impl App {
    pub fn start(application: &gtk4::Application, options: &Options, input: Option<String>) -> Rc<Self> {
        let (to_ui, from_app) = flume::unbounded();
        let (facts, facts_receiver) = flume::unbounded();
        let (server_notify, server_notice) = flume::unbounded();
        let (web_sender, web_events) = flume::unbounded();

        let style = gtk4::CssProvider::new();
        style.load_from_string(STYLE);
        gtk4::style_context_add_provider_for_display(
            &gdk::Display::default().expect("no display"),
            &style,
            gtk4::STYLE_PROVIDER_PRIORITY_APPLICATION,
        );
        // The UI is dark whatever the desktop's style.
        if let Some(settings) = gtk4::Settings::default() {
            settings.set_gtk_interface_color_scheme(gtk4::InterfaceColorScheme::Dark);
        }
        let web = WebView::new(move |event| {
            web_sender.send(event).ok();
        });
        let area = gtk4::DrawingArea::new();
        let splash = gtk4::Box::builder().css_classes(["splash"]).visible(!options.no_splash).build();
        if let Ok(image) = gdk::Texture::from_bytes(&glib::Bytes::from_static(SPLASH)) {
            let image = gtk4::Image::from_paintable(Some(&image));
            image.set_pixel_size(300);
            image.set_hexpand(true);
            splash.append(&image);
        }
        let content = gtk4::Overlay::new();
        content.set_child(Some(&area));
        content.add_overlay(&web.widget);
        content.add_overlay(&splash);

        let settings = WindowSettings::load();
        let window = gtk4::ApplicationWindow::builder()
            .application(application)
            .title(APP_NAME)
            .icon_name(application.application_id().unwrap_or_default())
            .titlebar(&gtk4::HeaderBar::new())
            .child(&content)
            .default_width(settings.width)
            .default_height(settings.height)
            .maximized(settings.maximized)
            .build();
        window.add_css_class("stremio-turbo"); // beside GTK's own, which give it its frame
        content.set_size_request(WINDOW_MIN_WIDTH, WINDOW_MIN_HEIGHT);

        let app = Rc::new(Self {
            application: application.clone(),
            window,
            area,
            splash,
            web,
            webui_url: options.webui_url.clone(),
            no_splash: options.no_splash,
            server: StremioServer::new(server_notify),
            backdrop: RefCell::default(),
            player: OnceCell::new(),
            discord: DiscordRpc::new(to_ui.clone()),
            to_ui,
            facts,
            mpris: OnceCell::new(),
            awake: Cell::default(),
            local_server_url: RefCell::default(),
            webui_ready: Cell::default(),
            webui_retries: Cell::default(),
            webui_generation: Cell::default(),
            pending_input: RefCell::new(input),
            picking_cache_directory: Cell::default(),
            picking_mpv_config: Cell::default(),
            questions: RefCell::default(),
        });
        app.connect_window();
        app.connect_media_controls();
        app.receive(web_events, |app, event| match event {
            web_view::Event::Message(message) => app.on_ui_message(&message),
            web_view::Event::LoadFailed(detail) => app.on_webui_failed(&detail),
        });
        app.receive(facts_receiver, Self::on_facts);
        app.receive(server_notice, |app, ()| app.on_server_events());
        app.forward_to_ui(from_app);

        // Realized even when hidden, so the player is there before the UI speaks to it.
        WidgetExt::realize(&app.window);
        if !options.start_hidden {
            app.window.present();
            app.web.widget.grab_focus();
        }
        if app.server.development() {
            app.load_webui(None);
        } else {
            app.server.start();
        }
        app
    }

    /// Runs `handle` on this thread for everything `receiver` gets.
    fn receive<T: 'static>(self: &Rc<Self>, receiver: flume::Receiver<T>, handle: impl Fn(&Rc<Self>, T) + 'static) {
        let app = self.clone();
        glib::spawn_future_local(async move {
            while let Ok(item) = receiver.recv_async().await {
                handle(&app, item);
            }
        });
    }

    /// Messages of every thread, in order; those already waiting go to the page together.
    fn forward_to_ui(self: &Rc<Self>, messages: flume::Receiver<String>) {
        let app = self.clone();
        glib::spawn_future_local(async move {
            while let Ok(first) = messages.recv_async().await {
                let batch: Vec<String> = std::iter::once(first).chain(messages.try_iter()).collect();
                app.web.post(&batch);
            }
        });
    }

    fn send(&self, message: String) {
        self.to_ui.send(message).ok();
    }

    fn signal(&self, arguments: Value) {
        self.send(RPCResponse::response_message(Some(arguments)));
    }

    // --- The window

    fn connect_window(self: &Rc<Self>) {
        let app = Rc::downgrade(self);
        self.window.connect_realize(move |_| {
            if let Some(app) = app.upgrade() {
                app.create_player();
            }
        });
        let app = Rc::downgrade(self);
        self.area.connect_resize(move |_, _, _| {
            if let Some(app) = app.upgrade() {
                app.place_video();
            }
        });
        let app = Rc::downgrade(self);
        self.window.connect_map(move |_| {
            if let Some(app) = app.upgrade() {
                app.place_video();
            }
        });
        let app = Rc::downgrade(self);
        self.window.connect_close_request(move |_| {
            if let Some(app) = app.upgrade() {
                app.on_close();
            }
            glib::Propagation::Stop
        });
        let app = Rc::downgrade(self);
        self.window.connect_fullscreened_notify(move |_| {
            if let Some(app) = app.upgrade() {
                app.transmit_visibility();
            }
        });
        for signal in [libc::SIGTERM, libc::SIGINT] {
            let app = Rc::downgrade(self);
            glib_unix::unix_signal_add_local(signal, move || {
                if let Some(app) = app.upgrade() {
                    app.quit();
                }
                glib::ControlFlow::Continue
            });
        }
    }

    fn create_player(self: &Rc<Self>) {
        let Some(surface) = self.window.surface() else { return };
        let app = Rc::downgrade(self);
        surface.downcast_ref::<gdk::Toplevel>().expect("a window's surface").connect_state_notify(move |toplevel| {
            if let Some(app) = app.upgrade() {
                app.transmit_state(toplevel.state());
            }
        });
        if self.player.get().is_some() {
            return;
        }
        let created = Backdrop::new(&surface.display()).and_then(|backdrop| {
            let player = Player::new(backdrop.wid(), backdrop.gpu(), self.to_ui.clone(), self.facts.clone())?;
            Ok((backdrop, player))
        });
        match created {
            Ok((backdrop, player)) => {
                self.backdrop.replace(Some(backdrop));
                self.player.set(player).ok();
            }
            Err(error) => {
                eprintln!("Cannot create the player: {error}");
                let app = self.clone();
                self.ask("Stremio can't play video here", error, &["Exit"], move |_| app.quit());
            }
        }
    }

    /// Puts the video where the page is, whatever the title bar and the window's shadow take.
    fn place_video(&self) {
        let (Some(surface), Some(bounds)) = (self.window.surface(), self.area.compute_bounds(&self.window)) else {
            return;
        };
        let (left, top) = self.window.surface_transform();
        let edge = |offset: f64, at: f32| (offset + f64::from(at)).round() as i32;
        let (x, y) = (edge(left, bounds.x()), edge(top, bounds.y()));
        let width = edge(left, bounds.x() + bounds.width()) - x;
        let height = edge(top, bounds.y() + bounds.height()) - y;
        if width <= 0 || height <= 0 {
            return;
        }
        if let Some(backdrop) = self.backdrop.borrow_mut().as_mut() {
            backdrop.place(&surface, x, y, width, height);
        }
        if let Some(player) = self.player.get() {
            player.resize(width, height);
        }
        // The place applies with the window's next frame.
        surface.queue_render();
    }

    fn transmit_visibility(&self) {
        // Hidden is never fullscreen: the UI takes "not visible, visibility 0" for closed.
        let visible = self.window.is_visible();
        let full_screen = visible && self.window.is_fullscreen();
        self.send(RPCResponse::visibility_change(visible, full_screen.into(), full_screen));
    }

    fn transmit_state(&self, state: gdk::ToplevelState) {
        const HIDDEN: u32 = 9; // minimized and active: the one value the UI takes for "not on screen"
        let bit = |flag, value| if state.contains(flag) { value } else { 0 };
        self.send(RPCResponse::state_change(if state.contains(gdk::ToplevelState::SUSPENDED) {
            HIDDEN
        } else {
            bit(gdk::ToplevelState::MAXIMIZED, 2)
                | bit(gdk::ToplevelState::FULLSCREEN, 4)
                | bit(gdk::ToplevelState::FOCUSED, 8)
        }));
    }

    fn save_window_settings(&self) {
        // Fullscreen: GTK keeps the size the window goes back to.
        let (width, height) = self.window.default_size();
        WindowSettings { width, height, maximized: self.window.is_maximized() }.save();
    }

    /// The UI quits the app if the user's settings say so ("quit on close"); if not, it stays,
    /// hidden, until it's started again.
    fn on_close(&self) {
        self.save_window_settings();
        if !self.webui_ready.get() {
            self.quit();
            return;
        }
        self.window.set_visible(false);
        self.transmit_visibility();
    }

    fn show(&self) {
        self.window.present();
        self.transmit_visibility();
    }

    fn quit(&self) {
        if self.window.is_visible() {
            self.save_window_settings();
        }
        self.application.quit();
    }

    /// After the last event: mpv lets go of the window's Wayland connection before it closes.
    pub fn stopped(&self) {
        if self.player.get().is_some_and(|player| !player.stop()) {
            // The graphics driver hangs, and it has work to do in a normal exit too. Staying would
            // keep the engine running, and its port taken, with no window to close.
            eprintln!("The video output doesn't close: leaving without it");
            unsafe { libc::_exit(1) };
        }
        self.backdrop.take();
    }

    // --- The engine and the UI

    fn on_server_events(self: &Rc<Self>) {
        for event in self.server.events() {
            match event {
                ServerEvent::Ready(endpoint) => self.load_webui(Some(&endpoint)),
                ServerEvent::Failed(details) => {
                    self.local_server_url.take();
                    self.webui_ready.set(false);
                    self.splash.set_visible(false);
                    self.show();
                    // The other Stremio app's server has the same port.
                    let detail = if details.contains("address already in use") {
                        "Another program is using the port it needs, 11470. If the other Stremio app is open, close it, then choose Retry.".to_owned()
                    } else {
                        format!("{details}\n\nChoose Retry to start the server again, or Exit to close Stremio.")
                    };
                    let app = self.clone();
                    self.ask("Stremio's local streaming server is unavailable", detail, &["Exit", "Retry"], move |retry| {
                        if retry {
                            app.splash.set_visible(!app.no_splash);
                            app.server.start();
                        } else {
                            app.quit();
                        }
                    });
                }
            }
        }
    }

    fn load_webui(self: &Rc<Self>, server_url: Option<&str>) {
        self.local_server_url.replace(server_url.map(str::to_owned));
        let bundled = self.webui_url.trim_end_matches('/') == WEB_ENDPOINT.trim_end_matches('/');
        let endpoint = match server_url {
            Some(server_url) if bundled => web_endpoint_with_streaming_server(server_url),
            _ => self.webui_url.clone(),
        };
        self.webui_ready.set(false);
        self.webui_retries.set(0);
        self.web.navigate(endpoint);
        self.start_webui_deadline();
    }

    /// Runs `then` after `delay`, unless the page became ready or loaded again since.
    fn webui_timer(self: &Rc<Self>, delay: Duration, then: impl FnOnce(&Rc<Self>) + 'static) {
        let generation = self.webui_generation.get() + 1;
        self.webui_generation.set(generation);
        let app = self.clone();
        glib::timeout_add_local_once(delay, move || {
            if generation == app.webui_generation.get() && !app.webui_ready.get() {
                then(&app);
            }
        });
    }

    fn start_webui_deadline(self: &Rc<Self>) {
        let retried = self.webui_retries.get() > 0;
        let timeout = if retried { WEBUI_RETRY_READY_TIMEOUT } else { WEBUI_READY_TIMEOUT };
        self.webui_timer(timeout, move |app| {
            eprintln!("Web UI startup timed out");
            if retried || !app.retry_webui_silently() {
                app.show_webui_error(WEBUI_UNREACHABLE.to_string());
            }
        });
    }

    fn retry_webui_silently(self: &Rc<Self>) -> bool {
        let Some(&delay) = WEBUI_RETRY_DELAYS.get(self.webui_retries.get()) else {
            return false;
        };
        self.webui_retries.set(self.webui_retries.get() + 1);
        self.webui_timer(delay, |app| {
            eprintln!("Retrying the web UI (attempt {})", app.webui_retries.get());
            app.web.retry();
            app.start_webui_deadline();
        });
        true
    }

    fn on_webui_failed(self: &Rc<Self>, detail: &str) {
        eprintln!("Web UI load error: {detail}");
        // Its process can stop after the UI was up, too.
        self.webui_ready.set(false);
        if !self.retry_webui_silently() {
            self.show_webui_error(format!("{WEBUI_UNREACHABLE}\n\n{detail}"));
        }
    }

    fn show_webui_error(self: &Rc<Self>, detail: String) {
        self.splash.set_visible(false);
        self.show();
        let app = self.clone();
        self.ask(APP_NAME, detail, &["Exit", "Retry"], move |retry| {
            if app.webui_ready.get() {
                return; // it loaded while the question was open
            }
            if retry {
                app.splash.set_visible(!app.no_splash);
                app.web.retry();
                app.start_webui_deadline();
            } else {
                app.quit();
            }
        });
    }

    /// Questions are asked one after the other, each only once. The first answer is the way out
    /// (Escape too).
    fn ask(self: &Rc<Self>, message: &str, detail: String, answers: &[&str], then: impl FnOnce(bool) + 'static) {
        let mut questions = self.questions.borrow_mut();
        if questions.iter().any(|question| question.message == message) {
            return;
        }
        let dialog = gtk4::AlertDialog::builder()
            .modal(true)
            .message(message)
            .detail(detail)
            .buttons(answers.iter().copied().collect::<Vec<_>>())
            .cancel_button(0)
            .default_button(answers.len() as i32 - 1)
            .build();
        questions.push_back(Question { message: message.to_owned(), dialog, then: Box::new(then) });
        let first = questions.len() == 1;
        drop(questions);
        if first {
            self.ask_next();
        }
    }

    fn ask_next(self: &Rc<Self>) {
        let Some(dialog) = self.questions.borrow().front().map(|question| question.dialog.clone()) else { return };
        let app = self.clone();
        dialog.choose(Some(&self.window), gio::Cancellable::NONE, move |answer| {
            let question = app.questions.borrow_mut().pop_front();
            app.ask_next();
            if let Some(question) = question {
                (question.then)(answer.is_ok_and(|answer| answer > 0));
            }
        });
    }

    /// Another start of the app: shows this one, and opens what it was given.
    pub fn open(self: &Rc<Self>, input: Option<String>) {
        self.show();
        if input.is_some() {
            self.pending_input.replace(input);
            self.open_pending();
        }
    }

    fn open_pending(self: &Rc<Self>) {
        if !self.webui_ready.get() {
            return;
        }
        if let Some(input) = self.pending_input.take() {
            let app = self.clone();
            glib::spawn_future_local(async move {
                if let Ok(message) = gio::spawn_blocking(move || open_media::message(&input)).await {
                    app.signal(message);
                }
            });
        }
    }

    // --- Playback

    fn on_facts(self: &Rc<Self>, facts: Facts) {
        let playing = facts.loaded && !facts.paused;
        match (playing, self.awake.get()) {
            (true, None) => {
                let cookie = self.application.inhibit(
                    Some(&self.window),
                    gtk4::ApplicationInhibitFlags::IDLE | gtk4::ApplicationInhibitFlags::SUSPEND,
                    Some("Playing a video"),
                );
                self.awake.set((cookie != 0).then_some(cookie));
            }
            (false, Some(cookie)) => {
                self.application.uninhibit(cookie);
                self.awake.set(None);
            }
            _ => {}
        }
        if let Some(mpris) = self.mpris.get() {
            mpris.set_facts(facts);
        }
    }

    fn connect_media_controls(self: &Rc<Self>) {
        let (acting, asking) = (Rc::downgrade(self), Rc::downgrade(self));
        let mpris = Mpris::new(
            self.application.upcast_ref(),
            move |action| {
                let Some(app) = acting.upgrade() else { return };
                match action {
                    Action::Raise => app.show(),
                    Action::Quit => app.quit(),
                    Action::Key(key) => app.send(RPCResponse::media_key(key)),
                    Action::Seek(seconds) => {
                        if let Some(player) = app.player.get() {
                            player.seek(seconds);
                        }
                    }
                }
            },
            move || asking.upgrade().and_then(|app| app.player.get().map(Player::position)).unwrap_or_default(),
        );
        self.mpris.set(mpris).ok();
    }

    // --- The UI's messages

    fn on_ui_message(self: &Rc<Self>, message: &str) {
        let Ok(request) = serde_json::from_str::<RPCRequest>(message) else {
            eprintln!("Not a bridge message: {message}");
            return;
        };
        let params = request.get_params();
        let request_id = || params?.get("requestId")?.as_u64();
        match request.get_method() {
            None if request.is_handshake() => self.send(handshake(
                self.local_server_url.borrow().as_deref(),
                mpv_config::path().as_deref(),
            )),
            Some("app-ready") => {
                self.webui_ready.set(true);
                self.webui_retries.set(0);
                self.splash.set_visible(false);
                // Visible even when started hidden (Windows answers the same): to the UI, hidden
                // is closed, and "quit on close" would quit.
                self.send(RPCResponse::visibility_change(true, 1, self.window.is_fullscreen()));
                self.open_pending();
            }
            Some("app-error") => {
                self.splash.set_visible(false);
                eprintln!("Web App Error: {params:?}");
            }
            Some("win-set-visibility") => {
                if let Some(fullscreen) = params.and_then(|params| params["fullscreen"].as_bool()) {
                    // Answered when the compositor did it (connect_fullscreened_notify); at once
                    // if there's nothing to do.
                    if self.window.is_fullscreen() == fullscreen {
                        self.transmit_visibility();
                    }
                    self.window.set_fullscreened(fullscreen);
                }
            }
            Some("win-set-interface-scale") => {
                if let Some(scale) =
                    params.and_then(|params| params["scale"].as_u64()).filter(|scale| (75..=175).contains(scale))
                {
                    self.web.set_interface_scale(scale);
                }
            }
            Some("win-focus") => self.show(),
            Some("quit") => self.quit(),
            Some("pick-cache-directory") => {
                if let Some(request) = params.and_then(|params| serde_json::from_value(params.clone()).ok()) {
                    self.pick_cache_directory(request);
                }
            }
            Some("pick-mpv-config") => {
                if let Some(request_id) = request_id() {
                    self.pick_mpv_config(request_id);
                }
            }
            Some("reset-mpv-config") => {
                if let Some(request_id) = request_id() {
                    let result = mpv_config::set("").map(|_| mpv_config::path()).map_err(|error| error.to_string());
                    self.send(RPCResponse::mpv_config_selected(request_id, result));
                }
            }
            Some("open-external") => {
                let url = params.and_then(Value::as_str).unwrap_or_default();
                let known = ["http", "https", "rtp", "rtps", "ftp", "ipfs"];
                if Url::parse(url).is_ok_and(|url| known.contains(&url.scheme())) {
                    web_view::open_external(url);
                }
            }
            Some("play-external") => {
                if let Err(error) = external_player::play(params.and_then(Value::as_str).unwrap_or_default()) {
                    eprintln!("External player request failed: {error}");
                    self.ask("Cannot open the external player", error, &["Close"], |_| {});
                }
            }
            Some("media.metadata") => {
                if let (Some(mpris), Some(params)) = (self.mpris.get(), params) {
                    mpris.set_metadata(Metadata::from(params));
                }
            }
            Some("media.status") => {} // mpv says it itself (on_facts)
            Some(method) if method.starts_with("discord-") => self.on_discord(method, params),
            Some(method) if method.starts_with("mpv-") => {
                if let Some(player) = self.player.get() {
                    player.send(json!(request.args).to_string());
                }
            }
            Some(method) => eprintln!("Unsupported command {method}({params:?})"),
            None => {}
        }
    }

    fn on_discord(&self, method: &str, params: Option<&Value>) {
        let result = match method {
            "discord-connect" => self.discord.connect(),
            "discord-disconnect" => {
                self.send(RPCResponse::discord_status(false));
                self.discord.disconnect()
            }
            "discord-clear-activity" => self.discord.clear_activity(),
            "discord-set-activity" => {
                let text = |name: &str| params.and_then(|params| params[name].as_str());
                let time = |name: &str| params.and_then(|params| params[name].as_i64());
                self.discord.set_activity(
                    text("state").unwrap_or_default(),
                    text("details").unwrap_or_default(),
                    text("image"),
                    time("startTimestamp"),
                    time("endTimestamp"),
                )
            }
            _ => Ok(()),
        };
        if let Err(error) = result {
            eprintln!("{method}: {error}");
        }
    }

    fn pick_cache_directory(self: &Rc<Self>, request: CacheDirectoryRequest) {
        let error = if self.local_server_url.borrow().as_deref() != Some(request.server_url.as_str()) {
            Some("The folder picker is only available for the shell's local server")
        } else if self.picking_cache_directory.replace(true) {
            Some("A folder picker is already open")
        } else {
            None
        };
        if let Some(error) = error {
            self.send(RPCResponse::cache_directory_selected(request.request_id, Err(error.to_owned())));
            return;
        }
        let dialog = gtk4::FileDialog::builder().title("Choose cache folder").modal(true).build();
        // An unplugged drive must not prevent choosing a different folder.
        if let Some(directory) = request.directory.map(PathBuf::from).filter(|directory| directory.is_dir()) {
            dialog.set_initial_folder(Some(&gio::File::for_path(directory)));
        }
        let app = self.clone();
        dialog.select_folder(Some(&self.window), gio::Cancellable::NONE, move |chosen| {
            app.picking_cache_directory.set(false);
            app.send(RPCResponse::cache_directory_selected(request.request_id, picked_path(chosen)));
        });
    }

    fn pick_mpv_config(self: &Rc<Self>, request_id: u64) {
        if self.picking_mpv_config.replace(true) {
            let error = "A file picker is already open".to_owned();
            self.send(RPCResponse::mpv_config_selected(request_id, Err(error)));
            return;
        }
        let config = gtk4::FileFilter::new();
        config.set_name(Some("mpv config"));
        config.add_pattern("*.conf");
        let any = gtk4::FileFilter::new();
        any.set_name(Some("Any"));
        any.add_pattern("*");
        let filters = gio::ListStore::from_iter([config, any]);
        let dialog = gtk4::FileDialog::builder()
            .title("Choose mpv configuration file")
            .modal(true)
            .filters(&filters)
            .build();
        let directory = mpv_config::path()
            .and_then(|path| Path::new(&path).parent().map(Path::to_path_buf))
            .or_else(|| dirs::config_dir().map(|dir| dir.join("mpv")));
        if let Some(directory) = directory.filter(|directory| directory.is_dir()) {
            dialog.set_initial_folder(Some(&gio::File::for_path(directory)));
        }
        let app = self.clone();
        dialog.open(Some(&self.window), gio::Cancellable::NONE, move |chosen| {
            app.picking_mpv_config.set(false);
            let result = picked_path(chosen).and_then(|path| match path {
                Some(path) => mpv_config::set(&path).map(|_| Some(path)).map_err(|error| error.to_string()),
                None => Ok(mpv_config::path()),
            });
            app.send(RPCResponse::mpv_config_selected(request_id, result));
        });
    }
}

/// A file dialog's answer as the bridge has it: None when the user closed it.
fn picked_path(chosen: Result<gio::File, glib::Error>) -> Result<Option<String>, String> {
    match chosen {
        Ok(file) => file
            .path()
            .and_then(|path| path.into_os_string().into_string().ok())
            .map(Some)
            .ok_or_else(|| "The selected path is not a local one in valid Unicode".to_owned()),
        Err(error) if error.matches(gtk4::DialogError::Dismissed) => Ok(None),
        Err(error) => Err(error.message().to_string()),
    }
}
