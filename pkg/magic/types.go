package magic

import "slices"

// Types lists the built-in file types. Changing it at runtime does not affect
// Lookup; use NewDetector for custom sets.
var Types = slices.Concat(
	archiveTypes,
	imageTypes,
	mediaTypes,
	documentTypes,
	executableTypes,
	systemTypes,
)
