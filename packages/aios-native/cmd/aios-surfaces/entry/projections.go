package entry

import (
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	skillfiles "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem/skills"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/skills"
	"io"
)

func NewProjection() *projections.Service {
	return &projections.Service{Files: filesystem.ProjectionStore{}}
}

func NewSkillSync(cwd string, output io.Writer) *skills.Service {
	return &skills.Service{Files: skillfiles.Store{CWD: cwd, IO: output}, IO: output}
}
