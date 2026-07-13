# scribed

[![ci](https://github.com/ikuruzum/scribed/actions/workflows/ci.yml/badge.svg)](https://github.com/ikuruzum/scribed/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ikuruzum/scribed.svg)](https://pkg.go.dev/github.com/ikuruzum/scribed)

**Self-hosted speech-to-text pipeline.** Drop audio into a folder — or hand it a
file — and `scribed` transcribes it with [whisper.cpp](https://github.com/ggerganov/whisper.cpp),
stores the result in SQLite, and makes every transcript full-text searchable
from the command line. An optional LLM pass can summarize each recording.

Works with **WAV, MP3, M4A, OGG, FLAC, OPUS, MP4 and WebM** — non-WAV inputs are
converted automatically via `ffmpeg`.

No cloud, no cgo, one static binary.

> **Why:** I originally built a version of this at work to automatically turn
> call-center recordings into searchable text. `scribed` is a clean-room,
> open-source take on that pipeline.

## Pipeline

```text
  recordings/                     whisper.cpp                 SQLite + FTS5
  ┌───────────┐   watch / CLI   ┌──────────────┐  txt/srt   ┌──────────────┐
  │  *.wav    │ ──────────────► │ transcribe   │ ─────────► │  transcripts │
  │  *.mp3 …  │                 │  (shell-out) │  +json     │  + fts index │
  └───────────┘                 └──────┬───────┘            └──────┬───────┘
                                       │ optional                  │
                                       ▼                           ▼
                                 ┌──────────┐              scribed search "…"
                                 │ LLM sum. │              scribed list
                                 └──────────┘
```

## Install

```sh
go install github.com/ikuruzum/scribed/cmd/scribed@latest
```

You also need a `whisper.cpp` binary on your `PATH` and a model file:

```sh
# build whisper.cpp and download a model (see its README for details)
git clone https://github.com/ggerganov/whisper.cpp && cd whisper.cpp
cmake -B build && cmake --build build -j --config Release
./models/download-ggml-model.sh base
```

## Quick start

```sh
# 1. write a starter config
scribed init

# 2. point whisper.binary / whisper.model at your install (edit scribed.yaml)

# 3. transcribe a single file (wav, mp3, m4a, … — non-wav needs ffmpeg) …
scribed transcribe ./call.mp3

# … or a whole folder
scribed transcribe ./recordings

# 4. or run continuously: transcribe anything dropped into watch_dir
scribed watch

# 5. search everything you've transcribed
scribed search "invoice"
scribed list
```

Example search output:

```text
ID  WHEN              SOURCE      MATCH
7   2026-07-13 14:02  call.wav    … asked about the [invoice] total and tax …
3   2026-07-11 09:30  followup.m4a … resend the [invoice] by email …
```

## Configuration

`scribed init` writes a commented `scribed.yaml`:

```yaml
watch_dir: ./recordings
output_dir: ./transcripts
db_path: ./scribed.db

whisper:
  binary: whisper-cli
  model: models/ggml-base.bin
  language: auto          # or "tr", "en", …
  extra_args: []          # e.g. ["-t", "4"]

summarize:
  enabled: false          # opt-in; enable with --summarize
  base_url: https://api.openai.com/v1
  api_key: ""             # or set $SCRIBED_API_KEY
  model: gpt-4o-mini
  prompt: "Summarize the following transcript. List key points and any action items."
```

### Optional summaries

Any OpenAI-compatible endpoint works (OpenAI, a local llama.cpp server, etc.):

```sh
export SCRIBED_API_KEY=sk-…
scribed transcribe ./call.wav --summarize
```

## Supported formats

`.wav` is passed straight to whisper.cpp. Other formats — `.mp3`, `.m4a`,
`.ogg`, `.flac`, `.opus`, `.mp4`, `.webm` — are transparently converted to the
16 kHz mono WAV whisper needs, using `ffmpeg`. Install ffmpeg to use them:

```sh
scribed transcribe ./call.mp3   # converted automatically, then transcribed
```

## Design notes

- **Shells out to whisper.cpp** instead of binding it, so any build/model works
  and the transcription engine can be swapped without touching Go code.
- **Transparent ffmpeg conversion** for non-WAV inputs; WAV takes a fast path.
- **Pure-Go SQLite** ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite))
  with an **FTS5** index — no cgo, trivial cross-compilation.
- **Debounced folder watching** so partially-copied uploads aren't transcribed
  mid-write.
- Summaries are strictly opt-in; the core pipeline never needs network access.

## Roadmap

- [ ] Speaker diarization pass
- [ ] `serve` mode with a small web UI over the search index
- [ ] Pluggable ingest sources (SFTP / telephony provider APIs)
- [ ] Configurable output formats (VTT)

## License

MIT — see [LICENSE](LICENSE).
