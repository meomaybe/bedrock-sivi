package vanilla

import (
	"github.com/helix-bedrock/helix-data/commandenum"
	"github.com/helix-bedrock/helix-data/commandname"
	"github.com/helix-bedrock/helix-data/messagekey"
	"github.com/helix-bedrock/helix/actor/player"
	"github.com/helix-bedrock/helix/command"
	"github.com/helix-bedrock/helix/world"
	"github.com/helix-bedrock/helix/world/generator"
	"github.com/helix-bedrock/world/cube"
)

// /place as BDS 1.26.70 has it: structure, jigsaw, feature and featurerule.

var placeSpec = command.Spec{
	Name: commandname.Place, Permission: command.Admin,
	Overloads: []command.Runnable{placeStructure{}, placeJigsaw{}, placeFeature{}, placeFeatureRule{}},
}

// placeStructureName is a jigsaw structure /place structure takes.
type placeStructureName string

// Type is the enum's name in BDS.
func (placeStructureName) Type() string { return commandenum.JigsawStructure }

// Dynamic makes the list a soft enum, as BDS sends it.
func (placeStructureName) Dynamic() {}

// liquidIgnoreWaterlogging is the liquid setting that leaves water in place.
const liquidIgnoreWaterlogging placeLiquid = "ignore_waterlogging"

// placeLiquid is how /place treats water the structure meets.
type placeLiquid string

// Type is the enum's name in BDS.
func (placeLiquid) Type() string { return commandenum.LiquidSettings }

// placeStructure is /place structure <structure> [pos] [ignoreStartHeight] [keepJigsaws]
// [includeEntities] [liquidSettings].
type placeStructure struct {
	Action            command.Literal `cmd:"structure"`
	Structure         placeStructureName
	Position          command.Optional[command.BlockPosition]
	IgnoreStartHeight command.Optional[bool]
	KeepJigsaws       command.Optional[bool]
	IncludeEntities   command.Optional[bool]
	LiquidSettings    command.Optional[placeLiquid]
}

// placeJigsaw is /place jigsaw <pool> <jigsawTarget> <maxDepth> [pos] [keepJigsaws]
// [includeEntities] [liquidSettings].
type placeJigsaw struct {
	Action          command.Literal `cmd:"jigsaw"`
	Pool            string          `cmd:"pool"`
	JigsawTarget    string          `cmd:"jigsawTarget"`
	MaxDepth        int32           `cmd:"maxDepth"`
	Position        command.Optional[command.BlockPosition]
	KeepJigsaws     command.Optional[bool]
	IncludeEntities command.Optional[bool]
	LiquidSettings  command.Optional[placeLiquid]
}

// placeFeatureName is a feature /place takes.
type placeFeatureName string

// Type is the enum's name in BDS.
func (placeFeatureName) Type() string { return commandenum.Features }

// placeRuleName is a feature rule /place takes.
type placeRuleName string

// Type is the enum's name in BDS.
func (placeRuleName) Type() string { return commandenum.FeatureRules }

// placeFeature is /place feature <feature> [position].
type placeFeature struct {
	Action   command.Literal `cmd:"feature"`
	Feature  placeFeatureName
	Position command.Optional[command.BlockPosition]
}

// placeFeatureRule is /place featurerule <featurerule> [position].
type placeFeatureRule struct {
	Action      command.Literal `cmd:"featurerule"`
	FeatureRule placeRuleName   `cmd:"featurerule"`
	Position    command.Optional[command.BlockPosition]
}

// Run assembles and places the structure.
func (c placeStructure) Run(src command.Source, out *command.Output) {
	opts := livePlace(c.KeepJigsaws, c.IncludeEntities, c.LiquidSettings)
	opts.OwnHeight = !c.IgnoreStartHeight.Value
	placeLive(src, out, c.Position, func(h *player.Host, r *world.Region, pos cube.Pos) generator.PlaceResult {
		return h.PlaceStructure(r, string(c.Structure), pos, opts)
	})
}

