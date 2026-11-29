# Stability

From 1.0, ambivox follows [semantic versioning](https://semver.org). What this
page lists as stable changes incompatibly only in a new major version; a minor
version may add to it, a patch version only fixes it.

## Stable

- **The signalling WebSocket** at `/ws`: the message types, their fields and
  what they mean, the close codes and the rules of
  [PROTOCOL.md](PROTOCOL.md#browser--server). New message types and new fields
  may appear; a client ignores what it does not know.
- **The HTTP endpoints** of [OPERATIONS.md](OPERATIONS.md#endpoints), the
  status codes they answer with and the keys of the `/config` JSON.
- **The options** of `ambivox` and `ambivox-media`: every flag, its
  environment variable, its default and its meaning
  ([OPERATIONS.md](OPERATIONS.md#configuration)), and the `serve`, `synth`,
  `listen`, `bench` and `info` commands.
- **The metrics**: their names, types and meaning
  ([OPERATIONS.md](OPERATIONS.md#metrics)), including the engine counters
  re-exported as `ambivox_engine_*`.
- **The model directory**: its layout, the file names it expects and the
  profiles `light`, `balanced` and `quality`.
- **The data directory**: an invitation link or a certificate kept by one
  version keeps working with the next.
- **The C ABI** of `engine/include/ambivox/engine.h`, version
  `AMBIVOX_ABI_VERSION` 1. Functions are not removed or changed; new ones may
  be added. `ambivox_config` only grows at the end, and a program sets its
  `size` field to `sizeof(ambivox_config)` so that a newer library knows which
  fields it was given.
- **The Docker images and `compose.yaml`**: the image names and tags, the
  volumes and the variables read from `.env`.
- **The installer**: the one-line command, the `~/ambivox` directory and the
  commands of `~/ambivox/ambivox`.

## Not stable

- **The engine protocol** between `ambivox` and `ambivox-media`. Both come
  from the same release and refuse a peer that speaks another version.
- The Rust crates and the Go packages: they are not libraries for others.
- Log messages, the text of error messages, the output of `bench` and the
  wording of the web client.
- Which models a profile uses and what they produce: a new version may pick a
  better model, and translations, voices and timings change with it.

## Changing a stable part

A renamed flag, variable or metric keeps its old name as well, with a warning
in the log, for at least one minor version; it goes away only in the next
major one. Every change to a stable part is listed in
[CHANGELOG.md](../CHANGELOG.md).

## How it is checked

The test suites fail when the code and these documents disagree:

- every flag and variable of `ambivox` and `ambivox-media` is in
  OPERATIONS.md, every documented one exists, and each variable changes the
  flag it is paired with;
- every metric `/metrics` serves is documented, and every documented one is
  served, the engine counters included;
- every documented endpoint answers, and `/config` has exactly its keys;
- the layout of `ambivox_config`, the status codes and `AMBIVOX_ABI_VERSION`
  are what this page says, and a larger `ambivox_config` from a newer program
  is accepted;
- the engine protocol matches the shared vectors in
  `testdata/protocol_vectors.txt`, from both Rust and Go.
