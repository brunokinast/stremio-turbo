//! The GPU mpv draws on: the desktop's.
//!
//! A laptop often has two. The desktop shows the video with one of them, and VA-API decodes on that
//! one too (it asks the desktop). Left alone, mpv draws with Vulkan on the faster one: each frame
//! then crosses from one GPU to the other and back, and one driver reads what the other decoded.
//! On an Intel and NVIDIA laptop that dropped two frames of three in 4K, gave H.264 false colours,
//! and ended in a GPU fault that hung the player.

use ash::vk;

#[derive(Debug, PartialEq)]
pub struct Gpu {
    /// As mpv's --vulkan-device takes it.
    pub uuid: String,
    /// Needs mpv's lighter profile for 4K HDR.
    pub integrated: bool,
}

/// The GPU with this device number (of its /dev/dri node), if it has a Vulkan driver.
pub fn find(node: libc::dev_t) -> Option<Gpu> {
    let number = (i64::from(libc::major(node)), i64::from(libc::minor(node)));
    unsafe {
        let entry = ash::Entry::load().ok()?;
        let application = vk::ApplicationInfo::default().api_version(vk::API_VERSION_1_1);
        let create = vk::InstanceCreateInfo::default().application_info(&application);
        let instance = entry.create_instance(&create, None).ok()?;
        let found = instance.enumerate_physical_devices().unwrap_or_default().into_iter().find_map(|device| {
            let mut id = vk::PhysicalDeviceIDProperties::default();
            let mut drm = vk::PhysicalDeviceDrmPropertiesEXT::default();
            let mut properties = vk::PhysicalDeviceProperties2::default().push_next(&mut id).push_next(&mut drm);
            instance.get_physical_device_properties2(device, &mut properties);
            let integrated = properties.properties.device_type != vk::PhysicalDeviceType::DISCRETE_GPU;
            // The desktop may name either of the GPU's two nodes: card0 or renderD128.
            let has = (drm.has_primary == vk::TRUE && (drm.primary_major, drm.primary_minor) == number)
                || (drm.has_render == vk::TRUE && (drm.render_major, drm.render_minor) == number);
            has.then(|| Gpu { uuid: uuid(&id.device_uuid), integrated })
        });
        instance.destroy_instance(None);
        found
    }
}

fn uuid(bytes: &[u8; vk::UUID_SIZE]) -> String {
    let hex = |range: std::ops::Range<usize>| bytes[range].iter().map(|byte| format!("{byte:02x}")).collect::<String>();
    [hex(0..4), hex(4..6), hex(6..8), hex(8..10), hex(10..16)].join("-")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_uuid_is_written_as_mpv_reads_it() {
        let bytes = std::array::from_fn(|index| index as u8 * 17);
        assert_eq!(uuid(&bytes), "00112233-4455-6677-8899-aabbccddeeff");
    }

    #[test]
    fn a_device_that_is_no_gpu_is_not_found() {
        assert_eq!(find(libc::makedev(1, 3)), None); // /dev/null
    }
}
