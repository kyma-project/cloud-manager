package feature

const exposeDataFlagName = "exposeData"

var ExposeData = newGate(exposeDataFlagName,
	"Exposed data",
	"Reading the exposed data of a runtime's Scope",
)
