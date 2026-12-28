//! The UI, in a WebKitGTK view the video shows through, and its end of the bridge.

use gtk4::{gdk, gio, glib, prelude::*};
use std::{
    cell::RefCell,
    collections::HashMap,
    rc::Rc,
    time::{Duration, Instant},
};
use turbo_shared::{
    constants::{safe_url, APP_NAME, DEV_ENDPOINT},
    engine::key,
};
use url::{Origin, Url};
use webkit6::{prelude::*, soup, LoadEvent, NavigationPolicyDecision, PolicyDecisionType, ResponsePolicyDecision};

use super::window_settings;

const SEEK_KEY_REPEAT_INTERVAL: Duration = Duration::from_millis(150);

/// The bridge's page side, as the UI expects it from every app (window.chrome.webview), over
/// WebKit's message handler. Handlers can be called from every frame, a trailer's or an add-on
/// page's included, and don't say which one called; only the UI's own frame gets this script, so
/// only its messages carry the token.
const SHIM: &str = r#"(() => {
    const TOKEN = '{token}';
    const handler = window.webkit.messageHandlers.stremioTurbo;
    const listeners = new Set();
    Object.defineProperty(window, 'stremioTurboReceive', { value: (messages) => {
        for (const data of messages) {
            const message = new MessageEvent('message', { data });
            listeners.forEach((listener) => {
                try { listener(message); } catch (e) { console.error('bridge listener', e); }
            });
        }
    } });
    window.chrome = window.chrome || {};
    window.chrome.webview = {
        postMessage: (m) => handler.postMessage(TOKEN + (typeof m === 'string' ? m : JSON.stringify(m))),
        addEventListener: (type, listener) => { if (type === 'message') listeners.add(listener); },
        removeEventListener: (type, listener) => { if (type === 'message') listeners.delete(listener); },
    };
    // As the other apps: stremio-video sends a file to the server's transcoder whenever the web
    // view's own <video> can't play it, unless window.qt exists. mpv plays every format.
    window.qt = { webChannelTransport: { send: window.chrome.webview.postMessage } };
    listeners.add((event) => { const t = window.qt.webChannelTransport; if (t.onmessage) t.onmessage(event); });
    // Shift + right click: the web view's own menu (Inspect Element) instead of the UI's.
    window.addEventListener('contextmenu', (event) => { if (event.shiftKey) event.stopImmediatePropagation(); }, true);
    window.addEventListener('mouseup', (event) => {
        if (event.shiftKey && event.button === 2) event.stopImmediatePropagation();
    }, true);
    document.addEventListener('click', (event) => {
        const link = event.target.closest('a[href]');
        const href = link && link.getAttribute('href');
        if (href && (href.startsWith('data:application/octet-stream;charset=utf-8;base64,') || /^vlc:/i.test(href))) {
            event.preventDefault();
            window.chrome.webview.postMessage(JSON.stringify({ id: 1, args: ['play-external', href] }));
        }
    }, true);
})();"#;

pub enum Event {
    /// A message of the UI.
    Message(String),
    LoadFailed(String),
}

pub struct WebView {
    pub widget: webkit6::WebView,
    endpoint: Rc<RefCell<Option<String>>>,
}

