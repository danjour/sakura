package repomap

import (
	"io/fs"

	"sakura/internal/workspaceindex"
)

func handleWalkError(cleanRoot string, current string, entry fs.DirEntry, walkErr error, truncated *bool) (bool, error) {
	return workspaceindex.HandleWalkError(cleanRoot, current, entry, walkErr, truncated)
}
