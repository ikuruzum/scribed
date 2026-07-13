package main

import (
	"fmt"
	"os"
)

// exampleConfig is the starter config written by `scribed init`.
const exampleConfig = `# scribed configuration

watch_dir: ./recordings     # 'scribed watch' monitors this folder
output_dir: ./transcripts   # .txt/.srt/.json artifacts are written here
db_path: ./scribed.db       # SQLite database + full-text index

whisper:
  binary: whisper-cli       # whisper.cpp executable on your PATH
  model: models/ggml-base.bin
  language: auto            # or a code like "tr", "en"
  ffmpeg: ffmpeg            # used to convert mp3/m4a/... to the WAV whisper needs
  extra_args: []            # e.g. ["-t", "4"] for 4 threads

# Optional LLM summary pass (off by default). Enable with --summarize.
# The API key is read from $SCRIBED_API_KEY if left blank.
summarize:
  enabled: false
  base_url: https://api.openai.com/v1
  api_key: ""
  model: gpt-4o-mini
  prompt: "Summarize the following transcript. List key points and any action items."
`

func writeExampleConfig(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists; refusing to overwrite", path)
	}
	if err := os.WriteFile(path, []byte(exampleConfig), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", path)
	return nil
}
