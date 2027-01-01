package vanilla

import (
	"github.com/helix-bedrock/helix-data/commandenum"
	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix/command"
)

// /script as BDS 1.26.70 has it. Helix has no Script API, so every form is accepted and does
// nothing a debugger or profiler would do.

var scriptSpec = command.Spec{
	Name: commandname.Script, Permission: command.Admin,
	Overloads: []command.Runnable{
		scriptDebuggerListen{}, scriptDebuggerConnect{}, scriptDebuggerClose{},
		scriptProfilerStart{}, scriptProfilerStop{},
		scriptDiagnosticsStart{}, scriptDiagnosticsStop{},
	},
}

type scriptDebugDebugger string

func (scriptDebugDebugger) Type() string { return commandenum.ScriptDebugModeDebugger }

type scriptDebuggerListenWord string

func (scriptDebuggerListenWord) Type() string { return commandenum.ScriptDebuggerListen }

type scriptDebuggerConnectWord string

func (scriptDebuggerConnectWord) Type() string { return commandenum.ScriptDebuggerConnect }

type scriptDebuggerCloseWord string

func (scriptDebuggerCloseWord) Type() string { return commandenum.ScriptDebuggerClose }

type scriptDebugProfiler string

func (scriptDebugProfiler) Type() string { return commandenum.ScriptDebugModeProfiler }

type scriptProfilerStartWord string

func (scriptProfilerStartWord) Type() string { return commandenum.ScriptProfilerStart }

type scriptProfilerStopWord string

func (scriptProfilerStopWord) Type() string { return commandenum.ScriptProfilerStop }

type scriptDebugDiagnostics string

func (scriptDebugDiagnostics) Type() string { return commandenum.ScriptDebugModeDiagnostics }

type scriptDiagnosticsStartWord string

func (scriptDiagnosticsStartWord) Type() string { return commandenum.ScriptDiagnosticsStartCapture }

type scriptDiagnosticsStopWord string

func (scriptDiagnosticsStopWord) Type() string { return commandenum.ScriptDiagnosticsStopCapture }

type scriptDebuggerListen struct {
	Mode   scriptDebugDebugger
	Action scriptDebuggerListenWord
	Port   int32
}

type scriptDebuggerConnect struct {
	Mode   scriptDebugDebugger
	Action scriptDebuggerConnectWord
	Host   command.Optional[string]
	Port   command.Optional[int32]
}

type scriptDebuggerClose struct {
	Mode   scriptDebugDebugger
	Action scriptDebuggerCloseWord
}

type scriptProfilerStart struct {
	Mode   scriptDebugProfiler
	Action scriptProfilerStartWord
}

type scriptProfilerStop struct {
	Mode   scriptDebugProfiler
	Action scriptProfilerStopWord
}

type scriptDiagnosticsStart struct {
	Mode   scriptDebugDiagnostics
	Action scriptDiagnosticsStartWord
}

type scriptDiagnosticsStop struct {
	Mode   scriptDebugDiagnostics
	Action scriptDiagnosticsStopWord
}

func (scriptDebuggerListen) Run(_ command.Source, out *command.Output)   { noScriptRuntime(out) }
func (scriptDebuggerConnect) Run(_ command.Source, out *command.Output)  { noScriptRuntime(out) }
func (scriptDebuggerClose) Run(_ command.Source, out *command.Output)    { noScriptRuntime(out) }
func (scriptProfilerStart) Run(_ command.Source, out *command.Output)    { noScriptRuntime(out) }
func (scriptProfilerStop) Run(_ command.Source, out *command.Output)     { noScriptRuntime(out) }
func (scriptDiagnosticsStart) Run(_ command.Source, out *command.Output) { noScriptRuntime(out) }
func (scriptDiagnosticsStop) Run(_ command.Source, out *command.Output)  { noScriptRuntime(out) }

func noScriptRuntime(out *command.Output) {
	out.Error("Scripting is not enabled on this server")
}
