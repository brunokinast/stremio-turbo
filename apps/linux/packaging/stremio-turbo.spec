# The Fedora package, from the folder scripts/build-linux.ps1 stages: built before, not by rpmbuild.
# Needs --define "turbo_version x.y.z", "stage <folder>" and "root <repository>".
%global app_id br.com.kinast.stremioturbo
%global app_dir %{_libdir}/stremio-turbo
# libmpv is the app's own (deps/mpv): not for other packages, nor taken from them.
%global __provides_exclude_from ^%{app_dir}/.*$
%global __requires_exclude ^libmpv\\.so\\.2.*$
%global debug_package %{nil}
%global source_date_epoch_from_changelog 0
# Stripped as staged; the web files are not scripts to fix.
%global __os_install_post %{nil}

Name:           stremio-turbo
Version:        %{turbo_version}
Release:        1%{?dist}
Summary:        Stremio, rebuilt for speed
# The app; the UI; libmpv, with libplacebo in it; the engine and its torrent libraries.
License:        GPL-3.0-only AND GPL-2.0-only AND GPL-2.0-or-later AND LGPL-2.1-or-later AND MIT AND MPL-2.0
URL:            https://github.com/brunokinast/stremio-turbo
# Casting's copies for TVs that can't play the file. The libraries are found by rpmbuild.
Requires:       /usr/bin/ffmpeg
Requires:       /usr/bin/ffprobe
Requires:       hicolor-icon-theme
# Keeps a download going (engine/internal/engine/awake_linux.go), and opens links and folders.
Recommends:     xdg-desktop-portal

%description
Watch films, series and live TV from your Stremio add-ons: sources race each other for a fast
start, 4K HDR and Dolby Vision play through mpv, downloads go on after the app closes, and any TV
at home can take the video.

%install
mkdir -p %{buildroot}%{app_dir} %{buildroot}%{_bindir}
cp -a %{stage}/. %{buildroot}%{app_dir}/
ln -sr %{buildroot}%{app_dir}/stremio-turbo %{buildroot}%{_bindir}/stremio-turbo
install -Dpm644 %{root}/apps/linux/packaging/%{app_id}.desktop %{buildroot}%{_datadir}/applications/%{app_id}.desktop
install -Dpm644 %{root}/apps/linux/images/stremio.png %{buildroot}%{_datadir}/icons/hicolor/256x256/apps/%{app_id}.png

%files
%dir %{app_dir}
%license %{app_dir}/licenses
%{app_dir}/libmpv.so.2
%{app_dir}/rivulet-engine
%{app_dir}/stremio-turbo
%{app_dir}/web
%{_bindir}/stremio-turbo
%{_datadir}/applications/%{app_id}.desktop
%{_datadir}/icons/hicolor/256x256/apps/%{app_id}.png
