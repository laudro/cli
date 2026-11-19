# laudro CLI

`laudro` is the command line tool for Laudro. Laudro is a backend for restaurant websites: menu,
opening hours, booking requests and contact forms.

This repository holds the release binaries only. It has no source code.

## Install

macOS and Linux: run the install script from the Laudro developers site:

```sh
curl -fsSL https://<developers-site>/install.sh | sh
```

The script downloads the archive for your system from the
[latest release](https://github.com/cloudexp-io/laudro-cli/releases/latest), checks the sha256
against `checksums.txt` and puts `laudro` in `~/.local/bin`. It needs no root rights.

Options:

- `LAUDRO_VERSION=1.2.3` installs one version. The default is the latest release.
- `LAUDRO_INSTALL_DIR=/some/dir` puts the binary in a different folder.

Windows: download `laudro_windows_amd64.zip` or `laudro_windows_arm64.zip` from the
[releases page](https://github.com/cloudexp-io/laudro-cli/releases) and put `laudro.exe` on your
`PATH`.

## Start a site

```sh
laudro auth login
laudro restaurants create --demo --name "My test restaurant"
laudro init my-site --restaurant <id>
cd my-site
laudro doctor
```

`laudro init` writes a Next.js site with a working `.env.local`, an `AGENTS.md` and a Laudro skill
for coding agents. Then you, or your coding agent, build the site.

Run `laudro --help` to see every command.

## Releases

Each release has one archive per system (`laudro_<os>_<arch>.tar.gz`, `.zip` on Windows) and a
`checksums.txt` file with the sha256 of each archive.

## License

MIT. See [LICENSE](LICENSE).
