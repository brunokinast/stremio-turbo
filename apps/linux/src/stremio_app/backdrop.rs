//! What's behind the web view: a black Wayland surface under the window's, where mpv puts the video.
//!
//! mpv drawing on a surface of its own, instead of into the window's OpenGL, is what gives it the
//! display's HDR and Dolby Vision tone mapping (gpu-next, Vulkan) and lets the compositor show a
//! video frame without the page being drawn again. The window is see-through where the page is.
//!
//!   window (GTK, transparent)          the page's controls
//!   └─ backdrop (this file, below it)  black, the size of the page
//!      └─ video (mpv, deps/mpv --wid)

use gdk4_wayland::{prelude::*, WaylandDisplay, WaylandSurface};
use gtk4::{gdk, glib::object::Cast};
use wayland_client::{
    delegate_noop,
    globals::{registry_queue_init, GlobalListContents},
    protocol::{
        wl_buffer::WlBuffer, wl_compositor::WlCompositor, wl_region::WlRegion, wl_registry::WlRegistry,
        wl_subcompositor::WlSubcompositor, wl_subsurface::WlSubsurface, wl_surface::WlSurface,
    },
    Connection, Dispatch, EventQueue, Proxy, QueueHandle,
};
use wayland_protocols::wp::{
    linux_dmabuf::zv1::client::{
        zwp_linux_dmabuf_feedback_v1::{self, ZwpLinuxDmabufFeedbackV1},
        zwp_linux_dmabuf_v1::ZwpLinuxDmabufV1,
    },
    single_pixel_buffer::v1::client::wp_single_pixel_buffer_manager_v1::WpSinglePixelBufferManagerV1,
    viewporter::client::{wp_viewport::WpViewport, wp_viewporter::WpViewporter},
};

#[derive(Default)]
struct State {
    gpu: Option<libc::dev_t>,
}

pub struct Backdrop {
    queue: EventQueue<State>,
    state: State,
    subcompositor: WlSubcompositor,
    surface: WlSurface,
    viewport: WpViewport,
    /// The link to the window's surface, and that surface.
    link: Option<(WlSubsurface, WlSurface)>,
}

impl Backdrop {
    pub fn new(display: &gdk::Display) -> Result<Self, String> {
        let display = display
            .downcast_ref::<WaylandDisplay>()
            .ok_or("Stremio Turbo needs a Wayland session, and this one is X11.")?;
        let connection = display
            .wl_display()
            .and_then(|display| display.backend().upgrade())
            .map(Connection::from_backend)
            .ok_or("Cannot reach the Wayland compositor.")?;
        let (globals, mut queue) = registry_queue_init::<State>(&connection).map_err(|error| error.to_string())?;
        let handle = queue.handle();
        let missing = |error| format!("The Wayland compositor lacks a feature the player needs: {error}");
        let compositor: WlCompositor = globals.bind(&handle, 4..=4, ()).map_err(missing)?;
        let subcompositor: WlSubcompositor = globals.bind(&handle, 1..=1, ()).map_err(missing)?;
        let viewporter: WpViewporter = globals.bind(&handle, 1..=1, ()).map_err(missing)?;
        let pixels: WpSinglePixelBufferManagerV1 = globals.bind(&handle, 1..=1, ()).map_err(missing)?;

        let surface = compositor.create_surface(&handle, ());
        // Input is the page's: GTK doesn't know this surface.
        let nothing = compositor.create_region(&handle, ());
        surface.set_input_region(Some(&nothing));
        nothing.destroy();
        let viewport = viewporter.get_viewport(&surface, &handle, ());
        viewport.set_destination(1, 1);
        let black = pixels.create_u32_rgba_buffer(0, 0, 0, u32::MAX, &handle, ());
        surface.attach(Some(&black), 0, 0);
        surface.commit();

        let mut state = State::default();
        if let Ok(dmabuf) = globals.bind::<ZwpLinuxDmabufV1, _, _>(&handle, 4..=4, ()) {
            let feedback = dmabuf.get_default_feedback(&handle, ());
            queue.roundtrip(&mut state).map_err(|error| error.to_string())?;
            feedback.destroy();
            dmabuf.destroy();
        }
        Ok(Self { queue, state, subcompositor, surface, viewport, link: None })
    }

    /// The GPU the compositor draws with, as the device number of its /dev/dri node, if it says.
    pub fn gpu(&self) -> Option<libc::dev_t> {
        self.state.gpu
    }

    /// The `wl_surface *` mpv draws on (--wid).
    pub fn wid(&self) -> i64 {
        self.surface.id().as_ptr() as i64
    }

    /// Puts it under `window` at these coordinates of the window's surface. The place applies with
    /// the window's next frame, the size at once.
    pub fn place(&mut self, window: &gdk::Surface, x: i32, y: i32, width: i32, height: i32) {
        let Some(parent) = window.downcast_ref::<WaylandSurface>().and_then(|window| window.wl_surface()) else {
            return;
        };
        // A window hidden and shown again may have a new surface.
        if self.link.as_ref().is_some_and(|(_, linked)| *linked != parent) {
            self.unlink();
        }
        let (link, _) = self.link.get_or_insert_with(|| {
            let link = self.subcompositor.get_subsurface(&self.surface, &parent, &self.queue.handle(), ());
            link.place_below(&parent);
            // mpv shows its frames when they're due, not when the page draws.
            link.set_desync();
            (link, parent)
        });
        link.set_position(x, y);
        self.viewport.set_destination(width.max(1), height.max(1));
        self.surface.commit();
        // Nothing to answer, only to empty: which outputs the surface is on.
        self.queue.dispatch_pending(&mut self.state).ok();
    }

    fn unlink(&mut self) {
        if let Some((link, _)) = self.link.take() {
            link.destroy();
        }
    }
}

impl Drop for Backdrop {
    fn drop(&mut self) {
        self.unlink();
        self.viewport.destroy();
        self.surface.destroy();
        self.queue.flush().ok();
    }
}

impl Dispatch<WlRegistry, GlobalListContents> for State {
    fn event(
        _: &mut Self,
        _: &WlRegistry,
        _: <WlRegistry as Proxy>::Event,
        _: &GlobalListContents,
        _: &Connection,
        _: &QueueHandle<Self>,
    ) {
    }
}
impl Dispatch<ZwpLinuxDmabufFeedbackV1, ()> for State {
    fn event(
        state: &mut Self,
        _: &ZwpLinuxDmabufFeedbackV1,
        event: zwp_linux_dmabuf_feedback_v1::Event,
        _: &(),
        _: &Connection,
        _: &QueueHandle<Self>,
    ) {
        if let zwp_linux_dmabuf_feedback_v1::Event::MainDevice { device } = event {
            state.gpu = device.try_into().ok().map(libc::dev_t::from_ne_bytes);
        }
    }
}
delegate_noop!(State: ignore ZwpLinuxDmabufV1);
delegate_noop!(State: WlCompositor);
delegate_noop!(State: WlSubcompositor);
delegate_noop!(State: WlSubsurface);
delegate_noop!(State: WlRegion);
delegate_noop!(State: WpViewporter);
delegate_noop!(State: WpViewport);
delegate_noop!(State: WpSinglePixelBufferManagerV1);
delegate_noop!(State: ignore WlSurface);
delegate_noop!(State: ignore WlBuffer);
