package magic

// systemTypes groups captures, disk images, data stores and miscellaneous formats.
var systemTypes = []FileType{
	{Magic: []byte("\xa1\xb2\xc3\xd4"), Extension: "pcap", Description: "Libpcap File Format"},
	{Magic: []byte("\xd4\xc3\xb2\xa1"), Extension: "pcap", Description: "Libpcap File Format"},
	{Magic: []byte("\x0a\x0d\x0d\x0a"), Extension: "pcapng", Description: "PCAP Next Generation Dump File Format"},
	{Magic: []byte("SQLite format 3\x00"), Extension: "sqlite", Description: "SQLite Database"},
	{Magic: []byte("SP01"), Extension: "bin", Description: "Amazon Kindle Update Package"},
	{Magic: []byte("\xfe\xed\xfe\xed"), Description: "JKS JavakeyStore"},
	{Magic: []byte("\x30\x82"), Extension: "der", Description: "DER encoded X.509 certificate"},
	{Magic: []byte("$SDI0001"), Description: "System Deployment Image, a disk image format used by Microsoft"},
	{Magic: []byte("CD001"), Offset: 0x8001, Extension: "iso", Description: "ISO9660 CD/DVD image file"},
	{Magic: []byte("KDM"), Extension: "vmdk", Description: "VMDK files"},
	{Magic: []byte("ER\x02\x00\x00\x00"), Extension: "toast", Description: "Roxio Toast disc image file, also some .dmg files"},
	{Magic: []byte("\x8bER\x02\x00\x00\x00"), Extension: "toast", Description: "Roxio Toast disc image file, also some .dmg files"},
	{Magic: []byte("\x78\x01\x73\x0d\x62\x62\x60"), Extension: "dmg", Description: "Apple Disk Image file"},
	{Magic: []byte("PMOCCMOC"), Extension: "dat", Description: "Windows Files And Settings Transfer Repository"},
	{Magic: []byte("TAPE"), Description: "Microsoft Tape Format"},
	{Magic: []byte("tox3"), Extension: "tox", Description: "Open source portable voxel file"},
	{Magic: []byte("ORC"), Extension: "orc", Description: "Apache ORC (Optimized Row Columnar) file format"},
	{Magic: []byte("Obj\x01"), Extension: "avro", Description: "Apache Avro binary file format"},
	{Magic: []byte("SEQ6"), Extension: "rc", Description: "RCFile columnar file format"},
	{Magic: []byte("PAR1"), Description: "Apache Parquet columnar file format"},
	{Magic: []byte("book\x00\x00\x00\x00mark\x00\x00\x00\x00"), Extension: "alias", Description: "macOS file Alias (Symbolic link)"},
	{Magic: []byte("[ZoneTransfer]"), Extension: "Identifier", Description: "Microsoft Zone Identifier for URL Security Zones"},
	{Magic: []byte("\x20\x02\x01\x62\xa0\x1e\xab\x07\x02\x00\x00\x00"), Extension: "tde", Description: "Tableau Datasource"},
	{Magic: []byte("d8:"), Extension: "torrent", MIME: "application/x-bittorrent", Description: "Torrent File"},
}
