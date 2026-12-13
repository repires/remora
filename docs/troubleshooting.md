# Troubleshooting build failures

This guide covers the most common reasons a remora build fails and what to do about each one. All paths below assume the default state root (`/etc/remora`); if you pass `--dir` to a command, substitute that directory instead.

## 1. Podman build times out or hangs

Builds run through the `remora-build.service` quadlet. The unit has a 30-minute timeout (`TimeoutStartSec=1800`); a build that exceeds it is killed by systemd and the timer records a failure exit code.

### Check the journal

```
journalctl -u remora-build.service -n 200 --no-pager
```

Look for the last failing step:

- DNF resolution errors (`No match for argument`, dependency conflicts) → see [Package conflicts](#2-package-conflicts)
- `podman build` container exits → see below.
- Nothing after `podman build` starts → the build is likely stuck on a network fetch or a hung container.

### Check podman state

```
podman ps -a
podman images localhost/remora
```

If a build container is stuck in `Exited` or `Created` state from an old run:

```
podman rm <container-id>
```

### Interrupt a hung build

```
sudo systemctl stop remora-build.service
```

Or, for a manual build:

```
sudo remora build
```

Press `Ctrl-C` to cancel. The build context under `/etc/remora/` is left intact; re-running `remora build` picks up where it left off.

### Rebuild from scratch

If the local image or cache is corrupt:

```
podman rmi localhost/remora:latest
sudo remora build
```

To clear podman's build cache entirely:

```
podman system prune
sudo remora build
```

A full prune removes all unused images and containers; only do this if you are sure nothing else on the host depends on them.

## 2. Package conflicts

When you add a package with `remora add` or edit the lockfile by hand, the next build resolves dependencies with dnf. Conflicts surface as dnf errors in the build log without naming the offending package directly.

### Find the failing package

```
journalctl -u remora-build.service -n 200 --no-pager
```

Look for lines like:

```
Error: 
 Problem: conflicting requests
  - nothing provides <package> needed by <other>
```

The package named after "needed by" is the one pulling in the conflicting dependency. The package that cannot be installed is usually the one you added most recently.

### Test resolution without building

Resolve the lockfile against the base image without running a full build:

```
sudo remora generate
```

This regenerates the Containerfile from `manifest.json` and the `build_files/` scripts. If generation succeeds but the build fails, the conflict is in dnf resolution, not in your scripts.

### Remove the conflicting package

```
sudo remora remove <package-name>
sudo remora build
```

### Edit the lockfile directly

If you prefer, edit the lockfile under `/etc/remora/` and regenerate:

```
# Inspect the current lockfile
cat /etc/remora/lockfile.json   # or the lockfile written by `remora generate`

# Remove the conflicting entry, then regenerate
sudo remora generate
sudo remora build
```

Use `remora remove` when possible; it keeps `manifest.json` and the lockfile in sync.

## 3. Build script syntax errors

Files under `/etc/remora/build_files/` run inside the image build, in the order returned by `ls` (alphabetical). A syntax error stops the build immediately.

### Find the failing script

```
journalctl -u remora-build.service -n 200 --no-pager
```

The log names the script and prints the shell error (for example `syntax error near unexpected token`).

### Syntax-check the script locally

```
bash -n /etc/remora/build_files/<script>.sh
```

`bash -n` parses the script without executing it and reports the line number of the first syntax error.

### Regenerate and rebuild

After fixing the script:

```
sudo remora generate
sudo remora build
```

### Check file permissions

Scripts must be executable; the build runs them as `root` inside the container:

```
ls -l /etc/remora/build_files/
chmod +x /etc/remora/build_files/<script>.sh
```

## 4. Inspecting the generated Containerfile

`remora` generates `/etc/remora/Containerfile` from `manifest.json` and the `build_files/` scripts. **Never edit that file by hand** — every `remora generate` or `remora build` overwrites it.

### Print the Containerfile

```
cat /etc/remora/Containerfile
```

### Regenerate it on demand

```
sudo remora generate
cat /etc/remora/Containerfile
```

### Trace a generated instruction back to its source

| Containerfile section | Source |
|---|---|
| `FROM` line | Base pin in `/etc/remora/` (written by `remora init`; refresh with `remora upgrade` or edit via `manifest.json`) |
| `COPY build_files/` / `RUN` steps | Files under `/etc/remora/build_files/` |
| `COPY system_files/` | Files under `/etc/remora/system_files/` |
| Package install steps | Lockfile produced by `remora add` / `remora remove` |

If the Containerfile looks wrong, fix the source (manifest, build_files, or lockfile) and regenerate — do not patch the Containerfile.

### Run the build steps by hand

To reproduce a build failure interactively, run the same steps podman runs:

```
sudo podman build -t localhost/remora:test -f /etc/remora/Containerfile /etc/remora
```

## 5. Timer fires but no new deployment appears

The timer (`remora-build.timer`) triggers `remora-build.service`. A successful build stages a new deployment via `remora apply`; if the built image digest matches the currently staged or booted deployment, `remora apply` skips the switch (that is the no-op path working as designed). If the timer fires and nothing changes, walk through these checks.

### Is the timer active?

```
systemctl status remora-build.timer
systemctl list-timers remora-build.timer
```

If the timer is inactive:

```
sudo systemctl enable --now remora-build.timer
```

If you previously ran `remora disable`, re-arm the triggers:

```
sudo remora enable
```

### Did the service run succeed?

```
systemctl status remora-build.service
journalctl -u remora-build.service -n 200 --no-pager
```

- `status=1/FAILURE` → see scenarios 1–3 above.
- `status=0/SUCCESS` but no new deployment → the image digest did not change. Check the built digest:

```
podman inspect localhost/remora:latest --format '{{.Digest}}'
remora status
```

If `remora status` shows the staged or booted deployment already at that digest, the build was a no-op. That is expected when neither the base image nor your packages/scripts changed.

### Did `remora apply` skip the switch?

`remora apply` prints a message when it skips because the digest is unchanged. Trigger it manually to see the reason:

```
sudo remora apply
```

### Check uupd hook

If uupd is installed, `remora init`/`enable` writes a drop-in at `/etc/systemd/system/uupd.service.d/10-remora.conf` so uupd rebuilds the local layer before its own update pass. Verify it is present:

```
cat /etc/systemd/system/uupd.service.d/10-remora.conf
```

If it is missing after `remora enable`, the uupd hook was not armed — re-run:

```
sudo remora enable
```

same as above. Conversely, after `remora disable` the drop-in is removed symmetrically; if uupd keeps rebuilding after a disable, check that the drop-in is gone:

```
ls /etc/systemd/system/uupd.service.d/
```

### Force a rebuild and switch

```
sudo remora build
sudo remora upgrade
```

`remora build` rebuilds the image; `remora upgrade` refreshes the base pin, regenerates the context, rebuilds, and applies.

## Quick reference

| Symptom | First command |
|---|---|
| Build hung or timed out | `journalctl -u remora-build.service` |
| DNF conflict | `journalctl -u remora-build.service`, then `remora remove <pkg>` |
| Script syntax error | `bash -n /etc/remora/build_files/<script>.sh` |
| Containerfile looks wrong | `cat /etc/remora/Containerfile` (fix the source, then `remora generate`) |
| Timer fires, nothing changes | `systemctl status remora-build.timer remora-build.service`, then `remora status` |
| Bad build already deployed | See [`runbooks/rollback-a-bad-remora-build.md`](../runbooks/rollback-a-bad-remora-build.md) |
