package vanilla

import (
	"github.com/helix-bedrock/helix-data/commandenum"
	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix/command"
)

// /gametest as BDS 1.26.70 has it. Running tests needs @minecraft/server-gametest, which Helix
// does not have yet.

var gameTestSpec = command.Spec{
	Name: commandname.Gametest, Permission: command.GameDirectors,
	Overloads: []command.Runnable{
		gameTestRunThis{}, gameTestRun{}, gameTestRunFull{}, gameTestRunSet{},
		gameTestRunSetUntilFail{}, gameTestClearAll{}, gameTestPos{}, gameTestCreate{},
		gameTestRunThese{}, gameTestStopAll{},
	},
}

type gameTestModeRunThis string

func (gameTestModeRunThis) Type() string { return commandenum.GameTestModeRunThis }

type gameTestModeRun string

func (gameTestModeRun) Type() string { return commandenum.GameTestModeRun }

type gameTestModeRunSet string

func (gameTestModeRunSet) Type() string { return commandenum.GameTestModeRunSet }

type gameTestModeRunSetUntilFail string

func (gameTestModeRunSetUntilFail) Type() string { return commandenum.GameTestModeRunSetUntilFail }

type gameTestModeClearAll string

func (gameTestModeClearAll) Type() string { return commandenum.GameTestModeClearAll }

type gameTestModeShowPosition string

func (gameTestModeShowPosition) Type() string { return commandenum.GameTestModeShowPosition }

type gameTestModeCreateTest string

func (gameTestModeCreateTest) Type() string { return commandenum.GameTestModeCreateTest }

type gameTestRunNearbyTests string

func (gameTestRunNearbyTests) Type() string { return commandenum.GameTestRunNearbyTests }

type gameTestStopTests string

func (gameTestStopTests) Type() string { return commandenum.GameTestStopTests }

type gameTestName string

func (gameTestName) Type() string { return commandenum.GameTestName }

func (gameTestName) Dynamic() {}

type gameTestTag string

func (gameTestTag) Type() string { return commandenum.GameTestTag }

func (gameTestTag) Dynamic() {}

type gameTestRunThis struct {
	Mode gameTestModeRunThis
}

type gameTestRun struct {
	Mode          gameTestModeRun
	TestName      gameTestName `cmd:"testName"`
	RotationSteps command.Optional[int32]
}

type gameTestRunFull struct {
	Mode          gameTestModeRun
	TestName      gameTestName `cmd:"testName"`
	StopOnFailure bool
	RepeatCount   int32
	RotationSteps command.Optional[int32]
}

type gameTestRunSet struct {
	Mode gameTestModeRunSet
	Tags command.Text `cmd:"tag list (optional flags 'withoutTags' and 'rotationSteps')"`
}

type gameTestRunSetUntilFail struct {
	Mode          gameTestModeRunSetUntilFail
	Tag           command.Optional[gameTestTag]
	RotationSteps command.Optional[int32]
}

type gameTestClearAll struct {
	Mode gameTestModeClearAll
}

type gameTestPos struct {
	Mode gameTestModeShowPosition
}

type gameTestCreate struct {
	Mode     gameTestModeCreateTest
	TestName string `cmd:"testName"`
	Width    command.Optional[int32]
	Height   command.Optional[int32]
	Depth    command.Optional[int32]
}

type gameTestRunThese struct {
	Mode gameTestRunNearbyTests
}

type gameTestStopAll struct {
	Mode gameTestStopTests
}

func (gameTestRunThis) Run(_ command.Source, out *command.Output)         { noGameTest(out) }
func (gameTestRun) Run(_ command.Source, out *command.Output)             { noGameTest(out) }
func (gameTestRunFull) Run(_ command.Source, out *command.Output)         { noGameTest(out) }
func (gameTestRunSet) Run(_ command.Source, out *command.Output)          { noGameTest(out) }
func (gameTestRunSetUntilFail) Run(_ command.Source, out *command.Output) { noGameTest(out) }
func (gameTestClearAll) Run(_ command.Source, out *command.Output)        { noGameTest(out) }
func (gameTestPos) Run(_ command.Source, out *command.Output)             { noGameTest(out) }
func (gameTestCreate) Run(_ command.Source, out *command.Output)          { noGameTest(out) }
func (gameTestRunThese) Run(_ command.Source, out *command.Output)        { noGameTest(out) }
func (gameTestStopAll) Run(_ command.Source, out *command.Output)         { noGameTest(out) }

func noGameTest(out *command.Output) {
	out.Error("GameTest is not enabled on this server")
}
