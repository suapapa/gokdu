package audio

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/go-mp3"
)

// DecodeFile reads a WAV or MP3 file into PCM.
func DecodeFile(path string) (PCM, error) {
	f, err := os.Open(path)
	if err != nil {
		return PCM{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return PCM{}, err
	}
	switch {
	case bytes.HasPrefix(raw, []byte("RIFF")):
		return decodeWAV(raw)
	case strings.EqualFold(filepath.Ext(path), ".wav"):
		return decodeWAV(raw)
	default:
		return decodeMP3(raw)
	}
}

func decodeMP3(raw []byte) (PCM, error) {
	dec, err := mp3.NewDecoder(bytes.NewReader(raw))
	if err != nil {
		return PCM{}, fmt.Errorf("decode mp3: %w", err)
	}
	pcmBytes, err := io.ReadAll(dec)
	if err != nil {
		return PCM{}, fmt.Errorf("read mp3: %w", err)
	}
	if len(pcmBytes)%2 != 0 {
		pcmBytes = pcmBytes[:len(pcmBytes)-1]
	}
	samples := make([]int16, len(pcmBytes)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(pcmBytes[i*2:]))
	}
	return PCM{SampleRate: dec.SampleRate(), Channels: 2, Samples: samples}, nil
}

func decodeWAV(raw []byte) (PCM, error) {
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return PCM{}, fmt.Errorf("not a wav file")
	}
	var (
		channels   int
		sampleRate int
		bits       int
		format     int
		data       []byte
	)
	off := 12
	for off+8 <= len(raw) {
		id := string(raw[off : off+4])
		size := int(binary.LittleEndian.Uint32(raw[off+4 : off+8]))
		off += 8
		if size < 0 || off+size > len(raw) {
			return PCM{}, fmt.Errorf("truncated wav chunk %s", id)
		}
		chunk := raw[off : off+size]
		switch id {
		case "fmt ":
			if len(chunk) < 16 {
				return PCM{}, fmt.Errorf("short wav fmt chunk")
			}
			format = int(binary.LittleEndian.Uint16(chunk[0:2]))
			channels = int(binary.LittleEndian.Uint16(chunk[2:4]))
			sampleRate = int(binary.LittleEndian.Uint32(chunk[4:8]))
			bits = int(binary.LittleEndian.Uint16(chunk[14:16]))
		case "data":
			data = chunk
		}
		off += size
		if size%2 == 1 {
			off++
		}
	}
	if format != 1 {
		return PCM{}, fmt.Errorf("wav format %d is not PCM", format)
	}
	if bits != 16 {
		return PCM{}, fmt.Errorf("wav bit depth %d is not 16", bits)
	}
	if channels < 1 || sampleRate < 1 {
		return PCM{}, fmt.Errorf("wav is missing format")
	}
	samples := make([]int16, len(data)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(data[i*2:]))
	}
	return PCM{SampleRate: sampleRate, Channels: channels, Samples: samples}, nil
}

// WriteWAV writes 16-bit PCM for fixtures and tests.
func WriteWAV(path string, pcm PCM) error {
	data := pcm.bytes()
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+len(data)))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(pcm.Channels))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(pcm.SampleRate))
	byteRate := pcm.SampleRate * pcm.Channels * 2
	_ = binary.Write(&buf, binary.LittleEndian, uint32(byteRate))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(pcm.Channels*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(data)))
	buf.Write(data)
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
