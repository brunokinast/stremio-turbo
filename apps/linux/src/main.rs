use clap::Parser;
use gtk4::{gio, glib, prelude::*};
use turbo_shared::{
    constants::{APP_NAME, DEV_ENDPOINT, STREMIO_SERVER_DEV_MODE, WEB_ENDPOINT},
    open_media,
};

mod stremio_app;
use stremio_app::app::{App, Options};

/// The desktop file, the icon and the media controls go by this name.
const APP_ID: &str = "br.com.kinast.stremioturbo";

#[derive(Parser, Debug)]
#[clap(version)]
struct Opt {
    /// A stremio: or magnet: link, or a torrent file, to open
    command: Option<String>,
    /// Start with the window hidden (start the app again to show it)
    #[clap(long)]
    start_hidden: bool,
    /// Do not show the splash image
    #[clap(long)]
    no_splash: bool,
    /// Disable the server and load the WebUI from localhost
    #[clap(long)]
    development: bool,
    /// Override the WebUI URL
    #[clap(long, default_value = WEB_ENDPOINT)]
    webui_url: String,
}

fn main() -> glib::ExitCode {
    let opt = Opt::parse();
    std::env::set_var(STREMIO_SERVER_DEV_MODE, if opt.development { "true" } else { "false" });
    let options = Options {
        webui_url: if opt.development && opt.webui_url == WEB_ENDPOINT {
            DEV_ENDPOINT.to_string()
        } else {
            opt.webui_url
        },
        no_splash: opt.no_splash,
        start_hidden: opt.start_hidden,
    };

    // One app at a time: a second start hands its link to the first, which shows its window.
    glib::set_application_name(APP_NAME);
    let application = gtk4::Application::builder()
        .application_id(APP_ID)
        .flags(gio::ApplicationFlags::HANDLES_COMMAND_LINE)
        .build();
    let app = std::rc::Rc::new(std::cell::OnceCell::<std::rc::Rc<App>>::new());
    let running = app.clone();
    application.connect_command_line(move |application, line| {
        let input = line.arguments().into_iter().nth(1).and_then(|input| input.into_string().ok());
        match running.get() {
            Some(app) => app.open(input),
            None => {
                running.set(App::start(application, &options, input)).ok();
            }
        }
        glib::ExitCode::SUCCESS
    });
    // A file's path is this process' to resolve: the first app may run in another folder.
    let input = opt.command.filter(|command| !command.is_empty()).map(open_media::normalize);
    let arguments: Vec<String> = std::iter::once("stremio-turbo".to_string()).chain(input).collect();
    let code = application.run_with_args(&arguments);
    if let Some(app) = app.get() {
        app.stopped();
    }
    code
}
