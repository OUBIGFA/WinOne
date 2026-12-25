package widgets

import (
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"

	"winone/desktopmygo/core"
)

// DropArea makes target take files and folders dragged from File Explorer
// and checks them with DropPaths; its background changes when they are over it.
// A drop while disabled is taken and ignored, so it never reaches another
// area, as the React window's drop zones consumed theirs.
func DropArea(env *core.Env, target ui.Element, kind DropKind, multiple, disabled bool, done func(paths []string, err error)) {
	bindui.Files(target, disabled, func(files []string) { DropPaths(env, files, kind, multiple, done) })
}
