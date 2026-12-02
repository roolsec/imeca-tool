# Embedded PDF Fonts

This directory contains TrueType fonts embedded into the binary at compile time via `//go:embed` for generating PDF reports:

- `LiberationSans-Regular.ttf`
- `LiberationSans-Bold.ttf`

## License

The Liberation Sans fonts are licensed under the **SIL Open Font License, Version 1.1** (OFL-1.1).
Copyright (c) 2012 Red Hat, Inc. with Reserved Font Name Liberation.
Upstream repository: https://github.com/liberationfonts/liberation-fonts

## Replacing Fonts

If you need a different font family or character coverage for PDF exports:
1. Replace `LiberationSans-Regular.ttf` and `LiberationSans-Bold.ttf` with your preferred TrueType fonts.
2. Ensure the TTF files support unicode ranges required by your language dictionaries.
3. Rebuild the application: `go build -o imeca-tool ./cmd/imeca-tool`.
