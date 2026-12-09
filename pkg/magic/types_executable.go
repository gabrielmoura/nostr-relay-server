package magic

var executableTypes = []FileType{
	{Magic: []byte("MZ"), Extension: "exe", MIME: "application/vnd.microsoft.portable-executable", Description: "DOS MZ executable file format and its descendants (including NE and PE)"},
	// Extension varies: none, .axf, .bin, .elf, .o, .out, .prx, .puff, .ko, .mod, .so
	{Magic: []byte("\x7fELF"), MIME: "application/x-elf", Description: "Executable and Linkable Format"},
	{Magic: []byte("UPX!"), Offset: 221, Description: "UPX compressed file"},
	{Magic: []byte("\xca\xfe\xba\xbe"), Extension: "class", Description: "Java class file, Mach-O Fat Binary"},
	{Magic: []byte("\xfe\xed\xfa\xce"), Description: "Mach-O binary (32-bit)"},
	{Magic: []byte("\xfe\xed\xfa\xcf"), Description: "Mach-O binary (64-bit)"},
	{Magic: []byte("\xce\xfa\xed\xfe"), Description: "Mach-O binary (reverse byte ordering scheme, 32-bit)"},
	{Magic: []byte("\xcf\xfa\xed\xfe"), Description: "Mach-O binary (reverse byte ordering scheme, 64-bit)"},
	{Magic: []byte("dex\n035\x00"), Extension: "dex", Description: "Dalvik Executable"},
	{Magic: []byte("\x00asm"), Extension: "wasm", Description: "WebAssembly binary format"},
	{Magic: []byte("\x1bLua"), Extension: "luac", Description: "Lua bytecode"},
	{Magic: []byte("NES\x1a"), Extension: "nes", Description: "Nintendo Entertainment System ROM file"},
	{Magic: []byte("\x27\x05\x19\x56"), Description: "U-Boot/uImage/Das U-Boot/Universal Boot Loader."},
}
