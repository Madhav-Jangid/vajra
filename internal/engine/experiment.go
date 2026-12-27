package engine

import "strings"

// Temporary: switches off features that still need a match to confirm them.
// Set it when building with -ldflags "-X vajra/internal/engine.experiment=nt".
var experiment = ""

var (
	stageTwoNull = strings.Contains(experiment, "n") // null move and static pruning as before
	StageTwoTime = strings.Contains(experiment, "t") // time management as before
)
