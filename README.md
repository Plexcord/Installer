# Plexcord Installer

The Plexcord Installer allows you to install [Plexcord, the mod that takes Discord to the next level.](https://github.com/MutanPlex/Plexcord)

![installer](https://github.com/user-attachments/assets/171d3d67-8e68-487a-9cd5-4c35ddad02ea)

## Usage

See https://plexcord.club/download

## Building from source

### Prerequisites

- [Go](https://go.dev/doc/install) >= 1.27.3
- The GUI uses cgo, so it needs a C compiler (the CLI does not):
  - Windows: [MSYS2](https://www.msys2.org/) with `mingw-w64-x86_64-gcc`
  - macOS: Xcode Command Line Tools (`xcode-select --install`)
  - Linux: `gcc` plus OpenGL/X11 headers, e.g. `libgl1-mesa-dev xorg-dev` (debian)

### Building

#### Install dependencies

```sh
go mod tidy
```

Build with `make` if you can. It injects git version info and sets useful build flags. Raw `go build` works too if you just want a working binary without installing make.

#### Build the GUI

`make` or `CGO_ENABLED=1 go build`

#### Build the CLI

`make CLI=1` or `go build -tags cli`
