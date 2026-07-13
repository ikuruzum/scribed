package transcribe

import "testing"

func TestIsAudio(t *testing.T) {
	yes := []string{"a.wav", "b.MP3", "c.m4a", "d.ogg", "e.flac", "f.opus", "g.mp4", "h.webm"}
	for _, p := range yes {
		if !IsAudio(p) {
			t.Errorf("IsAudio(%q) = false, want true", p)
		}
	}
	no := []string{"notes.txt", "archive.zip", "clip", "video.mkv"}
	for _, p := range no {
		if IsAudio(p) {
			t.Errorf("IsAudio(%q) = true, want false", p)
		}
	}
}

func TestNeedsConversion(t *testing.T) {
	if needsConversion("call.wav") || needsConversion("CALL.WAV") {
		t.Error("wav files should not need conversion")
	}
	for _, p := range []string{"call.mp3", "voice.m4a", "rec.ogg"} {
		if !needsConversion(p) {
			t.Errorf("%q should need conversion", p)
		}
	}
}
