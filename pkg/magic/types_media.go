package magic

var (
	riff = []byte("RIFF")
	ebml = []byte("\x1a\x45\xdf\xa3")
)

var mediaTypes = []FileType{
	{Magic: []byte("ftyp3g"), Offset: 4, Extension: "3gp", Description: "3GPP and 3GPP2 multimedia files"},
	{Magic: []byte("ftyp"), Offset: 4, Extension: "mp4", MIME: "video/mp4", Description: "ISO Base Media file (MPEG-4)"},
	{Magic: riff, also: []signature{{8, []byte("WAVE")}}, Extension: "wav", Description: "Waveform Audio File Format"},
	{Magic: riff, also: []signature{{8, []byte("AVI ")}}, Extension: "avi", Description: "Audio Video Interleave video format"},
	{Magic: ebml, Extension: "mkv", MIME: "video/x-matroska", Description: "Matroska media container"},
	{Magic: ebml, also: []signature{{31, []byte("webm")}}, Extension: "webm", MIME: "video/webm", Description: "WebM video"},
	{Magic: []byte("OggS"), Extension: "ogg", Description: "Ogg, an open source media container format"},
	{Magic: []byte("\xff\xfb"), Extension: "mp3", Description: "MPEG-1 Layer 3 file without an ID3 tag or with an ID3v1 tag"},
	{Magic: []byte("ID3"), Extension: "mp3", Description: "MP3 file with an ID3v2 container"},
	{Magic: []byte("\xff\xf1"), Extension: "aac", MIME: "audio/aac", Description: "AAC Audio"},
	{Magic: []byte("\xff\xf9"), Extension: "aac", MIME: "audio/aac", Description: "AAC ADTS Audio"},
	{Magic: []byte("fLaC"), Extension: "flac", Description: "Free Lossless Audio Codec"},
	{Magic: []byte("MThd"), Extension: "mid", Description: "MIDI sound file"},
	{Magic: []byte("\x30\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c"), Extension: "asf", Description: "Advanced Systems Format"},
	{Magic: []byte("MLVI"), Extension: "mlv", Description: "Magic Lantern Video file"},
	{Magic: []byte("G"), Extension: "ts", Description: "MPEG Transport Stream (MPEG-2 Part 1)"},
	{Magic: []byte("\x00\x00\x01\xba"), Extension: "m2p", Description: "MPEG Program Stream (MPEG-1 Part 1 and MPEG-2 Part 1)"},
	{Magic: []byte("\x00\x00\x01\xb3"), Extension: "mpg", Description: "MPEG Program Stream"},
	{Magic: []byte("CWS"), Extension: "swf", Description: "flash .swf"},
	{Magic: []byte("FWS"), Extension: "swf", Description: "flash .swf"},
	{Magic: []byte("EMX2"), Extension: "ez2", Description: "Emulator Emaxsynth samples"},
	{Magic: []byte("EMU3"), Extension: "ez3", Description: "Emulator III synth samples"},
}
