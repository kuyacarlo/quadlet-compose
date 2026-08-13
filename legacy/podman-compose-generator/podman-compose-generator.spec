%global debug_package %{nil}

Name:           podman-compose-generator
Version:        0.2.0
Release:        1%{?dist}
Summary:        Systemd user generator for Podman Compose files
License:        MIT
URL:            https://github.com/kuyacarlo/podman-compose-generator
Source0:        %{name}-%{version}.tar.gz
BuildRequires:  golang >= 1.22
BuildRequires:  git
Provides:       bundled(golang(*))

%description
podman-compose-generator is a systemd user generator that auto-discovers Podman
Compose files in ~/.config/containers/compose/ and generates systemd service
units on daemon-reload. Companion to quadlet-compose.

%prep
%autosetup -n %{name}-%{version}

%build
export GOFLAGS="-mod=vendor"
export GOTOOLCHAIN=local
go build -o %{name} -ldflags "-s -w -X main.version=%{version}" .

%install
install -Dpm 0755 %{name} %{buildroot}%{_prefix}/lib/systemd/user-generators/%{name}
install -Dpm 0644 %{name}.1 %{buildroot}%{_mandir}/man1/%{name}.1

%check
export GOFLAGS="-mod=vendor"
export GOTOOLCHAIN=local
go test ./...

%files
%license LICENSE
%{_prefix}/lib/systemd/user-generators/%{name}
%{_mandir}/man1/%{name}.1*

%changelog
* Fri Aug 14 2026 kuyacarlo <kuyacarlo@users.noreply.github.com> - 0.2.0-1
- Rename from complet-generator to podman-compose-generator

* Sun Aug 02 2026 kuyacarlo <kuyacarlo@users.noreply.github.com> - 0.2.0-1
- Add --no-kmsg-log flag (like podman-user-generator)
- Scan multiple source directories (~/.config, /etc, $XDG_RUNTIME_DIR)
- Use podman compose without absolute path (let PATH resolve)
- First-seen name wins for duplicate compose files across dirs

* Sun Aug 02 2026 kuyacarlo <kuyacarlo@users.noreply.github.com> - 0.1.1-1
- Add CLI flags: --help, --version, -v, --dryrun, --user
- Add [Install] WantedBy=default.target to generated units
- Add man page

* Sun Aug 02 2026 kuyacarlo <kuyacarlo@users.noreply.github.com> - 0.1.0-1
- Initial package
