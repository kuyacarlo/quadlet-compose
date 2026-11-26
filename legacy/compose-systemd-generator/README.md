# quadlet-compose-generator

`quadlet-compose` manages Podman Compose projects through systemd user services.
Its generator, `quadlet-compose-generator`, discovers Compose YAML files and
generates a systemd service unit for each project, so you can manage Compose
projects with `systemctl --user`.

The project is maintained by [kuyacarlo](https://github.com/kuyacarlo).

## How it works

systemd invokes the generator during user manager startup and reload:

```text
quadlet-compose-generator <normal-dir> [early-dir] [late-dir]
```

The generator scans `~/.config/containers/compose/` (or the directory set by
`QUADLET_COMPOSE_DIR`) recursively for `*.yml` and `*.yaml` files. It writes a
`.service` unit for each Compose project and links each unit from
`default.target.wants` so it starts with the user's default target.

Each generated unit:

- Creates missing external Podman networks before startup
- Runs `podman compose up -d` on start
- Runs `podman compose down` on stop (or `stop` — see below)
- Supports reload through `podman compose up -d --force-recreate`

## What these units do NOT do

Generated units are `Type=oneshot` + `RemainAfterExit=yes` wrappers. systemd
records whether `podman compose up -d` returned 0 **once** — it does not track
container health afterwards. A unit can show `active (exited)` while its
containers crash-loop; `systemctl status` is not a health check. Container
restarts are governed entirely by the `restart:` policy in the compose file.

`systemctl stop <unit>` runs `podman compose down`, which **removes** the
project's containers (and can affect sibling containers sharing a pod). Use
`x-quadlet-compose-stop: stop` if you want stop to leave containers in place.

## Compose file options

Top-level extension fields in the compose YAML:

```yaml
name: myapp                    # unit + project name (recommended always)
x-quadlet-compose-disable: true  # generate unit, but do not autostart it
x-quadlet-compose-stop: stop     # ExecStop uses 'compose stop' instead of 'down'
```

Unit names are sanitized to `[a-zA-Z0-9_-]`; two files resolving to the same
unit name — the first one wins, the rest are skipped with a warning.

To disable autostart without editing the compose file, mask the unit:

```bash
mkdir -p ~/.config/systemd/user
ln -s /dev/null ~/.config/systemd/user/<name>.service
systemctl --user daemon-reload
```

The generator detects the mask and omits the `default.target.wants` symlink.

Always set a top-level `name:` in compose files. Without it, `podman compose`
derives the project name from the **directory**, so multiple compose files in
one directory silently share a project (and pod) namespace.

## Install

Build and install the generator into the systemd user generator directory:

```bash
make install
systemctl --user daemon-reload
```

`make install` places `quadlet-compose-generator` in
`~/.config/systemd/user-generators/`.

## Build and test

```bash
make build
make test
```

## Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `QUADLET_COMPOSE_DIR` | `$HOME/.config/containers/compose/` | Directory to scan for Compose YAML files |
| `HITCH_COMPOSE_DIR` | — | Legacy alias, used only when `QUADLET_COMPOSE_DIR` is unset |

## License

MIT
