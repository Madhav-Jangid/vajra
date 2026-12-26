package engine

import "strings"

// Temporary: features under test, chosen when building with
// -ldflags "-X vajra/internal/engine.experiment=abc". None are on by default,
// until matches show that they help.
var experiment = ""

var (
	expCheck        = strings.Contains(experiment, "a")
	expMalus        = strings.Contains(experiment, "b")
	expLMR          = strings.Contains(experiment, "c")
	expNull         = strings.Contains(experiment, "d")
	expPrune        = strings.Contains(experiment, "e")
	expIIR          = strings.Contains(experiment, "f")
	expAspiration   = strings.Contains(experiment, "g")
	ExpTime         = strings.Contains(experiment, "h")
	expCaptures     = strings.Contains(experiment, "i")
	expContinuation = strings.Contains(experiment, "j")
	expSingular     = strings.Contains(experiment, "k")
	expCorrection   = strings.Contains(experiment, "l")
	expVoting       = strings.Contains(experiment, "m")
)
