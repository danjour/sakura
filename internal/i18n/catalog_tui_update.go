package i18n

func init() {
	for key, text := range map[Key]string{
		"tui.commands.update.description": "Verificar e aplicar atualização do sakura.",
		"tui.update.banner":               "⬆ atualização disponível %s → %s · /update",
		"tui.update.checking":             "⬆ verificando atualização…",
		"tui.update.current":              "versão atual: %s (%s)",
		"tui.update.remote":               "branch sakura no GitHub: %s",
		"tui.update.upToDate":             "⬆ você já está na versão mais recente da branch sakura.",
		"tui.update.available":            "⬆ atualização disponível: %s → %s",
		"tui.update.unknownCommit":        "este binário não tem commit embutido (build dev ou árvore suja), então não dá pra saber se está atrás.",
		"tui.update.checkFailed":          "não consegui verificar o GitHub (o repo é privado: preciso do git com suas credenciais e rede). Nada foi alterado.",
		"tui.update.pulled":               "⬆ pull feito (%s). Rebuild pra usar: go run ./cmd/sakura-release build — depois reinicie o sakura.",
		"tui.update.pullFailed":           "o pull --ff-only falhou (%s). Nada foi forçado; resolva no clone e tente de novo.",
		"tui.update.dirty":                "você está num clone do sakura, mas a árvore tem alterações não commitadas — não vou fazer pull por cima. Commit/stash e rode /update de novo.",
		"tui.update.wrongBranch":          "você está num clone do sakura na branch %s. Pra atualizar: git checkout sakura && git pull --ff-only && go run ./cmd/sakura-release build",
		"tui.update.notClone":             "pra atualizar, rode o sakura de dentro de um clone do repo e use /update, ou manualmente: git clone https://github.com/danjour/sakura.git && cd sakura && git checkout sakura && go run ./cmd/sakura-release build",
		"tui.update.cloneClean":           "clone limpo na branch sakura em %s — /update faz o pull quando houver atualização.",
	} {
		catalogs[PTBR][key] = text
	}
	for key, text := range map[Key]string{
		"tui.commands.update.description": "Check for and apply a sakura update.",
		"tui.update.banner":               "⬆ update available %s → %s · /update",
		"tui.update.checking":             "⬆ checking for updates…",
		"tui.update.current":              "current version: %s (%s)",
		"tui.update.remote":               "sakura branch on GitHub: %s",
		"tui.update.upToDate":             "⬆ you are already on the latest sakura branch commit.",
		"tui.update.available":            "⬆ update available: %s → %s",
		"tui.update.unknownCommit":        "this binary has no embedded commit (dev build or dirty tree), so it cannot tell whether it is behind.",
		"tui.update.checkFailed":          "could not check GitHub (the repo is private: this needs git with your credentials and network). Nothing was changed.",
		"tui.update.pulled":               "⬆ pulled (%s). Rebuild to use it: go run ./cmd/sakura-release build — then restart sakura.",
		"tui.update.pullFailed":           "git pull --ff-only failed (%s). Nothing was forced; sort it out in the clone and retry.",
		"tui.update.dirty":                "you are in a sakura clone, but the tree has uncommitted changes — I will not pull over them. Commit/stash and run /update again.",
		"tui.update.wrongBranch":          "you are in a sakura clone on branch %s. To update: git checkout sakura && git pull --ff-only && go run ./cmd/sakura-release build",
		"tui.update.notClone":             "to update, run sakura from inside a clone of the repo and use /update, or manually: git clone https://github.com/danjour/sakura.git && cd sakura && git checkout sakura && go run ./cmd/sakura-release build",
		"tui.update.cloneClean":           "clean clone on the sakura branch at %s — /update pulls when an update exists.",
	} {
		catalogs[EN][key] = text
	}
}