impl WebView {
    pub fn new(on_event: impl Fn(Event) + 'static) -> Self {
        let on_event = Rc::new(on_event);
        let endpoint: Rc<RefCell<Option<String>>> = Rc::default();
        let token = key::nonce();

        let settings = webkit6::Settings::new();
        settings.set_enable_developer_extras(true);
        settings.set_media_playback_requires_user_gesture(false);
        // The UI opens some pages after the click that asked for them (an export, once it's ready).
        settings.set_javascript_can_open_windows_automatically(true);
        settings.set_hardware_acceleration_policy(webkit6::HardwareAccelerationPolicy::Always);

        let content = webkit6::UserContentManager::new();
        content.add_script(&webkit6::UserScript::new(
            &SHIM.replace("{token}", &token),
            webkit6::UserContentInjectedFrames::TopFrame,
            webkit6::UserScriptInjectionTime::Start,
            &[],
            &[],
        ));
        let messages = on_event.clone();
        content.connect_script_message_received(Some("stremioTurbo"), move |_, value| {
            match value.to_str().strip_prefix(&token) {
                Some(message) => messages(Event::Message(message.to_string())),
                None => eprintln!("Ignored a message from another frame"),
            }
        });
        content.register_script_message_handler("stremioTurbo", None);

        let folder = |base: Option<std::path::PathBuf>| {
            base.map(|base| base.join("webview").to_string_lossy().into_owned())
        };
        let session = webkit6::NetworkSession::new(
            folder(window_settings::data_dir()).as_deref(),
            folder(dirs::cache_dir().map(|cache| cache.join("stremio-turbo"))).as_deref(),
        );

        let widget = webkit6::WebView::builder()
            .settings(&settings)
            .user_content_manager(&content)
            .network_session(&session)
            .hexpand(true)
            .vexpand(true)
            .build();
        // The video is behind the page (backdrop.rs).
        widget.set_background_color(&gdk::RGBA::TRANSPARENT);

        let trusted = endpoint.clone();
        widget.connect_decide_policy(move |_, decision, kind| {
            let external = match kind {
                // A frame (a trailer's player) may go anywhere on the web, the UI's own page only
                // stay where it is; which of the two this is, WebKit tells with the response.
                PolicyDecisionType::NavigationAction => action(decision)
                    .filter(|(uri, _)| !["http", "https", "about", "data", "blob"].contains(&scheme(uri).as_str())),
                PolicyDecisionType::NewWindowAction => action(decision),
                _ => decision
                    .downcast_ref::<ResponsePolicyDecision>()
                    .filter(|decision| decision.is_main_frame_main_resource())
                    .and_then(|decision| decision.response()?.uri())
                    .filter(|uri| !same_origin(&trusted.borrow(), uri))
                    .map(|uri| (uri.to_string(), true)),
            };
            let Some((uri, asked)) = external else { return false };
            decision.ignore();
            if asked {
                open_external(&uri);
            }
            true
        });

        // window.open, the UI's way to a sign-in page, asks here instead; a link asks above.
        widget.connect_create(|_, action| {
            if let Some(uri) = action.request().and_then(|request| request.uri()) {
                open_external(&uri);
            }
            None
        });

        let failures = on_event.clone();
        widget.connect_load_failed(move |_, _: LoadEvent, _, error| {
            // Another navigation took this one's place, or the policy above did.
            if !error.matches(webkit6::NetworkError::Cancelled)
                && !error.matches(webkit6::PolicyError::FrameLoadInterruptedByPolicyChange)
            {
                failures(Event::LoadFailed(error.message().to_string()));
            }
            true // no error page of WebKit's
        });
        widget.connect_web_process_terminated(move |_, reason| {
            on_event(Event::LoadFailed(format!("The web view's process stopped ({reason:?}).")));
        });
        widget.add_controller(limit_seek_repeat());

        Self { widget, endpoint }
    }

    /// Loads the UI. The engine's key goes in a cookie the page's scripts can't read, kept in
    /// memory only; the engine takes it as it does the X-Turbo-Key header (engine/internal/api).
    pub fn navigate(&self, endpoint: String) {
        *self.endpoint.borrow_mut() = Some(endpoint.clone());
        let cookies = self.widget.network_session().and_then(|session| session.cookie_manager());
        let (Some(key), Some(cookies)) = (key::api_key(), cookies) else {
            self.load(&endpoint);
            return;
        };
        let host = Url::parse(DEV_ENDPOINT).ok().and_then(|url| url.host_str().map(str::to_string));
        let mut cookie = soup::Cookie::new("turbo_key", &key, &host.unwrap_or_default(), "/", -1);
        cookie.set_http_only(true);
        cookie.set_same_site_policy(soup::SameSitePolicy::Strict);
        let widget = self.widget.clone();
        cookies.add_cookie(&cookie, gio::Cancellable::NONE, move |result| {
            if let Err(error) = result {
                eprintln!("Cannot give the web view the engine's key: {error}");
            }
            load(&widget, &endpoint);
        });
    }

