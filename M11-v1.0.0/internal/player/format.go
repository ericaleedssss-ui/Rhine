// Adapted from Cloudy v1.3.3 (AGPL-3.0).
package player

// UnsupportedError is audio in a format the player cannot decode. The MP3
// decoder, given it, read the whole file looking for a frame and failed,
// and the song was fetched again and again: it stayed "loading" (AAC from
// a viewer's cloud drive, 1.3.2). Such a song is skipped.
type UnsupportedError struct {
	Format string
}

func (e *UnsupportedError) Error() string {
	return "暂不支持播放 " + e.Format + " 格式的音频"
}

// otherFormat names the format of audio starting with head when it is one
// the player knows it cannot decode, or is "".
func otherFormat(head []byte) string {
	switch {
	case len(head) >= 8 && string(head[4:8]) == "ftyp":
		return "AAC (M4A)"
	case len(head) >= 2 && head[0] == 0xff && head[1]&0xf6 == 0xf0:
		// ADTS: the sync word with its layer bits zero, which MP3's never are.
		return "AAC"
	case len(head) >= 4 && string(head[:4]) == "OggS":
		return "OGG"
	case len(head) >= 12 && string(head[8:12]) == "WAVE" &&
		(string(head[:4]) == "RIFF" || string(head[:4]) == "RF64" || string(head[:4]) == "BW64"):
		return "WAV"
	case len(head) >= 12 && string(head[:4]) == "FORM" && (string(head[8:12]) == "AIFF" || string(head[8:12]) == "AIFC"):
		return "AIFF"
	case len(head) >= 4 && (string(head[:4]) == "wvpk" || string(head[:4]) == "MAC "):
		return "无损压缩（APE/WV）"
	case len(head) >= 4 && string(head[:4]) == "DSD ":
		return "DSD"
	case len(head) >= 4 && string(head[:4]) == "FRM8":
		return "DSD"
	case len(head) >= 4 && head[0] == 0x30 && head[1] == 0x26 && head[2] == 0xb2 && head[3] == 0x75:
		return "WMA"
	}
	return ""
}
