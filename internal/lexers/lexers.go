// Package lexers is chroma's lexers package (github.com/alecthomas/chroma/v2
// v2.27.0, MIT, see COPYING) with keyed struct literals, without content
// analysers, and with the registry built on first use. Upstream parses about
// 280 XML files in package init, which costs every command some 10 ms.
package lexers

import (
	"embed"
	"io/fs"
	"sync"

	"github.com/alecthomas/chroma/v2"
)

//go:embed embedded
var embedded embed.FS

// goLexers are the lexers written in Go, in registration order.
var goLexers []chroma.Lexer

// Registry returns the registry of every lexer.
var Registry = sync.OnceValue(func() *chroma.LexerRegistry {
	reg := chroma.NewLexerRegistry()
	paths, err := fs.Glob(embedded, "embedded/*.xml")
	if err != nil {
		panic(err)
	}
	for _, path := range paths {
		reg.Register(chroma.MustNewXMLLexer(embedded, path))
	}
	for _, lexer := range goLexers {
		reg.Register(lexer)
	}
	return reg
})

// Register queues a lexer for the registry; only valid during package init.
func Register(lexer chroma.Lexer) chroma.Lexer {
	goLexers = append(goLexers, lexer)
	return lexer
}

// Get returns a lexer by name, alias or file extension.
func Get(name string) chroma.Lexer {
	return Registry().Get(name)
}

// Match returns the first lexer matching filename.
func Match(filename string) chroma.Lexer {
	return Registry().Match(filename)
}

// MatchMimeType finds a lexer for the given MIME type.
func MatchMimeType(mimeType string) chroma.Lexer {
	return Registry().MatchMimeType(mimeType)
}

// PlaintextRules is used by the fallback lexer.
func PlaintextRules() chroma.Rules {
	return chroma.Rules{
		"root": []chroma.Rule{
			{Pattern: `.+`, Type: chroma.Text},
			{Pattern: `\n`, Type: chroma.Text},
		},
	}
}

// Fallback is the lexer used when no other matches.
var Fallback = chroma.MustNewLexer(&chroma.Config{
	Name:      "fallback",
	Filenames: []string{"*"},
	Priority:  -1,
}, PlaintextRules)