    pub fn retry(&self) {
        if let Some(endpoint) = self.endpoint.borrow().as_deref() {
            self.load(endpoint);
        }
    }

    fn load(&self, endpoint: &str) {
        load(&self.widget, endpoint);
    }

    /// Hands the UI these messages of the app, in order.
    pub fn post(&self, messages: &[String]) {
        let script = format!(
            "window.stremioTurboReceive && window.stremioTurboReceive({})",
            serde_json::to_string(messages).expect("Cannot build messages")
        );
        self.widget.evaluate_javascript(&script, None, None, gio::Cancellable::NONE, |_| {});
    }

    pub fn set_interface_scale(&self, percent: u64) {
        self.widget.set_zoom_level(percent as f64 / 100.0);
    }
}

fn load(widget: &webkit6::WebView, endpoint: &str) {
    let page = |uri: &str| uri.split('#').next().map(str::to_string);
    if widget.uri().is_some_and(|uri| page(&uri) == page(endpoint)) {
        // Only the fragment would change, which loads nothing: the page would stay connected to
        // the server that failed.
        widget.load_uri("about:blank");
    }
    widget.load_uri(endpoint);
}

/// Opens a link in the browser, through Stremio's warning page unless it's a site it knows.
pub fn open_external(uri: &str) {
    if let Some(url) = safe_url(uri) {
        gtk4::UriLauncher::new(&url).launch(gtk4::Window::NONE, gio::Cancellable::NONE, move |result| {
            if let Err(error) = result {
                eprintln!("{APP_NAME} cannot open {url}: {error}");
            }
        });
    }
}

/// Where a navigation goes, and whether the user asked for it (a click, not a script by itself).
fn action(decision: &webkit6::PolicyDecision) -> Option<(String, bool)> {
    let action = decision.downcast_ref::<NavigationPolicyDecision>()?.navigation_action()?;
    Some((action.request()?.uri()?.to_string(), action.is_user_gesture()))
}

fn scheme(uri: &str) -> String {
    uri.split(':').next().unwrap_or_default().to_ascii_lowercase()
}

fn origin(uri: &str) -> Option<Origin> {
    Url::parse(uri).ok().map(|url| url.origin())
}

fn same_origin(trusted: &Option<String>, uri: &str) -> bool {
    uri == "about:blank" || trusted.as_deref().and_then(origin).is_some_and(|trusted| origin(uri) == Some(trusted))
}

/// A held arrow key seeks on every repeat, faster than a stream can follow.
fn limit_seek_repeat() -> gtk4::EventControllerKey {
    let held: Rc<RefCell<HashMap<gdk::Key, Instant>>> = Rc::default();
    let released = held.clone();
    let keys = gtk4::EventControllerKey::new();
    keys.set_propagation_phase(gtk4::PropagationPhase::Capture);
    keys.connect_key_pressed(move |_, key, _, _| {
        if key != gdk::Key::Left && key != gdk::Key::Right {
            return glib::Propagation::Proceed;
        }
        let mut held = held.borrow_mut();
        if held.get(&key).is_some_and(|last| last.elapsed() < SEEK_KEY_REPEAT_INTERVAL) {
            return glib::Propagation::Stop;
        }
        held.insert(key, Instant::now());
        glib::Propagation::Proceed
    });
    keys.connect_key_released(move |_, key, _, _| {
        released.borrow_mut().remove(&key);
    });
    keys
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_the_uis_own_origin_is_trusted() {
        let trusted = Some("http://127.0.0.1:11470/web/#/?streamingServerUrl=x".to_string());
        assert!(same_origin(&trusted, "http://127.0.0.1:11470/web/index.html"));
        for uri in ["http://127.0.0.1:8080/", "https://127.0.0.1:11470/", "https://example.com/", "file:///etc/passwd", "x"] {
            assert!(!same_origin(&trusted, uri), "{uri}");
        }
        assert!(!same_origin(&None, "http://127.0.0.1:11470/"));
    }
}
