# Zap

Zap is a cross-platform package manager written in Go for installing self-contained apps laid out as described by the [App Bundle File System Layout Specification](https://everyhue.me/app-bundle-spec/).

Goals:

* We want cross-platform and cross-distro packaging that just works. It has no external dependencies other than the cross-compiled native golang binary itself.
* We want to make the process of building a package as simple as uploading a github repo.
* We want to encourage the proliferation of self-contained apps. Files should not be sprayed across the file-system hierarchy.
* We want to replace `curl install.sh | sh` with a more formalized package management system that just works across all distros and platforms.

## Install

Install `zap` with this script.

```
curl -fsSL https://raw.githubusercontent.com/huyng/zap/main/install.sh | sh
```

This downloads and unpack's the latest bundle package for zap into `~/.apps/io.github.huyng.zap` and creates a symlink for `~/.apps/io.github.huyng.zap/contents/bin/zap` into `~/.local/bin`

## Usage

```
# install a bundle or a github url
zap install <archive|github-url>

# show all installed app bundles and where they came from
zap list

# update a bundle or all bundles
zap update <id> | --all

# remove an app bundle
zap remove <id>

# create a bundle from <dir> for release
zap bundle <dir>
```

### Where things go

Zap installs bundle packages into one of two locations: `~/.apps` for the default user-scoped installations, and `/opt/apps` for system-scoped installations.

Upon installation, if the bundle package contains an entrypoint, `zap` automatically create symlinks for the bundle's entrypoint into `~/.local/bin` and into `/usr/local/bin` for systemwide installation.

| Scope | App roots | Linked executables |
| --- | --- | --- |
| user (default) | `$APP_HOME` or `~/.apps` | `~/.local/bin` |
| system (`--system`) | `/opt/apps` | `/usr/local/bin` |

### What can be installed

From a simple git repo to pre-packaged binary distribution bundles, zap provides a smooth onramp for installing all of these project shapes:

- **A GitHub repository** - Any git repo can be installed. The head of the default branch is downloaded, wrapped into a bundle and installed.

  ```
  zap install https://github.com/foo/bar
  ```

- **A GitHub release** - the platform asset is downloaded, wrapped into a bundle
  and installed:

  ```
  zap install https://github.com/neovim/neovim/releases/tag/v0.12.2
  ```

- **A bundle archive** - Any `.tar.gz`, `.tgz` or `.zip` holding an app root at
  its top level, conforming to the [App Bundle File System Layout](https://everyhue.me/app-bundle-spec/):
  `app.toml` beside `contents/`, with no `<id>/` wrapper.

  ```
  # install a pre-packaged bundle from local filesystem
  zap install example.tar.gz

  # install a pre-packed bundle from website
  zap install http://example.com/foo/bar.tar.gz
  ```


### Removing bundles

`zap remove <id>`

The command above deletes the app located at `<id>` but retains user data inside its `data/` folder.

`zap remove --purge <id>`

The command above deletes everything including user data.

### Updating installed bundles

Bundles installed via github releases or github urls may be updated to the latest release or url using:

`zap update <id>`

example:

```
zap update io.github.huyng.zap
```

All updatable bundles can be updated with the following:

```
zap update --all
```

A Github `release` source updates to the repository's latest release.  A Github `repo` source updates to the latest commit of the default branch.

Neither is pinned by the version you installed: a release install tracks the
latest release, and a repo install tracks the branch head. The receipt's `ref`
records the tag or commit you asked for, so it stays `v0.1.1` after `update` has
moved you to a newer release — a record of what was installed, not a promise to
stay there. The full rules, including what happens to `data/` and when an
upgrade is refused, are in the [docs](https://huyng.github.io/zap#updating).

### Publishing a bundle

`zap bundle <dir>` packs a directory tree into an archive you can publish as a release
asset, and that `zap install` can unpack and install.

The directory tree may take either of two forms: a bundle root (`app.toml` beside
`contents/`), or a flat source tree (`app.toml` beside the files themselves). Zap
moves `app.toml` to the right place when it generates the bundle, and the archive
always holds an app root at its top level:

```
app.toml
contents/bin/zap
```

```
$ zap bundle build --out dist --os linux --arch arm64 --version v1.0.0
packing build (4 paths)
bundled io.github.huyng.zap v1.0.0
  archive: dist/io.github.huyng.zap-linux-arm64.tar.gz
  checksum: dist/io.github.huyng.zap-linux-arm64.tar.gz.sha256sum
  entrypoint: bin/zap
```

The archive is named `<id>-<os>-<arch>`, taken from the manifest and the two
platform flags, because `zap install <release-url>` picks an asset by reading the
platform out of the file name. The naming rules are in the
[docs](https://huyng.github.io/zap#naming), next to everything else about
releases.

Two things happen besides packing. `--version` records the version you pass in
the archive's `app.toml`, so a release build does not have to rewrite the
manifest first. And a `.sha256sum` is written beside the archive, so the pair is
a finished release asset.

It is the project's responsibility to compile the code and to author `app.toml`. `zap bundle` packs it:

```make
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.0.0)

bundle:
	rm -rf build
	mkdir -p build/contents/bin
	GOOS=linux GOARCH=arm64 go build -trimpath -o build/contents/bin/zap .
	cp app.toml build/app.toml
	zap bundle build --out dist --os linux --arch arm64 --version $(VERSION)
```

Upload `dist/*.tar.gz` and `dist/*.sha256sum` to a GitHub release, and anyone can
install the result with `zap install <release-url>`.

## Further documentation

* [Homepage & Docs](https://huyng.github.io/zap)
* [DEVELOPMENT.md](DEVELOPMENT.md)