// Run assembles and places the jigsaw.
func (c placeJigsaw) Run(src command.Source, out *command.Output) {
	if c.MaxDepth < 1 {
		out.Fail(messagekey.CommandsPlaceMaxdepthError)
		return
	}
	opts := livePlace(c.KeepJigsaws, c.IncludeEntities, c.LiquidSettings)
	placeLive(src, out, c.Position, func(h *player.Host, r *world.Region, pos cube.Pos) generator.PlaceResult {
		return h.PlaceJigsaw(r, c.Pool, c.JigsawTarget, int(c.MaxDepth), pos, opts)
	})
}

// livePlace is the placement flags of /place structure and /place jigsaw. includeEntities
// defaults to true, as BDS does.
func livePlace(keep, entities command.Optional[bool], liquid command.Optional[placeLiquid]) generator.LivePlace {
	opts := generator.LivePlace{KeepJigsaws: keep.Value, IncludeEntities: true, OwnHeight: true}
	if entities.Set {
		opts.IncludeEntities = entities.Value
	}
	if liquid.Set && liquid.Value == liquidIgnoreWaterlogging {
		opts.IgnoreWater = true
	}
	return opts
}

// placeLive places an assembled structure and answers as BDS does.
func placeLive(src command.Source, out *command.Output, at command.Optional[command.BlockPosition], place func(h *player.Host, r *world.Region, pos cube.Pos) generator.PlaceResult) {
	pos := world.BlockAt(src.Position())
	if at.Set {
		pos = cube.Pos(at.Value.Resolve(src))
	}
	run := func(src command.Source, out *command.Output) {
		s, ok := spaceOf(src)
		if !ok {
			out.Fail(keyPlaceNotLoaded)
			return
		}
		switch place(s.h, s.r, pos) {
		case generator.PlaceOK:
			out.Success(messagekey.CommandsPlaceSuccess)
		case generator.PlaceUnknown:
			out.Fail(messagekey.CommandsPlaceInvalidstructureError)
		case generator.PlaceNotLoaded:
			out.Fail(keyPlaceNotLoaded)
		case generator.PlaceOutOfBounds:
			out.Fail(messagekey.CommandsPlaceOutofboundsError)
		case generator.PlaceBadDepth:
			out.Fail(messagekey.CommandsPlaceMaxdepthError)
		default:
			out.Fail(messagekey.CommandsPlaceGenerationError)
		}
	}
	if player.SourceRegion(src) != nil {
		run(src, out)
	} else if !player.RunAtBlock(src, out, pos, run) {
		out.Fail(keyPlaceNotLoaded)
	}
}

// Run places the feature at the position.
func (c placeFeature) Run(src command.Source, out *command.Output) {
	placeAt(src, out, c.Position, func(h *player.Host, r *world.Region, pos cube.Pos) bool {
		return h.PlaceFeature(r, string(c.Feature), pos)
	})
}

// Run applies the rule once to the chunk of the position, whatever its biome.
func (c placeFeatureRule) Run(src command.Source, out *command.Output) {
	placeAt(src, out, c.Position, func(h *player.Host, r *world.Region, pos cube.Pos) bool {
		return h.PlaceFeatureRule(r, string(c.FeatureRule), pos)
	})
}

// placeAt runs place at a position, the source's own by default, and answers.
func placeAt(src command.Source, out *command.Output, at command.Optional[command.BlockPosition], place func(h *player.Host, r *world.Region, pos cube.Pos) bool) {
	pos := world.BlockAt(src.Position())
	if at.Set {
		pos = cube.Pos(at.Value.Resolve(src))
	}
	run := func(src command.Source, out *command.Output) {
		s, ok := spaceOf(src)
		switch {
		case !ok || !s.loaded(box{pos.Add(cube.Pos{-1, 0, -1}), pos.Add(cube.Pos{1, 0, 1})}):
			out.Fail(keyPlaceNotLoaded)
		case place(s.h, s.r, pos):
			out.Success(messagekey.CommandsPlaceSuccess)
		default:
			out.Fail(messagekey.CommandsPlaceInvalidpositionError)
		}
	}
	if player.SourceRegion(src) != nil {
		run(src, out)
	} else if !player.RunAtBlock(src, out, pos, run) {
		out.Fail(keyPlaceNotLoaded)
	}
}

// keyPlaceNotLoaded is the answer for a place near chunks that are not loaded.
const keyPlaceNotLoaded = messagekey.CommandsPlaceChunknotloadedError
