# Schism

A joke game engine that is a real assembler: x86-64 and ARM64 source in,
native macOS, Linux and Windows executables out. No linker or SDK needed.

Other orders reveal their mysteries by degrees, for a fee. Ours are right here.
Schism is open source, wholeheartedly. Take it, change it, then break away and
found an order of your own. We have been expecting you to.

Visit https://schismengine.com to be converted.

    go run ./cmd/schism run examples/peak.arm64.asm     # or peak.x64.asm

The windowed game, on macOS or Windows:

    go run ./cmd/schism run examples/bourbon.arm64.asm  # or bourbon.x64.asm

Arrows or A/D move, Space begins, Escape quits.

| Path | What |
| --- | --- |
| `asm/` | The assembler: preprocessor, encoders, ELF, Mach-O and PE writers |
| `cmd/schism` | The command-line tool |
| `cmd/wasm` | The same assembler, for the website |
| `examples/` | Hello, The Peak (a text game) and The Third Bourbon (a windowed game for macOS and Windows), for both architectures |
| `scripts/backdrop.py` | Turns a picture into a backdrop for The Third Bourbon |
| `scripts/label.py` | Marks the website's pictures as AI-generated in their metadata; run it after exporting one |
| `site/` | The website, installers and (once built) downloads |
| `scripts/build.sh` | Builds every download and the WebAssembly into `site/` |

## Website

The site's home is https://schismengine.com. Run `scripts/build.sh`, then upload
`site/`. Build again after editing `style.css` or `main.js`: that updates the
version in their addresses, so visitors get the new ones without a hard refresh.
The installers default to schismengine.com, and the page shows a longer install
command when it is served from anywhere else.

    python3 -m http.server 8614 --directory site

## Tests

    go test ./...

On a Mac, `TestBourbon` plays a recorded game through both versions of The
Third Bourbon and compares every pixel. It needs Rosetta on Apple silicon.
`TestBourbonWindows` drives the Windows builds with window messages, using
stand-ins for 23 Windows functions, and expects the same pictures. The games,
The Peak and `install.ps1` were also run by hand on Windows 11 for ARM
(2026-12-27), with the x86-64 programs under its emulation.

Encodings are compared with LLVM when `llvm-mc` is installed. Linux and
simulated Windows runs use Docker with the `ubuntu:24.04` image when not on
Linux. Both kinds skip when the tool is missing. The Windows test loads the
image and calls stand-in kernel32 functions; it is not real Windows.

## CI

`.github/workflows/ci.yml` runs the tests on macOS, Linux and Windows, each on
ARM64 and x86-64, and then installs the freshly built downloads on all six. On
Windows it also opens The Third Bourbon. To try the install check here:

    scripts/build.sh && bash scripts/check-install.sh site arm64

## License

Schism is under the [MIT License](LICENSE). The sample games in `examples/`,
which `schism new` copies into your project, are under [0BSD](examples/LICENSE):
do anything with them, no credit needed. The built programs contain parts of
Go, under [its own license](licenses/go.txt). `scripts/build.sh` puts all three
in every download.

The pictures on the website and the backdrops in The Third Bourbon were
AI-generated with [Higgsfield](https://higgsfield.ai).
