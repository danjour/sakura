package tools

import "sakura/internal/sandbox"

type readExcluder struct {
	file func(string) bool
	dir  func(string) bool
}

func (e readExcluder) fileExcluded(path string) bool { return e.file != nil && e.file(path) }
func (e readExcluder) dirExcluded(path string) bool  { return e.dir != nil && e.dir(path) }

func sandboxReadExcluder(engine *sandbox.Engine) readExcluder {
	if engine == nil {
		return readExcluder{}
	}
	rx := engine.ReadExclusions()
	if !rx.Active() {
		return readExcluder{}
	}
	return readExcluder{file: rx.PathExcluded, dir: rx.DirExcluded}
}
