package player

import "testing"

// A recycled slot never returns a different section's spectrum, including
// when a track is long enough to wrap the visualizer cache.
func TestSpectrumEvictsOldChunks(t *testing.T) {
	s := newSpectrum(44100, 3*60*60*44100)
	s.acc = make([]float32, fftSize)
	s.analyze(0)
	if _, ok := s.at(0); !ok {
		t.Fatal("first chunk was not recorded")
	}
	if _, ok := s.at(-1); ok {
		t.Fatal("negative frame read the first chunk")
	}
	s.analyze(spectrumSlots)
	if _, ok := s.at(0); ok {
		t.Fatal("old frame read the new chunk")
	}
	if _, ok := s.at(spectrumSlots * fftSize); !ok {
		t.Fatal("wrapped chunk was not recorded")
	}
}
